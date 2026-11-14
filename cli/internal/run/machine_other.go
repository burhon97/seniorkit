//go:build !darwin && !linux && !windows

package run

import "context"

// sampleOS reads nothing here: memory and CPU count as unknown.
func sampleOS(context.Context, *Machine) {}
