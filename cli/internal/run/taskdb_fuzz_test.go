package run

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// FuzzFindDatabase reads arbitrary env files: it never panics, and whatever
// it finds gives a task database name that is safe to create and drop.
func FuzzFindDatabase(f *testing.F) {
	for _, s := range []string{
		"DATABASE_URL=postgres://app:pw@localhost:5432/myapp?sslmode=disable\n",
		"DATABASE_URL=\"file:./dev.db\"\nDIRECT_URL='postgres://a@127.0.0.1/x'\n",
		"DB_CONNECTION=mysql\nDB_DATABASE=crm # comment\nDB_USERNAME=root\n",
		"export DB_URL=mysql+pymysql://u:p@[::1]:3306/a%2Fb\n",
		"DATABASE_URL=postgres://@/\n",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, env string) {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, ".env"), []byte(env), 0o600); err != nil {
			t.Fatal(err)
		}
		src, found := findDatabase(root, []string{"."}, []string{dbPostgres})
		if !found {
			return
		}
		if src.Engine == "" || src.Name == "" {
			t.Fatalf("found without an engine or name: %+v", src)
		}
		name := taskDBName(src.Name, "T-1")
		if !isTaskDBName(name) || len(name) > 63 || name == src.Name {
			t.Fatalf("unsafe task database name %q for %q", name, src.Name)
		}
		if src.Engine != dbSQLite && src.nameKey == "" {
			for _, v := range src.urlKeys {
				u, err := renameInURL(v, name)
				if err != nil {
					continue
				}
				if s, ok := parseDBURL(u); ok && s.Name != name && !strings.Contains(s.Name, "%") {
					t.Fatalf("renamed %q to %q, which names %q", v, u, s.Name)
				}
			}
		}
	})
}
