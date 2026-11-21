// Package buildinfo exposes the version metadata stamped into the binary at
// build time via -ldflags.
package buildinfo

import (
	"regexp"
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

// Forms `git describe --tags --always --dirty` produces for builds that are
// not exactly a release tag (see the Makefile's VERSION).
var (
	// No tag reachable: an abbreviated commit hash.
	describeHash = regexp.MustCompile(`^[0-9a-f]{7,40}(-dirty)?$`)
	// N commits after a tag, or a tag with local changes: v0.1.0-3-gabc1234-dirty.
	describeTag = regexp.MustCompile(`^(v?\d+\.\d+\.\d+)(?:-\d+-g[0-9a-f]{7,40})?(?:-dirty)?$`)
)

// Development reports a build with no release version to compare: unstamped
// ("dev") or untagged (a bare commit hash).
func Development(version string) bool {
	return version == "dev" || describeHash.MatchString(version)
}

// AtLeast reports whether version satisfies min. Development builds satisfy
// every minimum: unstamped ("dev") and untagged (a bare commit hash). A
// build made after a tag counts as that tag, not as a prerelease of it.
func AtLeast(version, min string) bool {
	if Development(version) {
		return true
	}
	if m := describeTag.FindStringSubmatch(version); m != nil {
		version = m[1]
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
