//go:build race

package secrets

// raceEnabled skips wall-clock assertions: the race detector slows the
// scanner by an unpredictable factor (5-25x on CI runners).
const raceEnabled = true
