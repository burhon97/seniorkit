// Package merge applies rendered managed blocks to an existing file without
// touching the user's own content. Text outside seniorkit markers is never
// modified; a managed block the user edited by hand is kept and reported as
// a conflict; a managed block the user deleted is not re-created.
package merge

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/burhon97/seniorkit/cli/internal/render"
)

// Action is what happened to one block.
type Action string

// Block actions.
const (
	Create      Action = "create"
	Update      Action = "update"
	Remove      Action = "remove"
	Unchanged   Action = "unchanged"
	Conflict    Action = "conflict"     // edited by hand: kept as is
	KeptDeleted Action = "kept-deleted" // deleted by the user: not re-created
)

// Change records the action taken for one block.
type Change struct {
	ID     string `json:"id"`
	Action Action `json:"action"`
}

// Options tunes a merge.
type Options struct {
	// Written lists the block ids SeniorKit wrote to this file before. A
	// block in Written that is missing from the file was deleted by the user.
	Written []string
	// Reset lists block ids to put back as generated: hand edits are
	// overwritten and a block the user deleted is written again.
	Reset []string
}

// Result is the merged file and what changed.
type Result struct {
	Content []byte
	Changes []Change
}

// Changed reports whether any block will be written differently.
func (r Result) Changed() bool {
	return slices.ContainsFunc(r.Changes, func(c Change) bool {
		return c.Action == Create || c.Action == Update || c.Action == Remove
	})
}

// Conflicts returns the ids of blocks kept because of hand edits.
func (r Result) Conflicts() []string {
	var out []string
	for _, c := range r.Changes {
		if c.Action == Conflict {
			out = append(out, c.ID)
		}
	}
	return out
}

var (
	beginRe  = regexp.MustCompile(`^<!-- seniorkit:begin id=([a-z][a-z0-9-]*) hash=([0-9a-f]{12}) -->$`)
	endRe    = regexp.MustCompile(`^<!-- seniorkit:end id=([a-z][a-z0-9-]*) -->$`)
	markerRe = regexp.MustCompile(`<!--\s*seniorkit:`)
)

// block is a managed block parsed from a file.
type block struct {
	id   string
	hash string // hash recorded in the begin marker
	sep  string // the blank line before the block, owned by the block
	raw  string // marker lines and body exactly as in the file
	body string // body with "\n" line endings
}

func (b *block) edited() bool { return render.Hash(b.body) != b.hash }

// segment is either user text or a managed block.
type segment struct {
	text string
	blk  *block
}

func (s segment) String() string {
	if s.blk != nil {
		return s.blk.sep + s.blk.raw
	}
	return s.text
}

// Merge applies blocks (in canonical order) to existing. Pass nil existing
// for a file that does not exist yet.
func Merge(existing []byte, blocks []render.Block, opts Options) (Result, error) {
	// The parser reads a body's line endings as the file's, so a body
	// carries \n only and Merge writes the file's own line ending; a stray
	// \r (say, from a CRLF file a detail was read from) would otherwise
	// make every later merge see the block as changed.
	blocks = slices.Clone(blocks)
	for i, b := range blocks {
		blocks[i].Body = strings.ReplaceAll(strings.ReplaceAll(b.Body, "\r\n", "\n"), "\r", "\n")
		// Either would write a file that no longer parses.
		if b := blocks[i]; b.Body != "" && !strings.HasSuffix(b.Body, "\n") || markerRe.MatchString(b.Body) {
			return Result{}, fmt.Errorf("block %q: body must end in a newline and contain no seniorkit markers", b.ID)
		}
	}
	if existing == nil {
		return create(blocks), nil
	}
	segs, err := parse(string(existing))
	if err != nil {
		return Result{}, err
	}
	eol := "\n"
	if strings.Contains(string(existing), "\r\n") {
		eol = "\r\n"
	}

	order := make([]string, len(blocks))
	want := make(map[string]render.Block, len(blocks))
	for i, b := range blocks {
		order[i] = b.ID
		want[b.ID] = b
	}

	var changes []Change
	present := map[string]bool{}
	out := segs[:0:0]
	for _, s := range segs {
		if s.blk == nil {
			out = append(out, s)
			continue
		}
		b := s.blk
		present[b.id] = true
		nb, wanted := want[b.id]
		edited := b.edited() && !slices.Contains(opts.Reset, b.id)
		switch {
		case edited:
			changes = append(changes, Change{b.id, Conflict})
			out = append(out, s)
		case !wanted:
			changes = append(changes, Change{b.id, Remove})
		case b.body == nb.Body:
			changes = append(changes, Change{b.id, Unchanged})
			out = append(out, s)
		default:
			changes = append(changes, Change{b.id, Update})
			out = append(out, segment{blk: &block{id: b.id, sep: b.sep, raw: rawBlock(nb, eol)}})
		}
	}

	for i, id := range order {
		if present[id] {
			continue
		}
		if slices.Contains(opts.Written, id) && !slices.Contains(opts.Reset, id) {
			changes = append(changes, Change{id, KeptDeleted})
			continue
		}
		out = insert(out, order[:i], &block{id: id, raw: rawBlock(want[id], eol)}, eol)
		present[id] = true
		changes = append(changes, Change{id, Create})
	}

	// Report in canonical order; blocks no longer generated go last.
	rank := func(id string) int {
		if i := slices.Index(order, id); i >= 0 {
			return i
		}
		return len(order)
	}
	slices.SortStableFunc(changes, func(a, b Change) int { return rank(a.ID) - rank(b.ID) })
	return Result{Content: []byte(join(out)), Changes: changes}, nil
}

func create(blocks []render.Block) Result {
	var b strings.Builder
	changes := make([]Change, 0, len(blocks))
	for i, blk := range blocks {
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString(rawBlock(blk, "\n"))
		changes = append(changes, Change{blk.ID, Create})
	}
	return Result{Content: []byte(b.String()), Changes: changes}
}

// insert places nb after the closest preceding canonical block present in
// segs, or else after all existing content.
func insert(segs []segment, before []string, nb *block, eol string) []segment {
	at := -1
	for i, s := range segs {
		if s.blk != nil && slices.Contains(before, s.blk.id) {
			at = i
		}
	}
	if at >= 0 {
		nb.sep = eol
		return slices.Insert(segs, at+1, segment{blk: nb})
	}
	// Append after everything. The user's last line must end in a newline
	// before a marker can follow it.
	if content := join(segs); content != "" {
		if !strings.HasSuffix(content, "\n") {
			segs = append(segs, segment{text: eol})
		}
		nb.sep = eol
	}
	return append(segs, segment{blk: nb})
}

func rawBlock(b render.Block, eol string) string {
	body := b.Body
	if eol != "\n" {
		body = strings.ReplaceAll(body, "\n", eol)
	}
	return fmt.Sprintf("<!-- seniorkit:begin id=%s hash=%s -->%s%s<!-- seniorkit:end id=%s -->%s",
		b.ID, b.Hash(), eol, body, b.ID, eol)
}

func join(segs []segment) string {
	var b strings.Builder
	for _, s := range segs {
		b.WriteString(s.String())
	}
	return b.String()
}

// parse splits content into user text and managed blocks. Malformed markers
// are errors: guessing could overwrite user content.
func parse(content string) ([]segment, error) {
	var segs []segment
	var text strings.Builder
	var cur *block
	var body, raw strings.Builder
	seen := map[string]bool{}

	flushText := func() {
		if text.Len() > 0 {
			segs = append(segs, segment{text: text.String()})
			text.Reset()
		}
	}

	lines := strings.SplitAfter(content, "\n")
	for n, line := range lines {
		if line == "" {
			continue
		}
		bare := strings.TrimRight(line, "\r\n")
		lineNo := n + 1
		if cur == nil {
			if m := beginRe.FindStringSubmatch(bare); m != nil {
				if seen[m[1]] {
					return nil, fmt.Errorf("line %d: duplicate seniorkit block %q", lineNo, m[1])
				}
				seen[m[1]] = true
				cur = &block{id: m[1], hash: m[2]}
				// A single blank line right before the marker is the block's separator.
				if t := text.String(); strings.HasSuffix(t, "\n\n") || strings.HasSuffix(t, "\n\r\n") || t == "\n" || t == "\r\n" {
					sep := "\n"
					if strings.HasSuffix(t, "\r\n") {
						sep = "\r\n"
					}
					cur.sep = sep
					text.Reset()
					text.WriteString(strings.TrimSuffix(t, sep))
				}
				flushText()
				raw.Reset()
				body.Reset()
				raw.WriteString(line)
				continue
			}
			if markerRe.MatchString(bare) {
				return nil, fmt.Errorf("line %d: malformed or unexpected seniorkit marker %q", lineNo, bare)
			}
			text.WriteString(line)
			continue
		}
		raw.WriteString(line)
		if m := endRe.FindStringSubmatch(bare); m != nil {
			if m[1] != cur.id {
				return nil, fmt.Errorf("line %d: end marker for %q closes block %q", lineNo, m[1], cur.id)
			}
			cur.raw = raw.String()
			cur.body = body.String()
			segs = append(segs, segment{blk: cur})
			cur = nil
			continue
		}
		if markerRe.MatchString(bare) {
			return nil, fmt.Errorf("line %d: seniorkit marker inside block %q", lineNo, cur.id)
		}
		body.WriteString(strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r"))
		if strings.HasSuffix(line, "\n") {
			body.WriteString("\n")
		}
	}
	if cur != nil {
		return nil, fmt.Errorf("seniorkit block %q has no end marker", cur.id)
	}
	flushText()
	return segs, nil
}

// UserText returns the content outside managed blocks (excluding block
// separators). It is exported for tests that assert preservation.
func UserText(content []byte) (string, error) {
	segs, err := parse(string(content))
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, s := range segs {
		if s.blk == nil {
			b.WriteString(s.text)
		}
	}
	return b.String(), nil
}
