//go:build !unix && !windows

package run

import (
	"os"
	"os/exec"
	"time"
)

// setProcessGroup is best-effort off Unix: only the direct child stops.
func setProcessGroup(cmd *exec.Cmd) { cmd.WaitDelay = 30 * time.Second }

func trackGroup(*exec.Cmd)   {}
func untrackGroup(*exec.Cmd) {}

// alive reports whether a process exists.
func alive(pid int) bool {
	p, err := os.FindProcess(pid)
	return err == nil && p != nil
}
