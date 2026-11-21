package settings

import (
	"strings"
	"testing"

	"github.com/burhon97/senior-kit/cli/internal/merge"
)

const userSettings = `{
  "permissions": {
    "allow": ["Bash(npm test:*)", "Read"],
    "deny": ["Read(./.env)"]
  },
  "hooks": {
    "PostToolUse": [
      {
        "matcher": "Write|Edit",
        "hooks": [{ "type": "command", "command": "prettier --write \"$FILE\"" }]
      }
    ],
    "PreToolUse": [
      {
        "matcher": "Bash",
        "hooks": [{ "type": "command", "command": "./scripts/guard.sh" }]
      }
    ]
  },
  "model": "opus",
  "env": { "RATIO": 1.50 }
}
`

func TestCreate(t *testing.T) {
	out, act, err := Merge(nil, Desired(), Options{})
	if err != nil || act != merge.Create {
		t.Fatalf("got %s, %v", act, err)
	}
	for _, want := range []string{`"seniorkit hook secret-scan"`, `"seniorkit hook pre-commit"`, `"timeout": 600`} {
		if !strings.Contains(string(out), want) {
			t.Errorf("missing %s in\n%s", want, out)
		}
	}
}

func TestPreservesUserContentAndOrder(t *testing.T) {
	out, act, err := Merge([]byte(userSettings), Desired(), Options{})
	if err != nil || act != merge.Update {
		t.Fatalf("got %s, %v", act, err)
	}
	s := string(out)
	// Every user value survives, numbers keep their spelling.
	for _, want := range []string{`"Bash(npm test:*)"`, `"Read(./.env)"`, `prettier --write \"$FILE\"`, `"./scripts/guard.sh"`, `"model": "opus"`, `"RATIO": 1.50`} {
		if !strings.Contains(s, want) {
			t.Errorf("lost %s", want)
		}
	}
	// Key order is kept and our groups go after the user's PreToolUse group.
	assertOrder(t, s, `"permissions"`, `"hooks"`, `"PostToolUse"`, `"PreToolUse"`, `./scripts/guard.sh`, `seniorkit hook secret-scan`, `"model"`, `"env"`)

	// Re-running is a no-op that keeps the file byte for byte.
	again, act, err := Merge(out, Desired(), Options{Written: true})
	if err != nil || act != merge.Unchanged || string(again) != s {
		t.Fatalf("second merge: %s, %v", act, err)
	}
}

func TestRefreshInPlace(t *testing.T) {
	// The user moved our group to the front and an old version added an extra hook.
	in := `{"hooks": {"PreToolUse": [
  {"matcher": "Bash", "hooks": [{"type": "command", "command": "seniorkit hook old-check"}, {"type": "command", "command": "mine.sh"}]},
  {"matcher": "Write", "hooks": [{"type": "command", "command": "other.sh"}]}
]}}`
	out, _, err := Merge([]byte(in), Desired(), Options{Written: true})
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if strings.Contains(s, "old-check") {
		t.Error("stale seniorkit hook kept")
	}
	// Ours are inserted where the old one was; the user's hook shares no group with ours.
	assertOrder(t, s, "seniorkit hook secret-scan", "seniorkit hook pre-commit", "mine.sh", "other.sh")
}

func TestKeepsDeletedHooksDeleted(t *testing.T) {
	in := []byte(`{"hooks": {"PreToolUse": [{"matcher": "Bash", "hooks": [{"type": "command", "command": "mine.sh"}]}]}}` + "\n")
	out, act, err := Merge(in, Desired(), Options{Written: true})
	if err != nil || act != merge.KeptDeleted || string(out) != string(in) {
		t.Fatalf("got %s, %v", act, err)
	}
}

func TestInvalidJSONIsRejected(t *testing.T) {
	for name, in := range map[string]string{
		"syntax":        "{\n  \"hooks\": {,\n}",
		"trailing":      `{"a": 1} {"b": 2}`,
		"duplicate key": `{"a": 1, "a": 2}`,
		"not object":    `[1, 2]`,
		"hooks shape":   `{"hooks": []}`,
		"event shape":   `{"hooks": {"PreToolUse": {}}}`,
	} {
		t.Run(name, func(t *testing.T) {
			_, _, err := Merge([]byte(in), Desired(), Options{})
			if err == nil || !strings.Contains(err.Error(), "nothing was written") {
				t.Fatalf("want a rejection, got %v", err)
			}
		})
	}
}

func TestEmptyFile(t *testing.T) {
	out, act, err := Merge([]byte("  \n"), Desired(), Options{})
	if err != nil || act != merge.Update || !strings.Contains(string(out), "secret-scan") {
		t.Fatalf("got %s, %v", act, err)
	}
}

func assertOrder(t *testing.T, s string, parts ...string) {
	t.Helper()
	at := -1
	for _, p := range parts {
		i := strings.Index(s, p)
		if i < 0 {
			t.Fatalf("missing %q", p)
		}
		if i < at {
			t.Fatalf("%q is out of order in\n%s", p, s)
		}
		at = i
	}
}

// Remove takes out only SeniorKit's hooks: the user's hooks and settings
// stay, and a file that held nothing else can be deleted.
func TestRemove(t *testing.T) {
	ours, _, err := Merge(nil, DesiredCodex(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if after, unchanged, err := Remove(ours, CodexPath); err != nil || unchanged || after != nil {
		t.Fatalf("only ours: after %q unchanged %v err %v, want nil (delete)", after, unchanged, err)
	}

	user := []byte(`{"model": "x", "hooks": {"PreToolUse": [{"matcher": "^Bash$", "hooks": [{"type": "command", "command": "make lint"}]}]}}`)
	mixed, _, err := Merge(user, DesiredCodex(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	after, unchanged, err := Remove(mixed, CodexPath)
	if err != nil || unchanged {
		t.Fatalf("mixed: unchanged %v err %v", unchanged, err)
	}
	got := string(after)
	if strings.Contains(got, CommandPrefix) || !strings.Contains(got, `"make lint"`) || !strings.Contains(got, `"model": "x"`) {
		t.Fatalf("mixed: %s", got)
	}

	if _, unchanged, err := Remove(user, CodexPath); err != nil || !unchanged {
		t.Fatalf("no SeniorKit hooks: unchanged %v err %v", unchanged, err)
	}
	if _, _, err := Remove([]byte("{"), CodexPath); err == nil {
		t.Fatal("invalid JSON accepted")
	}
}

// One hook the user removed stays removed, the others are kept current, and
// a hook new in this version is still added.
func TestKeepsOneRemovedHookRemoved(t *testing.T) {
	full, _, err := Merge(nil, Desired(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	without := strings.Replace(string(full), `,
          {
            "type": "command",
            "command": "seniorkit hook dep-audit",
            "timeout": 300
          }`, "", 1)
	if without == string(full) {
		t.Fatalf("could not remove the hook from:\n%s", full)
	}
	got, action, err := Merge([]byte(without), Desired(), Options{Written: true, Previous: Commands(Desired())})
	if err != nil || action != merge.Unchanged || strings.Contains(string(got), "dep-audit") {
		t.Fatalf("action %v, err %v:\n%s", action, err, got)
	}
	// Without the record of what was written (an older state file), or after
	// --reset-block, every hook is put back.
	got, action, err = Merge([]byte(without), Desired(), Options{Written: true})
	if err != nil || action != merge.Update || !strings.Contains(string(got), "dep-audit") {
		t.Fatalf("action %v, err %v:\n%s", action, err, got)
	}
	// A hook this version adds was never written, so it is not "removed".
	previous := []string{CommandPrefix + "secret-scan", CommandPrefix + "dep-audit"}
	got, _, err = Merge([]byte(without), Desired(), Options{Written: true, Previous: previous})
	if err != nil || strings.Contains(string(got), "dep-audit") || !strings.Contains(string(got), "pre-commit") {
		t.Fatalf("err %v:\n%s", err, got)
	}
}
