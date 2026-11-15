package run

import (
	"context"
	"runtime"
	"testing"
)

// The machine snapshot reads real values where SeniorKit supports it.
func TestSampleMachine(t *testing.T) {
	m := SampleMachine(context.Background(), t.TempDir())
	t.Logf("%+v", m)
	if m.Cores <= 0 {
		t.Fatal("no cores")
	}
	switch runtime.GOOS {
	case "windows":
		// Windows reports memory, CPU in use, and disk, but no load average
		// or memory pressure (that comes from the free share).
		if m.TotalRAM == 0 || m.AvailRAM == 0 || m.AvailRAM > m.TotalRAM || m.CPUBusy < 0 || m.FreeDisk == 0 || m.Pressure == PressureUnknown {
			t.Errorf("unread values: %+v", m)
		}
		return
	case "darwin", "linux":
	default:
		return
	}
	if m.TotalRAM == 0 || m.AvailRAM == 0 || m.AvailRAM > m.TotalRAM {
		t.Errorf("memory: total %d, available %d", m.TotalRAM, m.AvailRAM)
	}
	if m.Pressure == PressureUnknown || m.Load1 < 0 || m.CPUBusy < 0 || m.FreeDisk == 0 {
		t.Errorf("unread values: %+v", m)
	}
	if m.CPUBusy > float64(m.Cores)*1.5 {
		t.Errorf("CPU busy %.1f is more than the %d cores", m.CPUBusy, m.Cores)
	}
}
