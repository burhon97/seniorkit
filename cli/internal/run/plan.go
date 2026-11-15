// Package run builds several plan tasks at once: each in its own git
// worktree, each by a headless Claude session running /seniorkit:build, with
// as many sessions as the user's Claude usage limits leave room for.
package run

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// PlanDir holds the user's task plan (see /seniorkit:plan).
const PlanDir = "plan"

// Task is one task of the plan.
type Task struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Done    bool     `json:"done"`
	Depends []string `json:"dependsOn,omitempty"`
	Size    string   `json:"size,omitempty"` // S, M, or L
	Area    string   `json:"area,omitempty"`
	// Model is the tier the plan asks for (its Model line), if any.
	Model ModelTier `json:"planModel,omitempty"`
	File  string    `json:"file"`
	// Exclusive tasks change the database schema or the dependencies, which
	// conflict with any parallel work, so they run alone.
	Exclusive bool `json:"exclusive,omitempty"`
	num       int
	text      string
}

var (
	taskRe      = regexp.MustCompile(`^\s*[-*]\s+\[([ xX])\]\s+\*\*(T-(\d+))\*\*\s*(.*)$`)
	fieldRe     = regexp.MustCompile(`^\s*(?:[-*]\s+)?\**(Depends on|Size|Area|Model)\**\s*:\s*\**\s*(.*)$`)
	taskIDRe    = regexp.MustCompile(`T-\d+`)
	exclusiveRe = regexp.MustCompile(`(?i)\b(database|schema|migrations?|migrate|install|dependenc(y|ies)|packages?|lockfile)\b`)
	headingRe   = regexp.MustCompile(`^\s*#`)
)

// LoadPlan reads every task of the phase files in plan/ (all Markdown files
// except README.md), in file and line order.
func LoadPlan(root string) ([]Task, error) {
	files, err := filepath.Glob(filepath.Join(root, PlanDir, "*.md"))
	if err != nil {
		return nil, err
	}
	slices.Sort(files)
	var tasks []Task
	for _, f := range files {
		if strings.EqualFold(filepath.Base(f), "README.md") {
			continue
		}
		data, err := os.ReadFile(f) //nolint:gosec // G304: plan files under the project root
		if err != nil {
			return nil, err
		}
		rel, _ := filepath.Rel(root, f)
		tasks = append(tasks, parsePlan(string(data), filepath.ToSlash(rel))...)
	}
	if len(tasks) == 0 {
		return nil, fmt.Errorf("no tasks in %s/: run /seniorkit:plan first (a plan kept only in a project-management tool cannot run in parallel)", PlanDir)
	}
	return tasks, nil
}

func parsePlan(src, file string) []Task {
	var tasks []Task
	var cur *Task
	flush := func() {
		if cur != nil {
			cur.Exclusive = exclusiveRe.MatchString(cur.text)
			tasks = append(tasks, *cur)
			cur = nil
		}
	}
	for line := range strings.SplitSeq(src, "\n") {
		if m := taskRe.FindStringSubmatch(line); m != nil {
			flush()
			n, _ := strconv.Atoi(m[3])
			cur = &Task{ID: m[2], num: n, Title: strings.TrimSpace(m[4]), Done: m[1] != " ", File: file, text: line}
			continue
		}
		if cur == nil {
			continue
		}
		if headingRe.MatchString(line) {
			flush()
			continue
		}
		cur.text += "\n" + line
		m := fieldRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		value := strings.TrimSpace(strings.Trim(m[2], "* "))
		switch m[1] {
		case "Depends on":
			cur.Depends = taskIDRe.FindAllString(value, -1)
		case "Size":
			if s := strings.ToUpper(value); s != "" && strings.Contains("SML", s[:1]) {
				cur.Size = s[:1]
			}
		case "Area":
			cur.Area = strings.ToLower(value)
		case "Model":
			first, _, _ := strings.Cut(value, " ")
			if t, ok := ParseModelTier(strings.Trim(first, ",.;()")); ok {
				cur.Model = t
			}
		}
	}
	flush()
	return tasks
}

// Ready returns the open tasks whose dependencies are all done, in plan
// order. A dependency that is not in the plan blocks the task.
func Ready(tasks []Task) []Task {
	done := map[string]bool{}
	for _, t := range tasks {
		done[t.ID] = t.Done
	}
	var out []Task
	for _, t := range tasks {
		if t.Done {
			continue
		}
		ok := true
		for _, d := range t.Depends {
			if !done[d] {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, t)
		}
	}
	return out
}

// conflicts reports whether two tasks must not run at the same time.
func conflicts(a, b Task) bool {
	return a.Exclusive || b.Exclusive || (a.Area != "" && a.Area == b.Area)
}
