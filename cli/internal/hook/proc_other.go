//go:build !unix

package hook

import "os/exec"

// killGroup is best-effort off Unix: only the direct child is killed.
func killGroup(*exec.Cmd) {}
