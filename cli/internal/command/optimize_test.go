package command

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestOptimizeCommand(t *testing.T) {
	out, err := execute(t, "", "optimize", "speed")
	if exitCode(err) != ExitFailure || !strings.Contains(err.Error(), `unknown scope "speed"`) {
		t.Fatalf("unknown scope: exit %d %v\n%s", exitCode(err), err, out)
	}
	_, err = execute(t, "", "optimize", "--measure", "--compare")
	if exitCode(err) != ExitFailure {
		t.Fatalf("--measure with --compare: exit %d", exitCode(err))
	}
	_, err = execute(t, "", "optimize", "--compare", "-C", t.TempDir())
	if exitCode(err) != ExitFailure || !strings.Contains(err.Error(), "no baseline") {
		t.Fatalf("--compare without a baseline: exit %d %v", exitCode(err), err)
	}

	out, err = execute(t, "", "optimize", "backend,frontend", "--json", "-C", "../../../testdata/fixtures/go-api-clean")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	var res struct {
		Command string
		Report  struct {
			Scope []string
			Areas []struct {
				Area     string
				Selected bool
			}
			Notes []string
		}
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	var selected []string
	for _, a := range res.Report.Areas {
		if a.Selected {
			selected = append(selected, a.Area)
		}
	}
	if res.Command != "optimize" || strings.Join(res.Report.Scope, ",") != "backend,frontend" || strings.Join(selected, ",") != "backend" {
		t.Errorf("report: %+v, selected %v", res, selected)
	}

	out, err = execute(t, "", "optimize", "-C", "../../../testdata/fixtures/go-api-clean")
	if err != nil || !strings.Contains(out, "+ backend") || !strings.Contains(out, "- frontend") {
		t.Errorf("text report: %v\n%s", err, out)
	}
}

func TestOptimizeSuggest(t *testing.T) {
	const fx = "../../../testdata/fixtures/go-api-clean"
	if _, err := execute(t, "", "optimize", "build", "--suggest", "-C", fx); exitCode(err) != ExitFailure {
		t.Errorf("--suggest with a scope: exit %d", exitCode(err))
	}
	out, err := execute(t, "", "optimize", "--suggest", "--json", "-C", fx)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	var res struct {
		Report     any
		Suggestion *struct {
			Leads   int
			Command string
		}
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if res.Report != nil || res.Suggestion == nil || res.Suggestion.Leads == 0 || !strings.HasPrefix(res.Suggestion.Command, "/seniorkit:optimize") {
		t.Errorf("suggestion: %s", out)
	}

	// The text audit ends with the same suggestion; JSON stays as its schema says.
	out, _ = execute(t, "", "audit", "-C", fx)
	if !strings.Contains(out, "Optimization: ") || !strings.Contains(out, "/seniorkit:optimize") {
		t.Errorf("text audit has no suggestion:\n%s", out)
	}
	out, _ = execute(t, "", "audit", "--format", "json", "-C", fx)
	if strings.Contains(out, "Optimization: ") {
		t.Errorf("JSON audit has the suggestion text")
	}

	// A clean project gets no suggestion.
	dir := t.TempDir()
	if out, err := execute(t, "", "optimize", "--suggest", "-C", dir); err != nil || !strings.Contains(out, "no leads found") {
		t.Errorf("empty project: %v\n%s", err, out)
	}
}
