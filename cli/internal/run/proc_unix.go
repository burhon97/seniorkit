//go:build unix

package run

import (
	"os/exec"
	"syscall"
	"time"
)

// setProcessGroup starts cmd in its own process group. On cancel the whole
// group gets SIGTERM, so Claude and the dev servers its agents started stop
// together; WaitDelay then forces them.
func setProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM) }
	cmd.WaitDelay = 30 * time.Second
}

// trackGroup is not needed: the process group does it.
func trackGroup(*exec.Cmd) {}

// untrackGroup stops whatever the session left running in its process group
// (dev servers, watchers) once it ends, so nothing it started can still
// write to its worktree or the repository while the run merges its work.
func untrackGroup(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}

// alive reports whether a process exists.
func alive(pid int) bool { return pid > 0 && syscall.Kill(pid, 0) == nil }
