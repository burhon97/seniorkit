package pack

import (
	"io/fs"
	"testing"
)

// FuzzLoad feeds arbitrary pack.yaml content to the loader: it validates or
// returns an error that names the file, and never panics.
func FuzzLoad(f *testing.F) {
	f.Add(validPack)
	for _, id := range []string{"typescript", "go"} {
		if data, err := fs.ReadFile(Embedded(), id+"/pack.yaml"); err == nil {
			f.Add(string(data))
		}
	}
	f.Add("schema: 1\nid: demo\n")
	f.Add("&a [*a, *a]\n")
	f.Add("{")
	f.Fuzz(func(t *testing.T, body string) {
		packs, err := LoadAll(fsWith(t, map[string]string{"demo": body}))
		if err == nil && len(packs) != 1 {
			t.Fatalf("loaded %d packs", len(packs))
		}
	})
}
