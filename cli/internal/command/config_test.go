package command

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/burhon97/senior-kit/cli/internal/audience"
)

func runConfig(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	root := NewRoot()
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs(append([]string{"config"}, args...))
	err := root.Execute()
	return out.String(), err
}

// The env override keeps the test off the developer's own user config;
// --local is checked against it, then the env is cleared.
func TestConfigLocalAndJSON(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(audience.EnvVar, "")
	if _, err := runConfig(t, "set", "audience", "non-dev", "--local", "--dir", dir); err != nil {
		t.Fatal(err)
	}
	out, err := runConfig(t, "get", "audience", "--json", "--dir", dir)
	if err != nil {
		t.Fatal(err)
	}
	var got struct{ Key, Value, Source, Guidance string }
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if got.Key != "audience" || got.Value != audience.NonDeveloper || got.Source != audience.SourceLocal || got.Guidance != audience.Guidance(audience.NonDeveloper) {
		t.Errorf("got %+v", got)
	}
	// SENIORKIT_AUDIENCE wins, and set says so.
	t.Setenv(audience.EnvVar, "developer")
	out, err = runConfig(t, "set", "audience", "auto", "--local", "--dir", dir)
	if err != nil || !strings.Contains(out, "developer still applies here") {
		t.Errorf("no note about the override: %v\n%s", err, out)
	}
}

func TestConfigRejects(t *testing.T) {
	t.Setenv(audience.EnvVar, "")
	dir := t.TempDir()
	if _, err := runConfig(t, "get", "color", "--dir", dir); err == nil {
		t.Error("unknown key accepted")
	}
	if _, err := runConfig(t, "set", "audience", "expert", "--local", "--dir", dir); err == nil {
		t.Error("invalid value accepted")
	}
}
