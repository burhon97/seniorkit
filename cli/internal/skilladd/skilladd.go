// Package skilladd installs an agent skill that was downloaded and reviewed
// outside the project (by /seniorkit:skills, in a temporary folder) into the
// project's skill folders, and records which team members load it. The CLI
// does the writing, not the AI session, so the result is the same in every
// permission mode and nothing unreviewed slips in: pre-approved tools are
// stripped, scripts stay out unless asked for, and symlinks are never
// followed.
package skilladd

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/burhon97/seniorkit/cli/internal/fsx"
	"github.com/burhon97/seniorkit/cli/internal/secrets"
)

// TeamPath is where each member's skills are recorded (see generate.TeamPath).
const TeamPath = ".seniorkit/team.json"

// Limits on one skill: it is reference text, not a code base.
const (
	maxFiles     = 300
	maxFileSize  = 512 << 10
	maxTotalSize = 4 << 20
)

var (
	nameRe   = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
	memberRe = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}$`)
)

// docExt are the files a skill may bring without --with-scripts: text an
// agent reads. Anything else (scripts, binaries) can act, so it needs a yes.
var docExt = map[string]bool{".md": true, ".txt": true, ".json": true, ".yaml": true, ".yml": true, ".toml": true, "": true}

// inScriptDir reports a file without an extension in a scripts/ or bin/
// folder: an executable, whatever it starts with.
func inScriptDir(p string) bool {
	if path.Ext(p) != "" {
		return false
	}
	for _, d := range strings.Split(path.Dir(p), "/") {
		if strings.EqualFold(d, "scripts") || strings.EqualFold(d, "bin") {
			return true
		}
	}
	return false
}

// shebang reports a file that starts with #!, after an optional UTF-8 byte
// order mark and leading whitespace.
func shebang(data []byte) bool {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	return bytes.HasPrefix(bytes.TrimLeft(data, " \t\r\n"), []byte("#!"))
}

// skipDirs are never part of an installed skill.
var skipDirs = map[string]bool{".git": true, "node_modules": true, "evals": true, ".github": true}

// Options says what to install and for whom.
type Options struct {
	Root string // the project
	From string // the folder that holds SKILL.md
	Name string // the skill's name; its frontmatter name when empty
	// SkillDirs are the project folders to install into, relative to Root
	// (.claude/skills, .agents/skills).
	SkillDirs []string
	Core      []string // team members that preload it
	OnDemand  []string // team members that load it when a task needs it
	Source    string   // where it came from, for SOURCE.txt
	Commit    string
	Exclude   []string // globs (path or base name) of files to leave out
	// RemoveLines trims parts of files the review advised against, as
	// "path:from-to" (1-based, inclusive, counted in the downloaded file).
	RemoveLines []string
	// WithScripts also installs files that are not documents.
	WithScripts bool
	// Replace overwrites a skill of the same name that is already there.
	Replace bool
}

// Result reports what was installed.
type Result struct {
	Name          string   `json:"name"`
	Dirs          []string `json:"dirs"`
	Files         []string `json:"files"`
	Skipped       []string `json:"skipped"`       // left out, with the reason
	StrippedTools bool     `json:"strippedTools"` // a tool pre-approval was removed from SKILL.md
	Trimmed       []string `json:"trimmed"`       // line ranges removed, as given
	Core          []string `json:"core"`
	OnDemand      []string `json:"onDemand"`
}

type file struct {
	rel  string
	data []byte
}

// Add validates the skill in o.From and installs it.
func Add(o Options) (*Result, error) {
	for _, m := range append(slices.Clone(o.Core), o.OnDemand...) {
		if !memberRe.MatchString(m) {
			return nil, fmt.Errorf("%q is not a team member name (for example backend-dev)", m)
		}
	}
	if len(o.SkillDirs) == 0 {
		return nil, errors.New("no skill folder to install into")
	}
	files, skipped, err := collect(o)
	if err != nil {
		return nil, err
	}
	if err := trim(files, o.RemoveLines); err != nil {
		return nil, err
	}
	// A file without an extension can still be a script (#!/bin/sh). It is
	// judged by what would be installed, after the trims.
	if !o.WithScripts {
		files = slices.DeleteFunc(files, func(f file) bool {
			if !shebang(f.data) {
				return false
			}
			skipped = append(skipped, f.rel+" (a script; --with-scripts installs it)")
			return true
		})
	}
	i := slices.IndexFunc(files, func(f file) bool { return f.rel == "SKILL.md" })
	if i < 0 {
		return nil, fmt.Errorf("%s has no SKILL.md: pass the skill's own folder", o.From)
	}
	md, name, stripped, err := cleanSkillMD(files[i].data, o.Name)
	if err != nil {
		return nil, err
	}
	files[i].data = md
	if o.Source != "" && !slices.ContainsFunc(files, func(f file) bool { return f.rel == "SOURCE.txt" }) {
		src := "Source: " + oneLine(o.Source) + "\n"
		if o.Commit != "" {
			src += "Commit: " + oneLine(o.Commit) + "\n"
		}
		src += "Installed by `seniorkit skill add` after review; only descriptive frontmatter keys kept.\n"
		for _, t := range o.RemoveLines {
			src += "Trimmed: lines " + oneLine(t) + " of the downloaded file were left out.\n"
		}
		files = append(files, file{"SOURCE.txt", []byte(src)})
	}

	// A real key in a skill is a leak like anywhere else.
	sc, err := secrets.Load(o.Root)
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		if found := sc.ScanFile(o.SkillDirs[0]+"/"+name+"/"+f.rel, f.data); len(found) > 0 {
			return nil, fmt.Errorf("%s contains what looks like a secret (%s, line %d): not installed", f.rel, found[0].Description, found[0].Line)
		}
	}

	res := &Result{Name: name, Skipped: skipped, StrippedTools: stripped, Trimmed: o.RemoveLines, Core: o.Core, OnDemand: o.OnDemand}
	for _, dir := range o.SkillDirs {
		target := dir + "/" + name
		if _, err := os.Lstat(filepath.Join(o.Root, filepath.FromSlash(target))); err == nil && !o.Replace {
			return nil, fmt.Errorf("%s already exists: it is yours, so it is not overwritten (--replace overwrites it)", target)
		}
	}
	for _, dir := range o.SkillDirs {
		target := dir + "/" + name
		for _, f := range files {
			if err := fsx.WriteFileAtomicIn(o.Root, target+"/"+f.rel, f.data, 0o644); err != nil {
				return nil, err
			}
		}
		res.Dirs = append(res.Dirs, target)
	}
	for _, f := range files {
		res.Files = append(res.Files, f.rel)
	}
	if len(o.Core)+len(o.OnDemand) > 0 {
		if err := record(o.Root, name, o.Core, o.OnDemand); err != nil {
			return nil, err
		}
	}
	return res, nil
}

// collect reads the skill's files. Symlinks are skipped, never followed.
func collect(o Options) (files []file, skipped []string, err error) {
	root, err := os.OpenRoot(o.From)
	if err != nil {
		return nil, nil, fmt.Errorf("open %s: %w", o.From, err)
	}
	defer func() { _ = root.Close() }()
	total := 0
	err = fs.WalkDir(root.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != "." && skipDirs[d.Name()] {
				skipped = append(skipped, p+"/ (not part of a skill)")
				return fs.SkipDir
			}
			return nil
		}
		switch {
		case !d.Type().IsRegular():
			skipped = append(skipped, p+" (not a regular file)")
			return nil
		case slices.ContainsFunc(o.Exclude, func(g string) bool { return matches(g, p) }):
			skipped = append(skipped, p+" (excluded)")
			return nil
		case !o.WithScripts && (!docExt[strings.ToLower(path.Ext(p))] || inScriptDir(p)):
			skipped = append(skipped, p+" (not a document; --with-scripts installs it)")
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if info.Size() > maxFileSize {
			skipped = append(skipped, fmt.Sprintf("%s (larger than %d KB)", p, maxFileSize>>10))
			return nil
		}
		data, err := root.ReadFile(p)
		if err != nil {
			return err
		}
		if bytes.IndexByte(data, 0) >= 0 {
			skipped = append(skipped, p+" (binary)")
			return nil
		}
		if total += len(data); len(files) >= maxFiles || total > maxTotalSize {
			return fmt.Errorf("the skill is larger than %d files or %d MB: install the part this project needs (--exclude)", maxFiles, maxTotalSize>>20)
		}
		files = append(files, file{p, data})
		return nil
	})
	return files, skipped, err
}

// trim removes line ranges from the collected files. Ranges of one file are
// all counted in the file as downloaded, so they are applied from the end.
func trim(files []file, specs []string) error {
	type span struct{ from, to int }
	byFile := map[string][]span{}
	for _, spec := range specs {
		i := strings.LastIndex(spec, ":")
		var sp span
		if i < 0 {
			return fmt.Errorf("--remove-lines %q: want path:from-to, for example SKILL.md:40-52", spec)
		}
		if n, _ := fmt.Sscanf(spec[i+1:], "%d-%d", &sp.from, &sp.to); n != 2 || sp.from < 1 || sp.to < sp.from {
			return fmt.Errorf("--remove-lines %q: want path:from-to, for example SKILL.md:40-52", spec)
		}
		byFile[spec[:i]] = append(byFile[spec[:i]], sp)
	}
	for rel, spans := range byFile {
		i := slices.IndexFunc(files, func(f file) bool { return f.rel == rel })
		if i < 0 {
			return fmt.Errorf("--remove-lines %s: no such file in the skill (or it is left out)", rel)
		}
		lines := strings.SplitAfter(string(files[i].data), "\n")
		slices.SortFunc(spans, func(a, b span) int { return b.from - a.from })
		for j, sp := range spans {
			if sp.to > len(lines) || (j > 0 && sp.to >= spans[j-1].from) {
				return fmt.Errorf("--remove-lines %s:%d-%d: outside the file's %d lines, or overlapping another range", rel, sp.from, sp.to, len(lines))
			}
			lines = slices.Delete(lines, sp.from-1, sp.to)
		}
		files[i].data = []byte(strings.Join(lines, ""))
	}
	return nil
}

func matches(glob, p string) bool {
	if ok, _ := path.Match(glob, p); ok {
		return true
	}
	if ok, _ := path.Match(glob, path.Base(p)); ok {
		return true
	}
	return strings.HasPrefix(p, strings.TrimSuffix(glob, "/")+"/")
}

// keptKeys are the frontmatter keys an installed skill keeps. Everything
// else is dropped: a skill must not approve tools for itself (allowed-tools,
// under any spelling), choose a model, or register hooks.
var keptKeys = map[string]bool{"name": true, "description": true, "license": true, "metadata": true, "compatibility": true, "version": true, "author": true}

// cleanSkillMD parses SKILL.md's frontmatter as YAML, keeps only the keys in
// keptKeys, and sets its name to the folder name. stripped reports that a
// tool pre-approval was among the dropped keys.
func cleanSkillMD(data []byte, want string) (out []byte, name string, stripped bool, err error) {
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	rest, ok := strings.CutPrefix(text, "---\n")
	front, body, ok2 := strings.Cut(rest, "\n---\n")
	if !ok || !ok2 {
		return nil, "", false, errors.New("SKILL.md has no frontmatter (--- name and description ---)")
	}
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(front), &doc); err != nil {
		return nil, "", false, fmt.Errorf("SKILL.md frontmatter is not valid YAML: %w", err)
	}
	if len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, "", false, errors.New("SKILL.md frontmatter must be a list of keys and values")
	}
	m := doc.Content[0]
	clean := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	hasDesc := false
	for i := 0; i+1 < len(m.Content); i += 2 {
		k, v := m.Content[i], m.Content[i+1]
		if k.Kind != yaml.ScalarNode || hasAlias(k) || hasAlias(v) {
			return nil, "", false, errors.New("SKILL.md frontmatter uses anchors, aliases, or a key that is not plain text: not installed")
		}
		key := strings.ToLower(strings.TrimSpace(k.Value))
		switch {
		case key == "name":
			if v.Kind == yaml.ScalarNode {
				name = strings.TrimSpace(v.Value)
			}
			continue // written back below
		case !keptKeys[key]:
			if strings.Contains(strings.NewReplacer("_", "", "-", "", " ", "").Replace(key), "tool") {
				stripped = true
			}
			continue
		case key == "description":
			hasDesc = v.Kind == yaml.ScalarNode && strings.TrimSpace(v.Value) != ""
		}
		clean.Content = append(clean.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, v)
	}
	if want != "" {
		name = want
	}
	switch {
	case !nameRe.MatchString(name):
		return nil, "", false, fmt.Errorf("skill name %q: want lowercase letters, digits, and hyphens (pass --name)", name)
	case !hasDesc:
		return nil, "", false, errors.New("SKILL.md has no description: agents cannot tell when to use it")
	}
	clean.Content = append([]*yaml.Node{{Kind: yaml.ScalarNode, Tag: "!!str", Value: "name"}, {Kind: yaml.ScalarNode, Tag: "!!str", Value: name}}, clean.Content...)
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(clean); err != nil {
		return nil, "", false, err
	}
	_ = enc.Close()
	return []byte("---\n" + buf.String() + "---\n" + body), name, stripped, nil
}

// hasAlias reports an anchor or alias anywhere in n: a kept value must not
// pull in a dropped one.
func hasAlias(n *yaml.Node) bool {
	if n.Kind == yaml.AliasNode || n.Anchor != "" {
		return true
	}
	return slices.ContainsFunc(n.Content, hasAlias)
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

type teamFile struct {
	SchemaVersion int                 `json:"schemaVersion"`
	Skills        map[string][]string `json:"skills,omitempty"`
	OnDemand      map[string][]string `json:"onDemand,omitempty"`
}

// record adds the skill to each member's list in TeamPath.
func record(root, name string, core, onDemand []string) error {
	tf := teamFile{SchemaVersion: 1}
	data, err := fsx.ReadFileIn(root, TeamPath)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return fmt.Errorf("read %s: %w", TeamPath, err)
	default:
		if err := json.Unmarshal(data, &tf); err != nil {
			return fmt.Errorf("%s is not valid JSON (%w); fix it or delete it", TeamPath, err)
		}
	}
	tf.SchemaVersion = 1
	if tf.Skills == nil {
		tf.Skills = map[string][]string{}
	}
	if tf.OnDemand == nil {
		tf.OnDemand = map[string][]string{}
	}
	drop := func(m map[string][]string, member string) {
		if m[member] = slices.DeleteFunc(m[member], func(n string) bool { return n == name }); len(m[member]) == 0 {
			delete(m, member)
		}
	}
	for _, m := range core {
		drop(tf.OnDemand, m)
		if !slices.Contains(tf.Skills[m], name) {
			tf.Skills[m] = append(tf.Skills[m], name)
		}
	}
	for _, m := range onDemand {
		if slices.Contains(core, m) {
			continue
		}
		drop(tf.Skills, m)
		if !slices.Contains(tf.OnDemand[m], name) {
			tf.OnDemand[m] = append(tf.OnDemand[m], name)
		}
	}
	out, err := json.MarshalIndent(tf, "", "  ")
	if err != nil {
		return err
	}
	return fsx.WriteFileAtomicIn(root, TeamPath, append(out, '\n'), 0o644)
}

// AgentOptions says which downloaded agent to install as which team member.
type AgentOptions struct {
	Root   string
	From   string // the agent's Markdown file
	Member string // the team member it becomes, e.g. backend-dev
	// Skills are the member's core skills, written to its frontmatter so it
	// starts with them loaded like the built-in agent it replaces.
	Skills []string
	Source string
	Commit string
	// Replace overwrites an agent the user already made their own.
	Replace bool
	// Claude and Codex are the agent files to write, relative to Root; an
	// empty one is skipped. ToCodex converts the Markdown agent for Codex.
	Claude  string
	Codex   string
	ToCodex func(md string) []byte
	// Own reports whether the file at rel is the user's (not SeniorKit's
	// unchanged built-in agent), and so must not be overwritten silently.
	Own func(rel string, existing []byte) bool
}

// agentKeys are the frontmatter keys an installed agent keeps. model is
// always inherit, so the agent runs on the session's or the task's model;
// hooks, permission modes, and MCP servers never come from the web.
var agentKeys = map[string]bool{"description": true, "tools": true, "color": true}

const maxAgentSize = 256 << 10

// AddAgent installs a reviewed agent file as a team member's agent. It
// returns the paths written.
func AddAgent(o AgentOptions) ([]string, error) {
	if !memberRe.MatchString(o.Member) {
		return nil, fmt.Errorf("%q is not a team member name (for example backend-dev)", o.Member)
	}
	info, err := os.Lstat(o.From)
	switch {
	case err != nil:
		return nil, err
	case !info.Mode().IsRegular():
		return nil, fmt.Errorf("%s is not a regular file", o.From)
	case info.Size() > maxAgentSize:
		return nil, fmt.Errorf("%s is larger than %d KB: an agent is a prompt, not a manual", o.From, maxAgentSize>>10)
	}
	data, err := os.ReadFile(o.From) //nolint:gosec // G304: the file the user named, checked above
	if err != nil {
		return nil, err
	}
	md, err := cleanAgentMD(data, o)
	if err != nil {
		return nil, err
	}
	sc, err := secrets.Load(o.Root)
	if err != nil {
		return nil, err
	}
	if found := sc.ScanFile(".claude/skills/agent/"+o.Member+".md", md); len(found) > 0 {
		return nil, fmt.Errorf("the agent contains what looks like a secret (%s, line %d): not installed", found[0].Description, found[0].Line)
	}
	targets := map[string][]byte{}
	if o.Claude != "" {
		targets[o.Claude] = md
	}
	if o.Codex != "" && o.ToCodex != nil {
		targets[o.Codex] = o.ToCodex(string(md))
	}
	for rel := range targets {
		existing, err := fsx.ReadFileIn(o.Root, rel)
		if err == nil && o.Own != nil && o.Own(rel, existing) && !o.Replace {
			return nil, fmt.Errorf("%s is already your own agent: it is not overwritten (--replace overwrites it)", rel)
		}
	}
	var written []string
	for _, rel := range slices.Sorted(maps.Keys(targets)) {
		if err := fsx.WriteFileAtomicIn(o.Root, rel, targets[rel], 0o644); err != nil {
			return written, err
		}
		written = append(written, rel)
	}
	return written, nil
}

// cleanAgentMD keeps the agent's prompt and its description, tools, and
// color, names it after the member, and sets model: inherit and its skills.
func cleanAgentMD(data []byte, o AgentOptions) ([]byte, error) {
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	rest, ok := strings.CutPrefix(text, "---\n")
	front, body, ok2 := strings.Cut(rest, "\n---\n")
	if !ok || !ok2 {
		return nil, errors.New("the agent file has no frontmatter (--- name and description ---)")
	}
	if strings.TrimSpace(body) == "" {
		return nil, errors.New("the agent file has no prompt after its frontmatter")
	}
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(front), &doc); err != nil {
		return nil, fmt.Errorf("the agent's frontmatter is not valid YAML: %w", err)
	}
	if len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, errors.New("the agent's frontmatter must be a list of keys and values")
	}
	str := func(v string) *yaml.Node { return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: v} }
	clean := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{str("name"), str(o.Member)}}
	hasDesc := false
	m := doc.Content[0]
	for i := 0; i+1 < len(m.Content); i += 2 {
		k, v := m.Content[i], m.Content[i+1]
		if k.Kind != yaml.ScalarNode || hasAlias(k) || hasAlias(v) {
			return nil, errors.New("the agent's frontmatter uses anchors, aliases, or a key that is not plain text: not installed")
		}
		key := strings.ToLower(strings.TrimSpace(k.Value))
		if !agentKeys[key] {
			continue
		}
		if key == "description" {
			hasDesc = v.Kind == yaml.ScalarNode && strings.TrimSpace(v.Value) != ""
		}
		clean.Content = append(clean.Content, str(key), v)
	}
	if !hasDesc {
		return nil, errors.New("the agent has no description: Claude cannot tell when to use it")
	}
	clean.Content = append(clean.Content, str("model"), str("inherit"))
	if len(o.Skills) > 0 {
		list := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		for _, s := range o.Skills {
			if !nameRe.MatchString(s) {
				return nil, fmt.Errorf("%q is not a skill name", s)
			}
			list.Content = append(list.Content, str(s))
		}
		clean.Content = append(clean.Content, str("skills"), list)
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(clean); err != nil {
		return nil, err
	}
	_ = enc.Close()
	note := ""
	if o.Source != "" {
		note = "\n<!-- Source: " + strings.ReplaceAll(oneLine(o.Source), "--", "-") + " @ " + strings.ReplaceAll(oneLine(o.Commit), "--", "-") + "; installed by `seniorkit agent add` after review. -->\n"
	}
	return []byte("---\n" + buf.String() + "---\n" + strings.TrimRight(body, "\n") + "\n" + note), nil
}

// ValidAgentName reports whether name can be an agent's file name: lowercase
// letters, digits, and hyphens, starting with a letter.
func ValidAgentName(name string) bool { return memberRe.MatchString(name) }
