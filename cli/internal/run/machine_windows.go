//go:build windows

package run

import (
	"context"
	"encoding/json"
	"os/exec"

	"golang.org/x/sys/windows"
)

func sampleOS(ctx context.Context, m *Machine) {
	script := `$o=Get-CimInstance Win32_OperatingSystem; $c=(Get-CimInstance Win32_Processor | Measure-Object -Property LoadPercentage -Average).Average; @{free=$o.FreePhysicalMemory; total=$o.TotalVisibleMemorySize; cpu=$c} | ConvertTo-Json -Compress`
	out, err := exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command", script).Output()
	if err != nil {
		return
	}
	var v struct {
		Free  uint64  `json:"free"`
		Total uint64  `json:"total"`
		CPU   float64 `json:"cpu"`
	}
	if json.Unmarshal(out, &v) != nil {
		return
	}
	m.AvailRAM, m.TotalRAM = v.Free*1024, v.Total*1024
	if v.CPU > 0 {
		m.CPUBusy = float64(m.Cores) * v.CPU / 100
	}
}

func freeDisk(dir string) uint64 {
	p, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return 0
	}
	var free, total, totalFree uint64
	if windows.GetDiskFreeSpaceEx(p, &free, &total, &totalFree) != nil {
		return 0
	}
	return free
}

// groupUsage is not measured on Windows: the defaults apply.
func groupUsage(context.Context, []int) map[int]ProcUsage { return nil }
