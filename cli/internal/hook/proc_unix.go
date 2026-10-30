//go:build unix

package hook

import (
	"os/exec"
	"syscall"
)

// killGroup makes cmd start its own process group and, on cancel, kills the
// whole group so test runners cannot leave children behind.
func killGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
}
