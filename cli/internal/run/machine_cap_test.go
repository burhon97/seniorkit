package run

import "testing"

func TestLocalCap(t *testing.T) {
	th := Thresholds{MaxCPU: 0.75, MinFreeRAM: 2 * gib, MinFreeDisk: 5 * gib}
	o := Overhead{RAM: 2 * gib, CPU: 1, Disk: 3 * gib}
	base := Machine{Cores: 8, TotalRAM: 16 * gib, AvailRAM: 10 * gib, Pressure: PressureNormal, Load1: 1, CPUBusy: 1, FreeDisk: 50 * gib}
	cases := []struct {
		name    string
		edit    func(*Machine)
		running int
		agents  int
		by      string
	}{
		{"memory bound", func(*Machine) {}, 0, 4, "memory"},                        // (10-2)/2 = 4; cpu (6-1)/1 = 5; disk 15
		{"cpu bound", func(m *Machine) { m.CPUBusy, m.Load1 = 4, 4 }, 0, 2, "cpu"}, // 6-4 = 2
		{"load counts", func(m *Machine) { m.CPUBusy, m.Load1 = 0.5, 5.5 }, 1, 1, "cpu"},
		{"disk bound", func(m *Machine) { m.FreeDisk = 8 * gib }, 0, 1, "disk"},
		{"no disk room", func(m *Machine) { m.FreeDisk = 6 * gib }, 0, 0, "disk"},
		{"memory full", func(m *Machine) { m.AvailRAM = 3 * gib }, 2, 2, "memory"},
		{"pressure warning", func(m *Machine) { m.Pressure = PressureWarning }, 1, 1, "memory pressure"},
		{"pressure critical", func(m *Machine) { m.Pressure = PressureCritical }, 2, 2, "memory pressure"},
		{"nothing readable", func(m *Machine) { *m = Machine{Cores: 8, Load1: -1, CPUBusy: -1, Pressure: PressureUnknown} }, 0, 2, "unknown"},
		{"nothing readable, running", func(m *Machine) { *m = Machine{Cores: 8, Load1: -1, CPUBusy: -1, Pressure: PressureUnknown} }, 2, 2, "unknown"},
	}
	for _, c := range cases {
		m := base
		c.edit(&m)
		got := LocalCap(m, c.running, th, o)
		if got.Agents != c.agents || got.LimitedBy != c.by {
			t.Errorf("%s: agents %d limited by %q, want %d %q", c.name, got.Agents, got.LimitedBy, c.agents, c.by)
		}
		if got.Critical != (m.Pressure == PressureCritical) {
			t.Errorf("%s: critical %v", c.name, got.Critical)
		}
	}
}

func TestDefaultThresholdsAndLearning(t *testing.T) {
	if th := DefaultThresholds(Machine{TotalRAM: 8 * gib}); th.MinFreeRAM != 2*gib || th.MaxCPU != 0.75 {
		t.Errorf("small machine: %+v", th)
	}
	if th := DefaultThresholds(Machine{TotalRAM: 64 * gib}); th.MinFreeRAM < 9*gib {
		t.Errorf("big machine keeps 15%%: %+v", th)
	}
	o := defaultOverhead.learn(800<<20, 0.6)
	if o.RAM != 800<<20 || o.CPU != 0.6 || o.Measured != 1 {
		t.Errorf("first measurement replaces the guess: %+v", o)
	}
	o = o.learn(1800<<20, 1.6)
	if o.RAM <= 800<<20 || o.RAM >= 1800<<20 || o.Measured != 2 {
		t.Errorf("later ones are averaged: %+v", o)
	}
	if o2 := o.learn(0, 1); o2 != o {
		t.Error("an unmeasured agent changes nothing")
	}
}
