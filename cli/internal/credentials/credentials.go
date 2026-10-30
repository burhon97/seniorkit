// Package credentials stores the CLI API key: in the OS keychain when one is
// available, otherwise in a 0600 file under the user config directory. The
// API URL (not a secret) always lives in the config file.
package credentials

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/zalando/go-keyring"

	"github.com/burhon97/senior-kit/cli/internal/fsx"
)

const (
	service = "seniorkit"
	account = "api-key"
)

// EnvKey and EnvURL override stored values (CI).
const (
	EnvKey = "SENIORKIT_API_KEY"
	EnvURL = "SENIORKIT_API_URL"
	// EnvNoKeyring forces the file store (tests, headless Linux).
	EnvNoKeyring = "SENIORKIT_NO_KEYRING"
)

// ErrNotLoggedIn means no API key is stored.
var ErrNotLoggedIn = errors.New("not logged in: run `seniorkit login`")

// Store is where credentials live.
type Store struct {
	dir     string
	keyring bool
}

// Default is the per-user store ($XDG_CONFIG_HOME/seniorkit or the OS equivalent).
func Default() (*Store, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	return &Store{dir: filepath.Join(dir, "seniorkit"), keyring: os.Getenv(EnvNoKeyring) == ""}, nil
}

// At returns a file-only store in dir (tests).
func At(dir string) *Store { return &Store{dir: dir} }

type file struct {
	APIURL string `json:"apiUrl"`
	// APIKey is set only when the keychain is unavailable.
	APIKey string `json:"apiKey,omitempty"`
}

func (s *Store) path() string { return filepath.Join(s.dir, "credentials.json") }

func (s *Store) read() (file, error) {
	var f file
	data, err := os.ReadFile(s.path())
	if errors.Is(err, fs.ErrNotExist) {
		return f, nil
	}
	if err != nil {
		return f, err
	}
	if err := json.Unmarshal(data, &f); err != nil {
		return f, fmt.Errorf("%s: %w", s.path(), err)
	}
	return f, nil
}

func (s *Store) write(f file) error {
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(f, "", "  ") //nolint:gosec // G117: storing the key is this file's job (0600, keychain fallback only)
	if err != nil {
		return err
	}
	if err := fsx.WriteFileAtomic(s.path(), append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Chmod(s.path(), 0o600) // an existing file keeps its mode otherwise
}

// Save stores key and url. It reports where the key went.
func (s *Store) Save(url, key string) (where string, err error) {
	f := file{APIURL: strings.TrimRight(url, "/")}
	where = "the OS keychain"
	if !s.keyring || keyring.Set(service, account, key) != nil {
		f.APIKey, where = key, s.path()+" (mode 0600)"
	}
	return where, s.write(f)
}

// Load returns the API URL and key, honoring the environment overrides.
func (s *Store) Load() (url, key string, err error) {
	f, err := s.read()
	if err != nil {
		return "", "", err
	}
	url, key = f.APIURL, f.APIKey
	if key == "" && s.keyring {
		if k, err := keyring.Get(service, account); err == nil {
			key = k
		}
	}
	if v := os.Getenv(EnvURL); v != "" {
		url = strings.TrimRight(v, "/")
	}
	if v := os.Getenv(EnvKey); v != "" {
		key = v
	}
	if key == "" {
		return url, "", ErrNotLoggedIn
	}
	if url == "" {
		return "", key, errors.New("no API URL: run `seniorkit login --api-url URL` or set " + EnvURL)
	}
	return url, key, nil
}

// Delete removes the stored key from both places.
func (s *Store) Delete() error {
	if s.keyring {
		if err := keyring.Delete(service, account); err != nil && !errors.Is(err, keyring.ErrNotFound) {
			return err
		}
	}
	err := os.Remove(s.path())
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}
