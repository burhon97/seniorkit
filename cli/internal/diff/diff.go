// Package diff renders unified diffs for review before anything is written.
package diff

import (
	"strings"

	udiff "github.com/aymanbagabas/go-udiff"
)

const (
	red   = "\x1b[31m"
	green = "\x1b[32m"
	cyan  = "\x1b[36m"
	bold  = "\x1b[1m"
	reset = "\x1b[0m"
)

// Unified returns a unified diff of before → after for path, with ANSI
// colors when color is true. It returns "" when the contents are equal.
func Unified(path string, before, after []byte, color bool) string {
	if string(before) == string(after) {
		return ""
	}
	from := "a/" + path
	if before == nil {
		from = "/dev/null"
	}
	d := udiff.Unified(from, "b/"+path, string(before), string(after))
	if !color {
		return d
	}
	var b strings.Builder
	for _, line := range strings.SplitAfter(d, "\n") {
		switch {
		case strings.HasPrefix(line, "+++"), strings.HasPrefix(line, "---"):
			b.WriteString(bold + strings.TrimSuffix(line, "\n") + reset + "\n")
		case strings.HasPrefix(line, "@@"):
			b.WriteString(cyan + strings.TrimSuffix(line, "\n") + reset + "\n")
		case strings.HasPrefix(line, "+"):
			b.WriteString(green + strings.TrimSuffix(line, "\n") + reset + "\n")
		case strings.HasPrefix(line, "-"):
			b.WriteString(red + strings.TrimSuffix(line, "\n") + reset + "\n")
		default:
			b.WriteString(line)
		}
	}
	return b.String()
}
