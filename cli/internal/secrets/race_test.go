//go:build race

package secrets

// raceFactor relaxes timing assertions under the race detector.
const raceFactor = 10
