//go:build linux

package run

import (
	"bufio"
	"context"
	"os"
	"strconv"
	"strings"
	"time"
)

func sampleOS(ctx context.Context, m *Machine) {
	if f, err := os.Open("/proc/meminfo"); err == nil {
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			fields := strings.Fields(sc.Text())
			if len(fields) < 2 {
				continue
			}
			kb, _ := strconv.ParseUint(fields[1], 10, 64)
			switch fields[0] {
			case "MemTotal:":
				m.TotalRAM = kb * 1024
			case "MemAvailable:":
				m.AvailRAM = kb * 1024
			}
		}
		_ = f.Close()
	}
	// Pressure stall information: how much time tasks waited for memory.
	if data, err := os.ReadFile("/proc/pressure/memory"); err == nil {
		some, full := psiAvg10(string(data), "some"), psiAvg10(string(data), "full")
		switch {
		case full >= 10:
			m.Pressure = PressureCritical
		case some >= 20:
			m.Pressure = PressureWarning
		case some >= 0:
			m.Pressure = PressureNormal
		}
	}
	if data, err := os.ReadFile("/proc/loadavg"); err == nil {
		if f := strings.Fields(string(data)); len(f) > 0 {
			m.Load1, _ = strconv.ParseFloat(f[0], 64)
		}
	}
	// CPU busy over a short interval from /proc/stat.
	if a, ok := cpuTimes(); ok {
		select {
		case <-ctx.Done():
			return
		case <-time.After(300 * time.Millisecond):
		}
		if b, ok := cpuTimes(); ok && b[1] > a[1] {
			m.CPUBusy = float64(m.Cores) * float64(b[0]-a[0]) / float64(b[1]-a[1])
		}
	}
}

func psiAvg10(data, kind string) float64 {
	for line := range strings.SplitSeq(data, "\n") {
		if !strings.HasPrefix(line, kind+" ") {
			continue
		}
		for _, f := range strings.Fields(line) {
			if v, ok := strings.CutPrefix(f, "avg10="); ok {
				n, err := strconv.ParseFloat(v, 64)
				if err == nil {
					return n
				}
			}
		}
	}
	return -1
}

// cpuTimes returns busy and total jiffies from the first line of /proc/stat.
func cpuTimes() ([2]uint64, bool) {
	data, err := os.ReadFile("/proc/stat")
	if err != nil {
		return [2]uint64{}, false
	}
	line, _, _ := strings.Cut(string(data), "\n")
	f := strings.Fields(line)
	if len(f) < 5 || f[0] != "cpu" {
		return [2]uint64{}, false
	}
	var total, idle uint64
	for i, v := range f[1:] {
		n, _ := strconv.ParseUint(v, 10, 64)
		total += n
		if i == 3 || i == 4 { // idle, iowait
			idle += n
		}
	}
	return [2]uint64{total - idle, total}, true
}
