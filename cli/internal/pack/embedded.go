// Package pack loads stack packs from the embedded packs filesystem.
package pack

import (
	"fmt"
	"io/fs"
	"path"
	"sort"

	"github.com/burhon97/senior-kit/packs"
)

// manifestName is the file every pack directory must contain.
const manifestName = "pack.yaml"

// IDs returns the sorted ids of every pack in fsys: each top-level directory
// that holds a pack.yaml. Schema validation and parsing land in S1-T2.
func IDs(fsys fs.FS) ([]string, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("read packs root: %w", err)
	}
	var ids []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if _, err := fs.Stat(fsys, path.Join(e.Name(), manifestName)); err != nil {
			continue
		}
		ids = append(ids, e.Name())
	}
	sort.Strings(ids)
	return ids, nil
}

// Embedded returns the packs compiled into the binary.
func Embedded() fs.FS {
	return packs.FS
}
