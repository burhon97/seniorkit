// Package codemap is SeniorKit's codebase intelligence layer: it builds a
// map of the code with Graphify (https://github.com/Graphify-Labs/graphify),
// keeps it in step with the commit the agents start from, and turns it into
// a short, task-specific list of the files, symbols, and dependencies an
// agent should read first. It knows nothing about Claude Code or Codex: both
// get the same map and the same context, as text in their prompt and from
// `seniorkit context`.
package codemap

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"strings"
	"unicode"
)

// maxGraphBytes caps the graph file read; Graphify's graphs for large
// monorepos stay well below it.
const maxGraphBytes = 256 << 20

// Node is one symbol or file of the graph, as Graphify writes it.
type Node struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	File     string `json:"source_file"`
	Location string `json:"source_location"`
}

// Edge is one relation between two nodes (imports, calls, contains, ...).
type Edge struct {
	Source   string `json:"source"`
	Target   string `json:"target"`
	Relation string `json:"relation"`
}

// Graph is a validated Graphify graph.json (NetworkX node-link format).
type Graph struct {
	Commit string
	Nodes  []Node
	Edges  []Edge
	byID   map[string]int
}

// Load reads and validates a graph.json. The content comes from the
// repository's code, so it is data: labels are cleaned, paths outside the
// repository are dropped, and anything malformed is an error, never a
// partial map presented as whole.
func Load(file string) (*Graph, error) {
	info, err := os.Stat(file)
	if err != nil {
		return nil, err
	}
	if info.Size() > maxGraphBytes {
		return nil, fmt.Errorf("the code map is too large (%d MB)", info.Size()>>20)
	}
	data, err := os.ReadFile(file) //nolint:gosec // G304: SeniorKit's own cache file
	if err != nil {
		return nil, err
	}
	return Parse(data)
}

// Parse validates graph.json content.
func Parse(data []byte) (*Graph, error) {
	var raw struct {
		Nodes  []json.RawMessage `json:"nodes"`
		Links  []json.RawMessage `json:"links"`
		Edges  []json.RawMessage `json:"edges"`
		Commit string            `json:"built_at_commit"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("the code map is not valid JSON: %w", err)
	}
	if raw.Nodes == nil {
		return nil, errors.New("the code map has no nodes list")
	}
	links := raw.Links
	if links == nil {
		links = raw.Edges
	}
	g := &Graph{Commit: cleanText(raw.Commit, 64), byID: make(map[string]int, len(raw.Nodes))}
	for _, m := range raw.Nodes {
		var n Node
		if json.Unmarshal(m, &n) != nil || n.ID == "" {
			continue // one odd node does not spoil the rest
		}
		if _, dup := g.byID[n.ID]; dup {
			continue
		}
		n.File = cleanPath(n.File)
		n.Label = cleanText(n.Label, 120)
		n.Location = cleanText(n.Location, 24)
		g.byID[n.ID] = len(g.Nodes)
		g.Nodes = append(g.Nodes, n)
	}
	if len(raw.Nodes) > 0 && len(g.Nodes) == 0 {
		return nil, errors.New("the code map has no valid nodes")
	}
	for _, m := range links {
		var e Edge
		if json.Unmarshal(m, &e) != nil {
			continue
		}
		if _, ok := g.byID[e.Source]; !ok {
			continue
		}
		if _, ok := g.byID[e.Target]; !ok {
			continue
		}
		e.Relation = cleanText(e.Relation, 40)
		g.Edges = append(g.Edges, e)
	}
	return g, nil
}

// Node returns the node with id.
func (g *Graph) Node(id string) (Node, bool) {
	i, ok := g.byID[id]
	if !ok {
		return Node{}, false
	}
	return g.Nodes[i], true
}

// cleanPath keeps a repository-relative slash path; anything absolute or
// leaving the repository becomes "", so it is never shown or read.
func cleanPath(p string) string {
	p = strings.ReplaceAll(strings.TrimSpace(p), "\\", "/")
	if p == "" || strings.ContainsAny(p, "\x00\n\r") {
		return ""
	}
	if path.IsAbs(p) || (len(p) > 1 && p[1] == ':') {
		return ""
	}
	p = path.Clean(p)
	if p == "." || p == ".." || strings.HasPrefix(p, "../") {
		return ""
	}
	return p
}

// cleanText drops control characters and backticks (so a label cannot
// break out of the prompt's code formatting) and caps the length.
func cleanText(s string, limit int) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '`' {
			return -1
		}
		return r
	}, s)
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > limit {
		s = string(r[:limit])
	}
	return s
}
