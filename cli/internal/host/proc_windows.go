//go:build windows

package host

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// processTable lists every process with its parent and file name (Windows
// does not expose other processes' command lines cheaply; Node-run tools
// are recognized by the variables they set instead).
func processTable() map[int]proc {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer func() { _ = windows.CloseHandle(snap) }()
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	t := map[int]proc{}
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		t[int(e.ProcessID)] = proc{ppid: int(e.ParentProcessID), args: windows.UTF16ToString(e.ExeFile[:])}
	}
	return t
}
