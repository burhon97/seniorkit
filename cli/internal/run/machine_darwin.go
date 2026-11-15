//go:build darwin

package run

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"os/exec"
	"regexp"
	"strconv"

	"golang.org/x/sys/unix"
)

var vmStatPageRe = regexp.MustCompile(`page size of (\d+) bytes`)

func sampleOS(ctx context.Context, m *Machine) {
	if total, err := unix.SysctlUint64("hw.memsize"); err == nil {
		m.TotalRAM = total
	}
	// free + inactive + speculative + purgeable pages can be reused without swapping.
	if out, err := exec.CommandContext(ctx, "vm_stat").Output(); err == nil {
		page := uint64(16384)
		if mm := vmStatPageRe.FindSubmatch(out); mm != nil {
			page, _ = strconv.ParseUint(string(mm[1]), 10, 64)
		}
		var pages uint64
		sc := bufio.NewScanner(bytes.NewReader(out))
		for sc.Scan() {
			name, value, ok := bytes.Cut(sc.Bytes(), []byte(":"))
			if !ok {
				continue
			}
			switch string(name) {
			case "Pages free", "Pages inactive", "Pages speculative", "Pages purgeable":
				n, _ := strconv.ParseUint(string(bytes.Trim(bytes.TrimSpace(value), ".")), 10, 64)
				pages += n
			}
		}
		m.AvailRAM = pages * page
	}
	if level, err := unix.SysctlUint32("kern.memorystatus_vm_pressure_level"); err == nil {
		switch level {
		case 1:
			m.Pressure = PressureNormal
		case 2:
			m.Pressure = PressureWarning
		case 4:
			m.Pressure = PressureCritical
		}
	}
	// struct loadavg { fixpt_t ldavg[3]; long fscale; }
	if raw, err := unix.SysctlRaw("vm.loadavg"); err == nil && len(raw) >= 24 {
		if scale := binary.LittleEndian.Uint64(raw[16:24]); scale > 0 {
			m.Load1 = float64(binary.LittleEndian.Uint32(raw[0:4])) / float64(scale)
		}
	}
	if busy, ok := psTotalCPU(ctx); ok {
		m.CPUBusy = busy
	}
}

// psTotalCPU is the CPU all processes use, in cores (macOS has no /proc/stat).
func psTotalCPU(ctx context.Context) (float64, bool) {
	rows, ok := psRows(ctx)
	if !ok {
		return 0, false
	}
	var pct float64
	for _, r := range rows {
		pct += r[2]
	}
	return pct / 100, true
}
