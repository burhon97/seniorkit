//go:build !darwin && !linux && !freebsd && !windows

package run

import "context"

func freeDisk(string) uint64 { return 0 }

// groupUsage is not measured here: the defaults apply.
func groupUsage(context.Context, []int) map[int]ProcUsage { return nil }
