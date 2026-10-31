package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"

	"github.com/burhon97/senior-kit/cli/internal/scan"
)

// Fingerprint sets each finding's fingerprint: a hash of the check id, the
// file, the flagged line's text with whitespace collapsed, and how many
// earlier findings share those three. It ignores the line number, so a
// finding keeps its identity when lines are inserted above it, and changes
// when the flagged line itself is edited. Only the hash leaves this
// function, never the line. fs must be sorted (SortFindings).
func Fingerprint(fs []Finding, idx *scan.FileIndex) {
	lines := map[string][]string{}
	seen := map[string]int{}
	for i := range fs {
		f := &fs[i]
		key := f.CheckID + "\x00" + f.File + "\x00" + lineText(f, idx, lines)
		n := seen[key]
		seen[key] = n + 1
		sum := sha256.Sum256([]byte(key + "\x00" + strconv.Itoa(n)))
		f.Fingerprint = hex.EncodeToString(sum[:16])
	}
}

// lineText returns the flagged line with whitespace collapsed, or "" when
// the finding has no line or the file cannot be read.
func lineText(f *Finding, idx *scan.FileIndex, cache map[string][]string) string {
	if f.Line < 1 || f.File == "" || idx == nil {
		return ""
	}
	ls, ok := cache[f.File]
	if !ok {
		if data, err := idx.Read(f.File, 0); err == nil {
			ls = strings.Split(string(data), "\n")
		}
		cache[f.File] = ls
	}
	if f.Line > len(ls) {
		return ""
	}
	return strings.Join(strings.Fields(ls[f.Line-1]), " ")
}
