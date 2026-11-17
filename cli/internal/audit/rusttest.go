package audit

import (
	"bytes"
	"regexp"
)

// cfgTestRe finds a #[cfg(test)] attribute, which in Rust marks test code
// inside a source file (usually `mod tests { ... }` at the bottom).
var cfgTestRe = regexp.MustCompile(`(?m)^[ \t]*#\[cfg\(test\)\]`)

// RustTestLines returns the 1-based line ranges [start, end] of the items
// marked #[cfg(test)] in Rust source: from the attribute to the brace that
// closes the item it applies to, or to the semicolon of a braceless item.
// Braces inside strings, character literals, and comments are ignored.
func RustTestLines(data []byte) [][2]int {
	var out [][2]int
	for _, loc := range cfgTestRe.FindAllIndex(data, -1) {
		if len(out) > 0 && lineAt(data, loc[0]) <= out[len(out)-1][1] {
			continue // nested inside an earlier test item
		}
		end := itemEnd(data, loc[1])
		out = append(out, [2]int{lineAt(data, loc[0]), lineAt(data, end)})
	}
	return out
}

// InRanges reports whether line falls inside one of the ranges.
func InRanges(ranges [][2]int, line int) bool {
	for _, r := range ranges {
		if line >= r[0] && line <= r[1] {
			return true
		}
	}
	return false
}

func lineAt(data []byte, off int) int { return 1 + bytes.Count(data[:off], []byte("\n")) }

// itemEnd returns the offset of the brace that closes the first item after
// from, or of its semicolon when the item has no body; len(data)-1 when the
// item does not end.
func itemEnd(data []byte, from int) int {
	depth := 0
	for i := from; i < len(data); i++ {
		switch c := data[i]; {
		case c == '/' && i+1 < len(data) && data[i+1] == '/':
			for i < len(data) && data[i] != '\n' {
				i++
			}
		case c == '/' && i+1 < len(data) && data[i+1] == '*':
			if j := bytes.Index(data[i+2:], []byte("*/")); j >= 0 {
				i += j + 3
			} else {
				return len(data) - 1
			}
		case c == '"':
			for i++; i < len(data) && data[i] != '"'; i++ {
				if data[i] == '\\' {
					i++
				}
			}
		case c == '\'' && i+2 < len(data) && (data[i+2] == '\'' || data[i+1] == '\\'):
			// A character literal such as '{' or '\n'; lifetimes ('a) have no closing quote.
			if data[i+1] == '\\' {
				i += 3
			} else {
				i += 2
			}
		case c == '{':
			depth++
		case c == '}':
			depth--
			if depth == 0 {
				return i
			}
		case c == ';' && depth == 0:
			return i
		}
	}
	return len(data) - 1
}
