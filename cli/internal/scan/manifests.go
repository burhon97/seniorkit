package scan

import (
	"encoding/json"
	"fmt"

	"golang.org/x/mod/modfile"
)

// Manifests holds the parsed manifests at the index root. Each workspace
// package has its own, through FileIndex.Sub.
type Manifests struct {
	PackageJSON *PackageJSON
	GoMod       *GoMod
	Python      *Python
}

// PackageJSON is the subset of package.json that SeniorKit uses.
type PackageJSON struct {
	Name            string            `json:"name"`
	Scripts         map[string]string `json:"scripts"`
	Dependencies    map[string]string `json:"dependencies"`
	DevDependencies map[string]string `json:"devDependencies"`
	// Raw is the full document, used by json_path detection rules.
	Raw map[string]any `json:"-"`
}

// GoMod is the subset of go.mod that SeniorKit uses.
type GoMod struct {
	Module    string
	GoVersion string
	Requires  []string // direct requirements only; // indirect ones say nothing about the stack
}

func parseManifests(idx *FileIndex) (Manifests, error) {
	var m Manifests
	if idx.Has("package.json") {
		data, err := idx.Read("package.json", 0)
		if err != nil {
			return m, fmt.Errorf("read package.json: %w", err)
		}
		pj := &PackageJSON{}
		if err := json.Unmarshal(data, pj); err != nil {
			return m, fmt.Errorf("parse package.json: %w", err)
		}
		if err := json.Unmarshal(data, &pj.Raw); err != nil {
			return m, fmt.Errorf("parse package.json: %w", err)
		}
		m.PackageJSON = pj
	}
	if idx.Has("go.mod") {
		data, err := idx.Read("go.mod", 0)
		if err != nil {
			return m, fmt.Errorf("read go.mod: %w", err)
		}
		f, err := modfile.ParseLax("go.mod", data, nil)
		if err != nil {
			return m, fmt.Errorf("parse go.mod: %w", err)
		}
		gm := &GoMod{}
		if f.Module != nil {
			gm.Module = f.Module.Mod.Path
		}
		if f.Go != nil {
			gm.GoVersion = f.Go.Version
		}
		for _, r := range f.Require {
			if r.Indirect {
				continue
			}
			gm.Requires = append(gm.Requires, r.Mod.Path)
		}
		m.GoMod = gm
	}
	py, err := parsePython(idx)
	if err != nil {
		return m, err
	}
	m.Python = py
	return m, nil
}
