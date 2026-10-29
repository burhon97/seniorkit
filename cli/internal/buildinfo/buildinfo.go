// Package buildinfo exposes the version metadata stamped into the binary at
// build time via -ldflags.
package buildinfo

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
