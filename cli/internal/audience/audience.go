// Package audience stores who the user is, a developer or not, and the
// guidance SeniorKit's commands follow for each: which questions to ask,
// which technical choices to make for the user, and how to ask for approval.
//
// The setting belongs to the person, not the project, since one repository
// can have both kinds of users. It is looked up in this order:
// SENIORKIT_AUDIENCE, the project's .seniorkit/local.yaml (git-ignored),
// the user config (<os.UserConfigDir>/seniorkit/config.yaml), else auto.
package audience

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/burhon97/seniorkit/cli/internal/fsx"
)

// Audience values.
const (
	Developer    = "developer"
	NonDeveloper = "non-developer"
	Auto         = "auto"
)

// Values lists the accepted values, in help order.
var Values = []string{Developer, NonDeveloper, Auto}

// Sources of a resolved value.
const (
	SourceEnv     = "env"
	SourceLocal   = "local"
	SourceUser    = "user"
	SourceDefault = "default"
)

// EnvVar overrides every stored setting.
const EnvVar = "SENIORKIT_AUDIENCE"

// LocalPath is the per-person override inside a project, relative to its
// root. It stays writable in Codex's sandbox, unlike the user config.
const LocalPath = ".seniorkit/local.yaml"

// userConfigDir is replaced in tests.
var userConfigDir = os.UserConfigDir

// Setting is a resolved value and where it came from.
type Setting struct {
	Value  string `json:"value"`
	Source string `json:"source"`
	// Path is the file the value was read from; empty for env and default.
	Path string `json:"path,omitempty"`
}

type file struct {
	Audience string `yaml:"audience,omitempty"`
}

// Normalize checks v and returns its canonical spelling.
func Normalize(v string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(v))
	switch s {
	case "dev":
		s = Developer
	case "non-dev", "nondeveloper", "non_developer":
		s = NonDeveloper
	}
	if !slices.Contains(Values, s) {
		return "", fmt.Errorf("audience %q: want one of %s", v, strings.Join(Values, ", "))
	}
	return s, nil
}

// UserPath is the user config file.
func UserPath() (string, error) {
	dir, err := userConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "seniorkit", "config.yaml"), nil
}

// Resolve finds the setting for the project at root. A stored value that is
// not valid is an error, so a typo never silently means auto.
func Resolve(root string) (Setting, error) {
	if v := os.Getenv(EnvVar); v != "" {
		n, err := Normalize(v)
		if err != nil {
			return Setting{}, fmt.Errorf("%s: %w", EnvVar, err)
		}
		return Setting{Value: n, Source: SourceEnv}, nil
	}
	local := filepath.Join(root, filepath.FromSlash(LocalPath))
	if s, ok, err := read(local, SourceLocal); err != nil || ok {
		return s, err
	}
	if up, err := UserPath(); err == nil {
		if s, ok, err := read(up, SourceUser); err != nil || ok {
			return s, err
		}
	}
	return Setting{Value: Auto, Source: SourceDefault}, nil
}

func read(path, source string) (Setting, bool, error) {
	data, err := os.ReadFile(path) //nolint:gosec // G304: SeniorKit's own config files
	if errors.Is(err, fs.ErrNotExist) {
		return Setting{}, false, nil
	}
	if err != nil {
		return Setting{}, false, err
	}
	var f file
	if err := yaml.Unmarshal(data, &f); err != nil {
		return Setting{}, false, fmt.Errorf("%s: %w", path, err)
	}
	if f.Audience == "" {
		return Setting{}, false, nil
	}
	n, err := Normalize(f.Audience)
	if err != nil {
		return Setting{}, false, fmt.Errorf("%s: %w", path, err)
	}
	return Setting{Value: n, Source: source, Path: path}, true, nil
}

// Set stores v in the user config, or with local in the project at root,
// and returns the file written. A local setting also writes
// .seniorkit/.gitignore so the personal file is never committed.
func Set(root, v string, local bool) (string, error) {
	n, err := Normalize(v)
	if err != nil {
		return "", err
	}
	data, err := yaml.Marshal(file{Audience: n})
	if err != nil {
		return "", err
	}
	if local {
		// Written inside the project only: a committed .seniorkit or
		// local.yaml symlink cannot send the write elsewhere.
		if err := ignoreLocal(root); err != nil {
			return "", err
		}
		return filepath.Join(root, filepath.FromSlash(LocalPath)), fsx.WriteFileAtomicIn(root, LocalPath, data, 0o600)
	}
	path, err := UserPath()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return "", err
	}
	return path, os.WriteFile(path, data, 0o600)
}

// ignoreLocal makes sure .seniorkit/.gitignore lists local.yaml.
func ignoreLocal(root string) error {
	rel := path.Join(path.Dir(LocalPath), ".gitignore")
	data, err := fsx.ReadFileIn(root, rel)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	name := filepath.Base(LocalPath)
	for _, line := range strings.Split(string(data), "\n") {
		if strings.TrimSpace(line) == name {
			return nil
		}
	}
	if len(data) > 0 && !strings.HasSuffix(string(data), "\n") {
		data = append(data, '\n')
	}
	data = append(data, name+"\n"...)
	return fsx.WriteFileAtomicIn(root, rel, data, 0o644)
}

// always holds in every mode: the decisions a user must make themselves.
const always = "Always ask the user, in plain words, before anything that costs money (hosting, paid services, plans), " +
	"cannot be undone, deletes or loses data, or weakens security, and always report blocked secrets and failing checks. " +
	"Never comment on the user's skill level."

// Guidance is what the commands follow for v.
func Guidance(v string) string {
	switch v {
	case Developer:
		return "The user writes code. Ask the technical questions that matter (stack, database, architecture, module path, " +
			"libraries), each with options and your recommendation. Use technical terms without explaining them. Offer the diff " +
			"before applying changes, and show each agent and skill with its review so the user can choose per item. Keep it brief. " + always
	case NonDeveloper:
		return "The user does not write code. Ask only about the business: what it does, who uses it, workflows, rules, budget. " +
			"Make technical choices yourself (stack, database, libraries, file layout, module path) with safe, widely used defaults, " +
			"and state each choice and why in one plain line so the user can object. Do not ask the user to review diffs, code, " +
			"commands, or file lists: say in one or two plain sentences what will change and ask one yes or no. Recommend one set of " +
			"agents and skills and ask one yes or no instead of reviewing each item. Use everyday words and explain any technical term " +
			"you cannot avoid in a few words. " + always
	default:
		return "Not set. Start in everyday words and explain technical terms; once the user shows their level, match it. " + always
	}
}
