// Package render turns selected rules into the managed blocks of CLAUDE.md
// and AGENTS.md. Both files come from the same rules; only the intro and
// target-specific rules differ.
package render

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/burhon97/senior-kit/cli/internal/model"
)

// Block is one managed section: its id and body (the lines between markers,
// each ending in "\n").
type Block struct {
	ID   string
	Body string
}

// Hash returns the short content hash stored in the block's begin marker.
func (b Block) Hash() string { return Hash(b.Body) }

// Hash returns the 12-hex-digit SHA-256 prefix of body.
func Hash(body string) string {
	sum := sha256.Sum256([]byte(body))
	return hex.EncodeToString(sum[:])[:12]
}

// Target describes one output file.
type Target struct {
	Name  string // model target: model.TargetClaude or model.TargetAgents
	File  string
	Intro string
}

// Targets lists every file init and update manage, in write order.
var Targets = []Target{
	{
		Name: model.TargetClaude,
		File: "CLAUDE.md",
		Intro: "# CLAUDE.md\n\nProject guidance for Claude Code. Blocks between `seniorkit` markers are managed by\n" +
			"SeniorKit (`seniorkit update`); add your own rules outside them and they are kept.\n",
	},
	{
		Name: model.TargetAgents,
		File: "AGENTS.md",
		Intro: "# AGENTS.md\n\nProject guidance for AI coding agents. Blocks between `seniorkit` markers are managed by\n" +
			"SeniorKit (`seniorkit update`); add your own rules outside them and they are kept.\n",
	},
}

var sectionTitles = map[string]string{
	"stack":        "Stack",
	"commands":     "Commands",
	"architecture": "Architecture",
	"security":     "Security",
	"testing":      "Testing",
}

// Blocks renders the intro plus one block per non-empty section, in
// model.Sections order. rules must already be selected for t.
func Blocks(t Target, rules []*model.Rule, d model.Data) ([]Block, error) {
	bySection := map[string][]string{}
	for _, r := range rules {
		text, err := r.Render(d)
		if err != nil {
			return nil, err
		}
		if text == "" {
			continue
		}
		bySection[r.Section] = append(bySection[r.Section], "- "+text)
	}

	blocks := []Block{{ID: "intro", Body: t.Intro}}
	for _, s := range model.Sections {
		lines := bySection[s]
		if len(lines) == 0 {
			continue
		}
		title, ok := sectionTitles[s]
		if !ok {
			return nil, fmt.Errorf("section %q has no title", s)
		}
		blocks = append(blocks, Block{
			ID:   s,
			Body: "## " + title + "\n\n" + strings.Join(lines, "\n") + "\n",
		})
	}
	return blocks, nil
}
