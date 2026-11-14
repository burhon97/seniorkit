package run

import (
	"context"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

// Machine is a snapshot of the user's computer: what is free for more agents.
// Zero or negative values mean SeniorKit could not read them on this system.
type Machine struct {
	OS       string    `json:"os"`
	Cores    int       `json:"cores"`
	TotalRAM uint64    `json:"totalRamBytes,omitempty"`
	AvailRAM uint64    `json:"availableRamBytes,omitempty"`
	Pressure string    `json:"memoryPressure"` // normal, warning, critical, or unknown
	Load1    float64   `json:"load1"`          // one-minute load average; -1 unknown
	CPUBusy  float64   `json:"cpuBusyCores"`   // cores in use right now; -1 unknown
	FreeDisk uint64    `json:"freeDiskBytes,omitempty"`
	At       time.Time `json:"at,omitzero"`
}

// Memory pressure levels.
const (
	PressureNormal   = "normal"
	PressureWarning  = "warning"
	PressureCritical = "critical"
	PressureUnknown  = "unknown"
)

// ProcUsage is what one agent's process group (Claude Code and everything
// it started: dev servers, test runners) uses.
type ProcUsage struct {
	RSS uint64  // resident memory, bytes
	CPU float64 // cores
}

// SampleMachine reads the machine's state; dir is where worktrees go, for
// the free disk space.
func SampleMachine(ctx context.Context, dir string) Machine {
	m := Machine{OS: runtime.GOOS, Cores: runtime.NumCPU(), Pressure: PressureUnknown, Load1: -1, CPUBusy: -1, At: time.Now()}
	sampleOS(ctx, &m)
	if m.Pressure == PressureUnknown && m.TotalRAM > 0 && m.AvailRAM > 0 {
		m.Pressure = pressureFromRatio(float64(m.AvailRAM) / float64(m.TotalRAM))
	}
	m.FreeDisk = freeDisk(existingParent(dir))
	return m
}

func pressureFromRatio(free float64) string {
	switch {
	case free < 0.05:
		return PressureCritical
	case free < 0.10:
		return PressureWarning
	}
	return PressureNormal
}

func existingParent(dir string) string {
	for d := dir; ; d = filepath.Dir(d) {
		if _, err := os.Stat(d); err == nil {
			return d
		}
		if filepath.Dir(d) == d {
			return d
		}
	}
}

// Thresholds keep the machine usable while agents run.
type Thresholds struct {
	MaxCPU      float64 `json:"maxCpu"`           // share of all cores that may be busy, 0..1
	MinFreeRAM  uint64  `json:"minFreeRamBytes"`  // memory always left free
	MinFreeDisk uint64  `json:"minFreeDiskBytes"` // disk always left free
}

const gib = 1 << 30

// DefaultThresholds leave a quarter of the CPU, the larger of 2 GiB and 15%
// of the memory, and 5 GiB of disk to the user.
func DefaultThresholds(m Machine) Thresholds {
	t := Thresholds{MaxCPU: 0.75, MinFreeRAM: 2 * gib, MinFreeDisk: 5 * gib}
	if r := uint64(0.15 * float64(m.TotalRAM)); r > t.MinFreeRAM {
		t.MinFreeRAM = r
	}
	return t
}

// Overhead is what one more agent costs the machine: its Claude Code
// process with the dev server and checks it runs, and its worktree.
// SeniorKit learns RAM and CPU from the agents it ran.
type Overhead struct {
	RAM      uint64  `json:"ramBytes"`
	CPU      float64 `json:"cpuCores"`
	Disk     uint64  `json:"diskBytes"`
	Measured int     `json:"measured"` // agents measured so far
}

// defaultOverhead is the guess before anything was measured: Claude Code,
// a dev server, and a typecheck or test run at once.
var defaultOverhead = Overhead{RAM: 3 * gib / 2, CPU: 1.0, Disk: 2 * gib}

// learn folds one agent's measured peak memory and average CPU into o.
func (o Overhead) learn(peakRSS uint64, avgCPU float64) Overhead {
	if peakRSS == 0 {
		return o
	}
	const a = 0.3 // weight of the new measurement
	if o.Measured == 0 {
		o.RAM, o.CPU = peakRSS, math.Max(avgCPU, 0.25)
	} else {
		o.RAM = uint64((1-a)*float64(o.RAM) + a*float64(peakRSS))
		o.CPU = (1-a)*o.CPU + a*math.Max(avgCPU, 0.25)
	}
	o.Measured++
	return o
}

// LocalCapacity is how many agents in total the machine can run now.
type LocalCapacity struct {
	Agents     int        `json:"agents"`
	LimitedBy  string     `json:"limitedBy"`          // the tightest: memory, memory pressure, cpu, disk, or unknown
	Critical   bool       `json:"critical,omitempty"` // the machine is struggling: reduce agents
	Machine    Machine    `json:"machine"`
	Overhead   Overhead   `json:"overhead"`
	Thresholds Thresholds `json:"thresholds"`
}

// unknownCap is how many agents run when a resource cannot be read.
const unknownCap = 2

// LocalCap computes the machine's capacity given running agents (whose use
// is already in the snapshot).
func LocalCap(m Machine, running int, th Thresholds, o Overhead) LocalCapacity {
	c := LocalCapacity{Machine: m, Overhead: o, Thresholds: th}
	type limit struct {
		n   int
		why string
	}
	var limits []limit
	switch {
	case m.Pressure == PressureCritical:
		c.Critical = true
		limits = append(limits, limit{0, "memory pressure"})
	case m.Pressure == PressureWarning:
		limits = append(limits, limit{0, "memory pressure"})
	case m.AvailRAM > 0 && o.RAM > 0:
		n := 0
		if m.AvailRAM > th.MinFreeRAM {
			n = fits(m.AvailRAM-th.MinFreeRAM, o.RAM)
		}
		limits = append(limits, limit{n, "memory"})
	default:
		limits = append(limits, limit{max(0, unknownCap-running), "unknown"})
	}
	// The larger of the CPU in use and the load average, so short dips do
	// not invite more agents than the machine can carry.
	busy := math.Max(m.CPUBusy, m.Load1)
	if busy >= 0 && m.Cores > 0 && o.CPU > 0 {
		free := float64(m.Cores)*th.MaxCPU - busy
		limits = append(limits, limit{int(math.Max(0, math.Floor(free/o.CPU))), "cpu"})
	} else {
		limits = append(limits, limit{max(0, unknownCap-running), "unknown"})
	}
	if m.FreeDisk > 0 && o.Disk > 0 {
		n := 0
		if m.FreeDisk > th.MinFreeDisk {
			n = fits(m.FreeDisk-th.MinFreeDisk, o.Disk)
		}
		limits = append(limits, limit{n, "disk"})
	}
	best := limits[0]
	for _, l := range limits[1:] {
		if l.n < best.n {
			best = l
		}
	}
	c.Agents = running + best.n
	c.LimitedBy = best.why
	return c
}

// fits is how many items of size each fit in free, capped to stay an int.
func fits(free, each uint64) int {
	n := free / each
	if n > 1<<20 {
		return 1 << 20
	}
	return int(n) //nolint:gosec // G115: capped above
}

// checkoutSize measures the project folder with its dependencies (what one
// worktree takes on disk), within a time budget; ok is false when it ran out.
func checkoutSize(root string, budget time.Duration) (uint64, bool) {
	deadline := time.Now().Add(budget)
	var total uint64
	ok := true
	_ = filepath.WalkDir(root, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil //nolint:nilerr // an unreadable entry is skipped, not fatal
		}
		if time.Now().After(deadline) {
			ok = false
			return filepath.SkipAll
		}
		if d.IsDir() && d.Name() == ".git" {
			return filepath.SkipDir
		}
		if d.Type().IsRegular() {
			if fi, err := d.Info(); err == nil && fi.Size() > 0 {
				total += uint64(fi.Size()) //nolint:gosec // G115: positive size
			}
		}
		return nil
	})
	return total, ok
}
