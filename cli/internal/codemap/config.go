package codemap

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// ConfigPath holds the project's code map settings.
const ConfigPath = ".seniorkit/context.json"

// Config is the project's code map settings.
type Config struct {
	// Graphify is "auto" (use it when installed, the default) or "off".
	Graphify string `json:"graphify,omitempty"`
	// Budget caps each task's code map context, in tokens (default 1500).
	Budget int `json:"budget,omitempty"`
	// MaxFiles caps the files that match the task itself (default 6).
	MaxFiles int `json:"maxFiles,omitempty"`
}

// On reports whether SeniorKit uses Graphify.
func (c Config) On() bool { return c.Graphify != "off" }

// LoadConfig reads root's settings; a missing file means the defaults.
func LoadConfig(root string) (Config, error) {
	c := Config{Graphify: "auto", Budget: DefaultBudget, MaxFiles: 6}
	data, err := os.ReadFile(filepath.Join(root, ConfigPath)) //nolint:gosec // G304: fixed path under the project root
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	var f Config
	if err := json.Unmarshal(data, &f); err != nil {
		return c, fmt.Errorf("%s: %w", ConfigPath, err)
	}
	switch f.Graphify {
	case "":
	case "auto", "off":
		c.Graphify = f.Graphify
	default:
		return c, fmt.Errorf("%s: graphify is %q: use auto or off", ConfigPath, f.Graphify)
	}
	if f.Budget < 0 || f.MaxFiles < 0 {
		return c, fmt.Errorf("%s: budget and maxFiles must be positive", ConfigPath)
	}
	if f.Budget > 0 {
		if f.Budget < 200 {
			return c, fmt.Errorf("%s: a budget under 200 tokens leaves no room for the files", ConfigPath)
		}
		c.Budget = f.Budget
	}
	if f.MaxFiles > 0 {
		c.MaxFiles = f.MaxFiles
	}
	return c, nil
}
