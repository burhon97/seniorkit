//go:build windows

package run

import (
	"context"
	"os/exec"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows has no process groups, so each agent runs in a job object: every
// process Claude Code starts (dev servers, test runners) joins its job, even
// after the process that started it exits. Stopping the agent terminates the
// job, and closing it when the agent ends stops whatever it left running.

type job struct {
	h       windows.Handle
	cpu     time.Duration // user + kernel time at the last sample
	sampled time.Time
}

var jobs = struct {
	sync.Mutex
	byPID map[int]*job
}{byPID: map[int]*job{}}

// setProcessGroup makes cancelling cmd stop its whole job; WaitDelay then
// closes the pipes.
func setProcessGroup(cmd *exec.Cmd) {
	cmd.Cancel = func() error {
		if j := jobOf(cmd.Process.Pid); j != nil {
			if err := windows.TerminateJobObject(j.h, 1); err == nil {
				return nil
			}
		}
		return cmd.Process.Kill()
	}
	cmd.WaitDelay = 30 * time.Second
}

// trackGroup puts the started process in a new job that is killed when it
// closes. Children started in the instant before this joins are missed;
// Claude Code starts none that early. Best effort: without a job only the
// direct child stops.
func trackGroup(cmd *exec.Cmd) {
	h, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(h, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil { //nolint:gosec // G103: the Win32 job API takes a struct pointer
		_ = windows.CloseHandle(h)
		return
	}
	p, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid)) //nolint:gosec // G115: a PID
	if err != nil {
		_ = windows.CloseHandle(h)
		return
	}
	defer func() { _ = windows.CloseHandle(p) }()
	if windows.AssignProcessToJobObject(h, p) != nil {
		_ = windows.CloseHandle(h)
		return
	}
	jobs.Lock()
	jobs.byPID[cmd.Process.Pid] = &job{h: h}
	jobs.Unlock()
}

// untrackGroup closes the job once Claude Code exited, which stops any
// process it left running.
func untrackGroup(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	jobs.Lock()
	j := jobs.byPID[cmd.Process.Pid]
	delete(jobs.byPID, cmd.Process.Pid)
	jobs.Unlock()
	if j != nil {
		_ = windows.CloseHandle(j.h)
	}
}

func jobOf(pid int) *job {
	jobs.Lock()
	defer jobs.Unlock()
	return jobs.byPID[pid]
}

// alive reports whether a process is still running.
func alive(pid int) bool {
	if pid <= 0 {
		return false
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid)) //nolint:gosec // G115: a positive PID
	if err != nil {
		return false
	}
	defer func() { _ = windows.CloseHandle(h) }()
	var code uint32
	return windows.GetExitCodeProcess(h, &code) == nil && code == stillActive
}

const stillActive = 259 // STILL_ACTIVE

// jobBasicAccounting is JOBOBJECT_BASIC_ACCOUNTING_INFORMATION.
type jobBasicAccounting struct {
	TotalUserTime             int64
	TotalKernelTime           int64
	ThisPeriodTotalUserTime   int64
	ThisPeriodTotalKernelTime int64
	TotalPageFaultCount       uint32
	TotalProcesses            uint32
	ActiveProcesses           uint32
	TotalTerminatedProcesses  uint32
}

// processMemoryCounters is PROCESS_MEMORY_COUNTERS.
type processMemoryCounters struct {
	CB                         uint32
	PageFaultCount             uint32
	PeakWorkingSetSize         uintptr
	WorkingSetSize             uintptr
	QuotaPeakPagedPoolUsage    uintptr
	QuotaPagedPoolUsage        uintptr
	QuotaPeakNonPagedPoolUsage uintptr
	QuotaNonPagedPoolUsage     uintptr
	PagefileUsage              uintptr
	PeakPagefileUsage          uintptr
}

var procGetProcessMemoryInfo = windows.NewLazySystemDLL("kernel32.dll").NewProc("K32GetProcessMemoryInfo")

// groupUsage sums the working set of every process in each agent's job, and
// its CPU since the last sample (none on the first).
func groupUsage(_ context.Context, pids []int) map[int]ProcUsage {
	out := map[int]ProcUsage{}
	now := time.Now()
	for _, pid := range pids {
		j := jobOf(pid)
		if j == nil {
			continue
		}
		u := ProcUsage{RSS: jobRSS(j.h)}
		var acc jobBasicAccounting
		if windows.QueryInformationJobObject(j.h, windows.JobObjectBasicAccountingInformation,
			uintptr(unsafe.Pointer(&acc)), uint32(unsafe.Sizeof(acc)), nil) == nil { //nolint:gosec // G103: the Win32 job API takes a struct pointer
			cpu := time.Duration(acc.TotalUserTime+acc.TotalKernelTime) * 100 // 100 ns units
			jobs.Lock()
			if !j.sampled.IsZero() && now.After(j.sampled) {
				u.CPU = float64(cpu-j.cpu) / float64(now.Sub(j.sampled))
			}
			j.cpu, j.sampled = cpu, now
			jobs.Unlock()
		}
		if u.RSS > 0 {
			out[pid] = u
		}
	}
	return out
}

// jobRSS sums the working sets of the processes in a job.
func jobRSS(h windows.Handle) uint64 {
	const maxIDs = 1024
	var list struct {
		Assigned uint32
		InList   uint32
		IDs      [maxIDs]uintptr
	}
	if windows.QueryInformationJobObject(h, windows.JobObjectBasicProcessIdList,
		uintptr(unsafe.Pointer(&list)), uint32(unsafe.Sizeof(list)), nil) != nil { //nolint:gosec // G103: the Win32 job API takes a struct pointer
		return 0
	}
	var total uint64
	for _, id := range list.IDs[:min(list.InList, maxIDs)] {
		p, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(id)) //nolint:gosec // G115: a PID
		if err != nil {
			continue
		}
		var mc processMemoryCounters
		mc.CB = uint32(unsafe.Sizeof(mc))
		if r, _, _ := procGetProcessMemoryInfo.Call(uintptr(p), uintptr(unsafe.Pointer(&mc)), uintptr(mc.CB)); r != 0 { //nolint:gosec // G103: the Win32 API takes a struct pointer
			total += uint64(mc.WorkingSetSize)
		}
		_ = windows.CloseHandle(p)
	}
	return total
}
