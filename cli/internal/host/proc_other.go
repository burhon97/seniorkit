//go:build !unix && !windows

package host

func processTable() map[int]proc { return nil }
