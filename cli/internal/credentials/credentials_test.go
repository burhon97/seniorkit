package credentials

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestFileStore(t *testing.T) {
	t.Setenv(EnvKey, "")
	t.Setenv(EnvURL, "")
	dir := filepath.Join(t.TempDir(), "seniorkit")
	s := At(dir)
	if _, _, err := s.Load(); !errors.Is(err, ErrNotLoggedIn) {
		t.Fatalf("got %v", err)
	}
	where, err := s.Save("https://api.example.test/", "sk_live_abc")
	if err != nil || where == "" {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(dir, "credentials.json"))
	if err != nil || (info.Mode().Perm() != 0o600 && runtime.GOOS != "windows") { // Windows has no Unix modes
		t.Fatalf("mode %v %v", info.Mode(), err)
	}
	url, key, err := s.Load()
	if err != nil || url != "https://api.example.test" || key != "sk_live_abc" {
		t.Fatalf("%q %q %v", url, key, err)
	}

	t.Setenv(EnvKey, "sk_live_env")
	t.Setenv(EnvURL, "https://ci.example.test")
	if url, key, _ := s.Load(); url != "https://ci.example.test" || key != "sk_live_env" {
		t.Fatalf("env override: %q %q", url, key)
	}
	t.Setenv(EnvKey, "")
	t.Setenv(EnvURL, "")
	if err := s.Delete(); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Load(); !errors.Is(err, ErrNotLoggedIn) {
		t.Fatalf("after delete: %v", err)
	}
	if err := s.Delete(); err != nil {
		t.Fatal("second delete failed")
	}
}

func TestURLRequired(t *testing.T) {
	t.Setenv(EnvKey, "sk_live_env")
	t.Setenv(EnvURL, "")
	if _, _, err := At(t.TempDir()).Load(); err == nil {
		t.Fatal("a key without a URL loaded")
	}
}
