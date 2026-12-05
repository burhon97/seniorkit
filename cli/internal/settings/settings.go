// Package settings merges SeniorKit's hook entries into .claude/settings.json
// and .codex/hooks.json.
// It understands the file as JSON: user keys, hooks, and permissions are
// never removed or reordered, and SeniorKit's own entries are recognized by
// their command prefix, so re-running replaces them in place.
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/burhon97/seniorkit/cli/internal/merge"
)

// Path is the settings file relative to the project root.
const Path = ".claude/settings.json"

// CodexPath is the Codex hooks file. It has the same "hooks" layout as the
// Claude Code settings; Codex runs project hooks once the user trusts them
// (the /hooks command).
const CodexPath = ".codex/hooks.json"

// BlockID is the pseudo-block recorded in the state file once SeniorKit has
// written its hooks, so hooks the user removed are not added back.
const BlockID = "hooks"

// CommandPrefix marks a hook command as SeniorKit's.
const CommandPrefix = "seniorkit hook "

// Hook is one command hook.
type Hook struct {
	Command string
	Timeout int // seconds
}

// Group is a matcher group for one hook event.
type Group struct {
	Event   string // e.g. PreToolUse
	Matcher string
	Hooks   []Hook
}

// Desired returns the hook groups SeniorKit manages.
func Desired() []Group {
	return []Group{
		{Event: "PreToolUse", Matcher: "Write|Edit|MultiEdit|NotebookEdit|Bash", Hooks: []Hook{
			{Command: CommandPrefix + "secret-scan", Timeout: 30},
		}},
		{Event: "PreToolUse", Matcher: "Bash", Hooks: []Hook{
			{Command: CommandPrefix + "pre-commit", Timeout: 600},
			{Command: CommandPrefix + "dep-audit", Timeout: 300},
		}},
	}
}

// codexShell matches the names Codex sends for running a command. Current
// Codex sends every shell tool as Bash (and file edits as apply_patch, with
// Write and Edit as matcher aliases); the other names are ones earlier Codex
// versions used, which the hook input parser also accepts.
const codexShell = `Bash|shell|local_shell|exec_command|unified_exec|container\.exec`

// DesiredCodex returns the hook groups SeniorKit manages for Codex: file
// changes arrive as apply_patch, commands as Bash.
func DesiredCodex() []Group {
	return []Group{
		{Event: "PreToolUse", Matcher: "^(apply_patch|Edit|Write|" + codexShell + ")$", Hooks: []Hook{
			{Command: CommandPrefix + "secret-scan", Timeout: 30},
		}},
		{Event: "PreToolUse", Matcher: "^(" + codexShell + ")$", Hooks: []Hook{
			{Command: CommandPrefix + "pre-commit", Timeout: 600},
			{Command: CommandPrefix + "dep-audit", Timeout: 300},
		}},
	}
}

// Options tunes a merge.
type Options struct {
	// File names the file in errors; Path when empty.
	File string
	// Written reports that SeniorKit wrote its hooks to this file before.
	Written bool
	// Previous lists the hook commands SeniorKit wrote before. One that is
	// no longer in the file was removed by the user and is not added back.
	Previous []string
}

// Merge adds or refreshes SeniorKit's hook groups in existing (nil when the
// file does not exist). Invalid JSON is an error: nothing is written then.
func Merge(existing []byte, groups []Group, opts Options) ([]byte, merge.Action, error) {
	file := opts.File
	if file == "" {
		file = Path
	}
	if existing == nil {
		root := newObject()
		apply(root, groups)
		return encode(root), merge.Create, nil
	}
	if strings.TrimSpace(string(existing)) == "" {
		existing = []byte("{}")
	}
	v, err := decode(existing)
	if err != nil {
		return nil, "", fmt.Errorf("%s is not valid JSON (%w); fix it and re-run, nothing was written", file, err)
	}
	root, ok := v.(*object)
	if !ok {
		return nil, "", fmt.Errorf("%s: the top level must be a JSON object; nothing was written", file)
	}
	if err := checkShape(root); err != nil {
		return nil, "", fmt.Errorf("%s: %w; nothing was written", file, err)
	}
	before := encode(root)
	if opts.Written && !hasOurs(root) {
		// The user removed SeniorKit's hooks on purpose.
		return existing, merge.KeptDeleted, nil
	}
	apply(root, withoutRemoved(groups, root, opts.Previous))
	after := encode(root)
	if string(after) == string(before) {
		return existing, merge.Unchanged, nil // keep the user's formatting
	}
	return after, merge.Update, nil
}

// Remove strips SeniorKit's hooks from existing, for a tool the project is
// no longer set up for. It keeps everything else: after is nil only when the
// file held nothing but SeniorKit's hooks, so it can be deleted. Unchanged
// reports that there was nothing of SeniorKit's to remove.
func Remove(existing []byte, file string) (after []byte, unchanged bool, err error) {
	v, err := decode(existing)
	if err != nil {
		return nil, false, fmt.Errorf("%s is not valid JSON (%w); fix it and re-run, nothing was written", file, err)
	}
	root, ok := v.(*object)
	if !ok {
		return nil, false, fmt.Errorf("%s: the top level must be a JSON object; nothing was written", file)
	}
	if err := checkShape(root); err != nil {
		return nil, false, fmt.Errorf("%s: %w; nothing was written", file, err)
	}
	if !hasOurs(root) {
		return existing, true, nil
	}
	apply(root, nil)
	if h, ok := root.get("hooks"); ok && len(h.(*object).keys) == 0 {
		root.del("hooks")
	}
	if len(root.keys) == 0 {
		return nil, false, nil
	}
	return encode(root), false, nil
}

// Commands lists the hook commands of groups, for Options.Previous.
func Commands(groups []Group) []string {
	var out []string
	for _, g := range groups {
		for _, h := range g.Hooks {
			out = append(out, h.Command)
		}
	}
	return out
}

// withoutRemoved drops the hooks the user took out of the file: written
// before (previous) and no longer there.
func withoutRemoved(groups []Group, root *object, previous []string) []Group {
	if len(previous) == 0 {
		return groups
	}
	present := map[string]bool{}
	if h, ok := root.get("hooks"); ok {
		for _, gs := range h.(*object).vals {
			for _, g := range gs.([]any) {
				o, ok := g.(*object)
				if !ok {
					continue
				}
				hs, _ := o.vals["hooks"].([]any)
				for _, hk := range hs {
					if ho, ok := hk.(*object); ok {
						if cmd, _ := ho.vals["command"].(string); cmd != "" {
							present[cmd] = true
						}
					}
				}
			}
		}
	}
	var out []Group
	for _, g := range groups {
		kept := slices.DeleteFunc(slices.Clone(g.Hooks), func(h Hook) bool {
			return slices.Contains(previous, h.Command) && !present[h.Command]
		})
		if len(kept) > 0 {
			out = append(out, Group{Event: g.Event, Matcher: g.Matcher, Hooks: kept})
		}
	}
	return out
}

// checkShape rejects hooks layouts that apply cannot edit safely.
func checkShape(root *object) error {
	h, ok := root.get("hooks")
	if !ok {
		return nil
	}
	hooks, ok := h.(*object)
	if !ok {
		return errors.New(`"hooks" must be an object`)
	}
	for _, ev := range hooks.keys {
		if _, ok := hooks.vals[ev].([]any); !ok {
			return fmt.Errorf(`"hooks.%s" must be an array`, ev)
		}
	}
	return nil
}

func isOurs(h any) bool {
	o, ok := h.(*object)
	if !ok {
		return false
	}
	cmd, _ := o.vals["command"].(string)
	return strings.HasPrefix(cmd, CommandPrefix)
}

func hasOurs(root *object) bool {
	h, ok := root.get("hooks")
	if !ok {
		return false
	}
	for _, groups := range h.(*object).vals {
		for _, g := range groups.([]any) {
			if o, ok := g.(*object); ok {
				if hs, ok := o.vals["hooks"].([]any); ok && slices.ContainsFunc(hs, isOurs) {
					return true
				}
			}
		}
	}
	return false
}

// apply strips SeniorKit's hooks from every event and inserts groups where
// the first of them was (or at the end), leaving user entries in order.
func apply(root *object, groups []Group) {
	var hooks *object
	if h, ok := root.get("hooks"); ok {
		hooks = h.(*object)
	} else {
		hooks = newObject()
	}
	byEvent := map[string][]any{}
	var events []string
	for _, g := range groups {
		if _, seen := byEvent[g.Event]; !seen {
			events = append(events, g.Event)
		}
		byEvent[g.Event] = append(byEvent[g.Event], g.json())
	}
	for _, ev := range hooks.keys {
		if _, ok := byEvent[ev]; !ok {
			events = append(events, ev)
		}
	}

	for _, ev := range events {
		var current []any
		if v, ok := hooks.get(ev); ok {
			current = v.([]any)
		}
		next := make([]any, 0, len(current)+len(byEvent[ev]))
		insertAt := -1
		for _, g := range current {
			o, _ := g.(*object)
			var hs []any
			if o != nil {
				hs, _ = o.vals["hooks"].([]any)
			}
			if !slices.ContainsFunc(hs, isOurs) {
				next = append(next, g)
				continue
			}
			if insertAt < 0 {
				insertAt = len(next)
			}
			kept := slices.DeleteFunc(slices.Clone(hs), isOurs)
			if len(kept) == 0 {
				continue
			}
			o.set("hooks", kept)
			next = append(next, o)
		}
		if insertAt < 0 {
			insertAt = len(next)
		}
		next = slices.Insert(next, insertAt, byEvent[ev]...)
		if len(next) == 0 {
			hooks.del(ev)
			continue
		}
		hooks.set(ev, next)
	}
	if len(hooks.keys) > 0 {
		root.set("hooks", hooks)
	}
}

func (g Group) json() any {
	o := newObject()
	o.set("matcher", g.Matcher)
	hs := make([]any, 0, len(g.Hooks))
	for _, h := range g.Hooks {
		ho := newObject()
		ho.set("type", "command")
		ho.set("command", h.Command)
		if h.Timeout > 0 {
			ho.set("timeout", json.Number(fmt.Sprint(h.Timeout)))
		}
		hs = append(hs, ho)
	}
	o.set("hooks", hs)
	return o
}
