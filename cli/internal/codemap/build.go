package codemap

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/burhon97/senior-kit/cli/internal/fsx"
	"github.com/burhon97/senior-kit/cli/internal/secrets"
)

// Map is a code map ready to query, and where it came from.
type Map struct {
	Graph   *Graph `json:"-"`
	Path    string `json:"graph"`   // graph.json, for `seniorkit context` in the agents' sessions
	Commit  string `json:"commit"`  // the commit it maps
	Version string `json:"version"` // Graphify's version
	Reused  bool   `json:"reused"`  // true when the cached map was still current
	Files   int    `json:"files"`   // code files in the map
	Tokens  int64  `json:"tokens"`  // about how many tokens those files hold
}

// Builder builds maps with the graphify CLI, one cache per repository.
type Builder struct {
	Bin      string        // default "graphify"
	CacheDir string        // SeniorKit's cache dir; maps live in <CacheDir>/maps
	Timeout  time.Duration // default 5 minutes
}

// ErrNotInstalled means the graphify CLI is not on PATH.
var ErrNotInstalled = errors.New("graphify is not installed (pip install graphifyy)")

var buildMu sync.Mutex

// state is what a cached map was built from: when all of it matches, the
// map is current and reused.
type state struct {
	Commit  string    `json:"commit"`
	Version string    `json:"version"`
	Built   time.Time `json:"built"`
	Files   int       `json:"files"`
	Tokens  int64     `json:"tokens"`
}

// Dir is where the map of the repository whose git folder is gitDir lives.
// Worktrees share their repository's git folder, so they share its cache;
// each map records its commit, so a map is never used for another one.
func (b Builder) Dir(gitDir string) string {
	if abs, err := filepath.Abs(gitDir); err == nil {
		gitDir = abs
	}
	if real, err := filepath.EvalSymlinks(gitDir); err == nil {
		gitDir = real // /var and /private/var are one folder on macOS
	}
	sum := sha256.Sum256([]byte(gitDir))
	return filepath.Join(b.CacheDir, "maps", hex.EncodeToString(sum[:8]))
}

// Build returns the map of commit in the repository at root, reusing the
// cached one when it maps that commit with this Graphify version.
//
// Graphify reads a snapshot of the commit's tracked files (`git archive`)
// kept in the cache, never the checkout: the user's uncommitted changes,
// ignored files, and env files are never indexed, and nothing is written to
// the project. Only changed files are rewritten in the snapshot, so
// Graphify's own incremental scan re-reads just those. It runs with
// --code-only: local parsing, no AI calls, and no API keys in its
// environment.
func (b Builder) Build(ctx context.Context, root, gitDir, commit string) (*Map, error) {
	bin := b.Bin
	if bin == "" {
		bin = "graphify"
	}
	bin, err := exec.LookPath(bin)
	if err != nil {
		return nil, ErrNotInstalled
	}
	timeout := b.Timeout
	if timeout == 0 {
		timeout = 5 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	version, err := graphifyVersion(ctx, bin)
	if err != nil {
		return nil, err
	}
	dir := b.Dir(gitDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	buildMu.Lock()
	defer buildMu.Unlock()
	unlock, err := lockDir(ctx, dir)
	if err != nil {
		return nil, err
	}
	defer unlock()

	graphPath := filepath.Join(dir, "graphify-out", "graph.json")
	var st state
	if data, err := os.ReadFile(filepath.Join(dir, "state.json")); err == nil { //nolint:gosec // G304: SeniorKit's own cache file
		_ = json.Unmarshal(data, &st)
	}
	if st.Commit == commit && st.Version == version {
		if g, err := Load(graphPath); err == nil {
			return &Map{Graph: g, Path: graphPath, Commit: commit, Version: version, Reused: true, Files: st.Files, Tokens: st.Tokens}, nil
		}
	}
	src := filepath.Join(dir, "src")
	files, tokens, err := snapshot(ctx, root, commit, src)
	if err != nil {
		return nil, fmt.Errorf("copying commit %s for the code map: %w", short(commit), err)
	}
	cmd := exec.CommandContext(ctx, bin, "extract", src, "--code-only", "--no-cluster", "--out", dir) //nolint:gosec // G204: the user's graphify, fixed arguments
	cmd.Dir = dir
	cmd.Env = graphifyEnv()
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("graphify took longer than %s", timeout)
		}
		return nil, fmt.Errorf("graphify extract failed: %s", lastLine(out.String()))
	}
	g, err := Load(graphPath)
	if err != nil {
		return nil, fmt.Errorf("graphify wrote no usable map: %w", err)
	}
	g.Commit = commit // the snapshot has no git folder, so Graphify cannot know it
	st = state{Commit: commit, Version: version, Built: time.Now().UTC(), Files: files, Tokens: tokens}
	data, _ := json.MarshalIndent(st, "", "  ")
	if err := fsx.WriteFileAtomic(filepath.Join(dir, "state.json"), append(data, '\n'), 0o600); err != nil {
		return nil, err
	}
	return &Map{Graph: g, Path: graphPath, Commit: commit, Version: version, Files: files, Tokens: tokens}, nil
}

// Open reads a map built before, for `seniorkit context` in an agent's
// session: it never builds, so it works in Codex's sandbox. The commit is
// the one the map was really built from, which is newer than the session's
// when a task merged meanwhile.
func Open(graphPath string) (*Map, error) {
	g, err := Load(graphPath)
	if err != nil {
		return nil, err
	}
	var st state
	if data, err := os.ReadFile(filepath.Join(filepath.Dir(filepath.Dir(graphPath)), "state.json")); err == nil { //nolint:gosec // G304: SeniorKit's own cache file
		_ = json.Unmarshal(data, &st)
	}
	if st.Commit != "" {
		g.Commit = st.Commit
	}
	return &Map{Graph: g, Path: graphPath, Commit: g.Commit, Version: st.Version, Reused: true, Files: st.Files, Tokens: st.Tokens}, nil
}

var versionRe = regexp.MustCompile(`\d+\.\d+[\w.+-]*`)

func graphifyVersion(ctx context.Context, bin string) (string, error) {
	out, err := exec.CommandContext(ctx, bin, "--version").CombinedOutput() //nolint:gosec // G204: the user's graphify
	if err != nil {
		return "", fmt.Errorf("graphify --version failed: %s", lastLine(string(out)))
	}
	v := versionRe.FindString(string(out))
	if v == "" {
		return "", fmt.Errorf("graphify --version printed no version: %s", lastLine(string(out)))
	}
	return v, nil
}

// graphifyEnv is the environment without the AI providers' keys, so the
// --code-only build cannot send code anywhere even if a flag changed.
func graphifyEnv() []string {
	var env []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		u := strings.ToUpper(name)
		if strings.HasSuffix(u, "_API_KEY") || strings.HasSuffix(u, "_BASE_URL") || strings.HasPrefix(u, "ANTHROPIC_") ||
			strings.HasPrefix(u, "OPENAI_") || u == "GRAPHIFY_FORCE" {
			continue
		}
		env = append(env, kv)
	}
	return env
}

// snapshot makes dst hold exactly the code files of commit: unchanged files
// keep their timestamps, so Graphify re-reads only what changed. It skips
// env files, keys, symlinks, and big files, and returns the file count and
// about how many tokens the code holds.
func snapshot(ctx context.Context, root, commit, dst string) (int, int64, error) {
	cmd := exec.CommandContext(ctx, "git", "archive", "--format=tar", commit) //nolint:gosec // G204: fixed git command
	cmd.Dir = root
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return 0, 0, err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return 0, 0, err
	}
	// Every file operation stays inside the snapshot, even through a link.
	if err := os.MkdirAll(dst, 0o700); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return 0, 0, err
	}
	snap, err := os.OpenRoot(dst)
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return 0, 0, err
	}
	defer func() { _ = snap.Close() }()
	keep := map[string]bool{}
	var files int
	var tokens int64
	tr := tar.NewReader(stdout)
	var readErr error
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			readErr = err
			break
		}
		name := cleanPath(h.Name)
		if h.Typeflag != tar.TypeReg || name == "" || h.Size > maxFileBytes || sensitive(name) {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(tr, maxFileBytes))
		if err != nil {
			readErr = err
			break
		}
		keep[name] = true
		if isCode(name) {
			files++
			tokens += int64(len(data)) / 4
		}
		target := filepath.FromSlash(name)
		if old, err := snap.ReadFile(target); err == nil && bytes.Equal(old, data) {
			continue
		}
		if err := snap.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			readErr = err
			break
		}
		if err := snap.WriteFile(target, data, 0o600); err != nil {
			readErr = err
			break
		}
	}
	if readErr != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return 0, 0, readErr
	}
	if err := cmd.Wait(); err != nil {
		return 0, 0, fmt.Errorf("git archive: %s", lastLine(stderr.String()))
	}
	// Files deleted in this commit leave the snapshot too.
	err = fs.WalkDir(snap.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if !keep[p] {
			return snap.Remove(filepath.FromSlash(p))
		}
		return nil
	})
	return files, tokens, err
}

const maxFileBytes = 2 << 20

var keyRe = regexp.MustCompile(`(?i)(\.(pem|key|p12|pfx|jks|keystore|crt)|^id_(rsa|dsa|ecdsa|ed25519)(\.pub)?|credentials(\.json)?|\.npmrc|\.netrc|\.pypirc)$`)

// sensitive reports files kept out of the map: local env files and keys.
func sensitive(name string) bool {
	return secrets.IsEnvFile(name) || keyRe.MatchString(path.Base(name))
}

var codeExt = map[string]bool{
	".go": true, ".ts": true, ".tsx": true, ".js": true, ".jsx": true, ".mjs": true, ".cjs": true, ".py": true,
	".rs": true, ".java": true, ".kt": true, ".kts": true, ".swift": true, ".rb": true, ".php": true, ".cs": true,
	".c": true, ".h": true, ".cc": true, ".cpp": true, ".hpp": true, ".scala": true, ".lua": true, ".vue": true, ".svelte": true,
}

func isCode(name string) bool { return codeExt[strings.ToLower(path.Ext(name))] }

// lockDir keeps two SeniorKit processes from building the same map at
// once; a lock older than ten minutes is from a process that died.
func lockDir(ctx context.Context, dir string) (func(), error) {
	file := filepath.Join(dir, "build.lock")
	for {
		f, err := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) //nolint:gosec // G304: SeniorKit's own lock
		if err == nil {
			_ = f.Close()
			return func() { _ = os.Remove(file) }, nil
		}
		if info, serr := os.Stat(file); serr == nil && time.Since(info.ModTime()) > 10*time.Minute {
			_ = os.Remove(file)
			continue
		}
		select {
		case <-ctx.Done():
			return nil, errors.New("another SeniorKit process is building the code map")
		case <-time.After(200 * time.Millisecond):
		}
	}
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	l := cleanText(lines[len(lines)-1], 200)
	if l == "" {
		return "no output"
	}
	return l
}

func short(commit string) string {
	if len(commit) > 7 {
		return commit[:7]
	}
	return commit
}
