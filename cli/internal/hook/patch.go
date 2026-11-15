package hook

import "strings"

// patchFile is what one file of a Codex patch adds.
type patchFile struct {
	Path  string
	Added string // the added lines, one per line
	New   bool   // an added file: line numbers in Added are the file's
}

// parsePatch reads Codex's apply_patch format:
//
//	*** Begin Patch
//	*** Add File: path      (every line starts with +)
//	*** Update File: path   (hunks of " ", "-", "+" lines; optional *** Move to: path)
//	*** Delete File: path
//	*** End Patch
func parsePatch(patch string) []patchFile {
	var out []patchFile
	var cur *patchFile
	var b strings.Builder
	flush := func() {
		if cur != nil {
			cur.Added = b.String()
			out = append(out, *cur)
		}
		cur = nil
		b.Reset()
	}
	for line := range strings.SplitSeq(patch, "\n") {
		line = strings.TrimSuffix(line, "\r")
		switch {
		case strings.HasPrefix(line, "*** Add File: "):
			flush()
			cur = &patchFile{Path: strings.TrimSpace(strings.TrimPrefix(line, "*** Add File: ")), New: true}
		case strings.HasPrefix(line, "*** Update File: "):
			flush()
			cur = &patchFile{Path: strings.TrimSpace(strings.TrimPrefix(line, "*** Update File: "))}
		case strings.HasPrefix(line, "*** Move to: "):
			if cur != nil {
				cur.Path = strings.TrimSpace(strings.TrimPrefix(line, "*** Move to: "))
			}
		case strings.HasPrefix(line, "*** "): // Delete File, End Patch, End of File
			if !strings.HasPrefix(line, "*** End of File") {
				flush()
			}
		case cur != nil && strings.HasPrefix(line, "+"):
			b.WriteString(line[1:])
			b.WriteByte('\n')
		}
	}
	flush()
	return out
}
