// Package buildinfo exposes the version metadata stamped into the binary at
// build time via -ldflags.
package buildinfo

import (
	"strings"

	"golang.org/x/mod/semver"
)

// Set with: -ldflags "-X github.com/burhon97/senior-kit/cli/internal/buildinfo.Version=v0.1.0 ..."
var (
	Version = "dev"
	Commit  = "none"
	Date    = "unknown"
)

// Info is the JSON shape printed by `seniorkit version --json`.
type Info struct {
	Version string `json:"version"`
	Commit  string `json:"commit"`
	Date    string `json:"date"`
}

// Get returns the stamped build metadata.
func Get() Info {
	return Info{Version: Version, Commit: Commit, Date: Date}
}

// AtLeast reports whether version satisfies min. Unstamped development
// builds ("dev") satisfy every minimum.
func AtLeast(version, min string) bool {
	if version == "dev" {
		return true
	}
	v, m := canonical(version), canonical(min)
	if !semver.IsValid(v) || !semver.IsValid(m) {
		return false
	}
	return semver.Compare(v, m) >= 0
}

func canonical(s string) string {
	if !strings.HasPrefix(s, "v") {
		s = "v" + s
	}
	return s
}
