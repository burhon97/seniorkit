// Package selfupdate replaces the running seniorkit binary with a release
// from GitHub: it finds the release, downloads the archive for this system,
// verifies the keyless Sigstore signature of the release's checksums.txt
// in-process (no cosign needed), checks the archive against it, and swaps
// the binary in place. Nothing is installed without a valid signature from
// the repository's release workflow. It talks to the network only when the
// user runs `seniorkit upgrade`.
package selfupdate

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/sigstore/sigstore-go/pkg/bundle"
	"github.com/sigstore/sigstore-go/pkg/root"
	"github.com/sigstore/sigstore-go/pkg/tuf"
	"github.com/sigstore/sigstore-go/pkg/verify"
	"golang.org/x/mod/semver"
)

// Releases is the repository whose releases seniorkit upgrades from.
const Releases = "https://github.com/burhon97/seniorkit"

const (
	maxArchive   = 200 << 20 // a release archive is ~10 MB
	maxChecksums = 1 << 20
	maxBinary    = 300 << 20
)

// identity is the certificate identity of the release workflow that signs
// checksums.txt (the tag is appended), and issuer the OIDC issuer of
// GitHub Actions.
const (
	identity = `^https://github\.com/burhon97/(seniorkit|senior-kit)/\.github/workflows/release\.yml@refs/tags/`
	issuer   = "https://token.actions.githubusercontent.com"
)

var versionRe = regexp.MustCompile(`^v\d+\.\d+\.\d+([-+][0-9A-Za-z.+-]*)?$`)

// Updater downloads releases. The zero value is not usable: use New.
type Updater struct {
	Base   string // the repository URL, e.g. Releases
	Client *http.Client
	GOOS   string
	GOARCH string
	// Verify checks the Sigstore bundle of checksums.txt for release
	// version; New sets VerifySigstore. It is required: nothing is
	// installed without a verified signature.
	Verify func(ctx context.Context, sums, bundle []byte, version string) error
}

// New returns an Updater for this system and the real releases.
func New() *Updater {
	return &Updater{
		Base:   Releases,
		Client: &http.Client{Timeout: 5 * time.Minute},
		GOOS:   runtime.GOOS,
		GOARCH: runtime.GOARCH,
		Verify: VerifySigstore,
	}
}

// Normalize returns version as a release tag (v0.1.0), or an error when it
// is not one.
func Normalize(version string) (string, error) {
	v := strings.TrimSpace(version)
	if !strings.HasPrefix(v, "v") {
		v = "v" + v
	}
	if !versionRe.MatchString(v) || !semver.IsValid(v) {
		return "", fmt.Errorf("%q is not a release version (for example v0.1.0)", version)
	}
	return v, nil
}

// Newer reports whether release is newer than current. A current version
// that is not a release (a development build) is never up to date.
func Newer(current, release string) bool {
	c, err := Normalize(current)
	if err != nil {
		return true
	}
	return semver.Compare(release, c) > 0
}

// Latest returns the tag of the latest published release, from the
// redirect of <repo>/releases/latest: no API call and no rate limit.
func (u *Updater) Latest(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, u.Base+"/releases/latest", nil)
	if err != nil {
		return "", err
	}
	client := *u.Client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("could not reach GitHub to find the latest release: %w", err)
	}
	_ = resp.Body.Close()
	loc := resp.Header.Get("Location")
	if resp.StatusCode < 300 || resp.StatusCode >= 400 || loc == "" {
		return "", fmt.Errorf("could not find the latest release (HTTP %d)", resp.StatusCode)
	}
	tag := path.Base(strings.TrimRight(loc, "/"))
	v, err := Normalize(tag)
	if err != nil {
		return "", errors.New("no seniorkit release is published yet")
	}
	return v, nil
}

// Archive is the release archive name for this system.
func (u *Updater) Archive(version string) string {
	ext := ".tar.gz"
	if u.GOOS == "windows" {
		ext = ".zip"
	}
	return "seniorkit_" + strings.TrimPrefix(version, "v") + "_" + u.GOOS + "_" + u.GOARCH + ext
}

// Result says what Install installed.
type Result struct {
	Version string
	Archive string
}

// Install downloads release version, verifies it, and replaces the binary
// at exe. Nothing is changed unless every check passes.
func (u *Updater) Install(ctx context.Context, version, exe string) (*Result, error) {
	switch u.GOOS + "/" + u.GOARCH {
	case "darwin/amd64", "darwin/arm64", "linux/amd64", "linux/arm64", "windows/amd64", "windows/arm64":
	default:
		return nil, fmt.Errorf("no seniorkit release for %s/%s: build it with go install github.com/burhon97/seniorkit/cli/cmd/seniorkit@%s", u.GOOS, u.GOARCH, version)
	}
	dl := u.Base + "/releases/download/" + version + "/"
	archive := u.Archive(version)
	sums, err := u.get(ctx, dl+"checksums.txt", maxChecksums)
	if err != nil {
		return nil, err
	}
	if u.Verify == nil {
		return nil, errors.New("no signature verifier: nothing was installed")
	}
	sig, err := u.get(ctx, dl+"checksums.txt.sigstore.json", maxChecksums)
	if err != nil {
		return nil, err
	}
	if err := u.Verify(ctx, sums, sig, version); err != nil {
		return nil, fmt.Errorf("the release signature could not be verified, so nothing was installed: %w", err)
	}
	res := &Result{Version: version, Archive: archive}
	want, err := checksumFor(sums, archive)
	if err != nil {
		return nil, err
	}
	data, err := u.get(ctx, dl+archive, maxArchive)
	if err != nil {
		return nil, err
	}
	got := sha256.Sum256(data)
	if hex.EncodeToString(got[:]) != want {
		return nil, fmt.Errorf("checksum mismatch for %s: the download is corrupt or was changed; nothing was installed", archive)
	}
	bin, err := extract(data, u.GOOS == "windows")
	if err != nil {
		return nil, fmt.Errorf("%s: %w", archive, err)
	}
	if err := replace(exe, bin, u.GOOS == "windows"); err != nil {
		return nil, err
	}
	return res, nil
}

func (u *Updater) get(ctx context.Context, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := u.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download failed: %s: %w", url, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download failed: %s: HTTP %d", url, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, fmt.Errorf("download failed: %s: %w", url, err)
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("download failed: %s is larger than expected", url)
	}
	return data, nil
}

// VerifySigstore checks that bundle is a valid keyless Sigstore signature
// of sums, made by this repository's release workflow for tag version: the
// Fulcio certificate chain, its identity and issuer, the certificate
// transparency proof, and the Rekor transparency log entry. Sigstore's
// trusted keys come from its TUF repository, kept in memory only.
func VerifySigstore(_ context.Context, sums, data []byte, version string) error {
	return verifyBundle(sums, data, identity+regexp.QuoteMeta(version)+"$")
}

// verifyBundle verifies a keyless Sigstore bundle of sums whose
// certificate identity matches sanRegex and whose issuer is GitHub Actions.
func verifyBundle(sums, data []byte, sanRegex string) error {
	var b bundle.Bundle
	if err := b.UnmarshalJSON(data); err != nil {
		return fmt.Errorf("reading the signature bundle: %w", err)
	}
	opts := tuf.DefaultOptions()
	opts.DisableLocalCache = true // nothing written to the user's home folder
	trusted, err := root.FetchTrustedRootWithOptions(opts)
	if err != nil {
		return fmt.Errorf("fetching Sigstore's trusted keys: %w", err)
	}
	v, err := verify.NewVerifier(trusted,
		verify.WithSignedCertificateTimestamps(1),
		verify.WithTransparencyLog(1),
		verify.WithObserverTimestamps(1))
	if err != nil {
		return err
	}
	id, err := verify.NewShortCertificateIdentity(issuer, "", "", sanRegex)
	if err != nil {
		return err
	}
	if _, err := v.Verify(&b, verify.NewPolicy(verify.WithArtifact(bytes.NewReader(sums)), verify.WithCertificateIdentity(id))); err != nil {
		return err
	}
	return nil
}

func checksumFor(sums []byte, archive string) (string, error) {
	sc := bufio.NewScanner(bytes.NewReader(sums))
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) == 2 && fields[1] == archive {
			if len(fields[0]) != sha256.Size*2 {
				break
			}
			return strings.ToLower(fields[0]), nil
		}
	}
	return "", fmt.Errorf("%s is not listed in the release's checksums.txt", archive)
}

// extract returns the seniorkit binary from a release archive.
func extract(data []byte, windows bool) ([]byte, error) {
	if windows {
		zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return nil, err
		}
		for _, f := range zr.File {
			if f.Name == "seniorkit.exe" {
				rc, err := f.Open()
				if err != nil {
					return nil, err
				}
				defer func() { _ = rc.Close() }()
				return readBinary(rc)
			}
		}
		return nil, errors.New("no seniorkit.exe in the archive")
	}
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil, errors.New("no seniorkit binary in the archive")
		}
		if err != nil {
			return nil, err
		}
		if h.Name == "seniorkit" && h.Typeflag == tar.TypeReg {
			return readBinary(tr)
		}
	}
}

func readBinary(r io.Reader) ([]byte, error) {
	bin, err := io.ReadAll(io.LimitReader(r, maxBinary+1))
	if err != nil {
		return nil, err
	}
	if len(bin) > maxBinary {
		return nil, errors.New("the binary is larger than expected")
	}
	return bin, nil
}

// replace writes bin next to exe and renames it over exe, so a failure
// leaves the old binary in place. Windows cannot overwrite a running
// program, so there the old one is first moved aside to <exe>.old.
func replace(exe string, bin []byte, windows bool) error {
	dir := filepath.Dir(exe)
	tmp, err := os.CreateTemp(dir, ".seniorkit-new-*")
	if err != nil {
		return fmt.Errorf("cannot write to %s (reinstall with the install script, or run with permission to write there): %w", dir, err)
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()
	if _, err := tmp.Write(bin); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, 0o755); err != nil { //nolint:gosec // G302: an executable
		return err
	}
	if windows {
		old := exe + ".old"
		_ = os.Remove(old)
		if err := os.Rename(exe, old); err != nil {
			return err
		}
		if err := os.Rename(tmpName, exe); err != nil {
			_ = os.Rename(old, exe)
			return err
		}
		return nil
	}
	return os.Rename(tmpName, exe)
}

// Managed reports, for a binary installed by a package manager, the
// command that upgrades it; empty when seniorkit may replace itself.
func Managed(exe string) string {
	p := filepath.ToSlash(exe)
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		p = filepath.ToSlash(resolved)
	}
	if strings.Contains(p, "/Cellar/") || strings.Contains(p, "/Caskroom/") || strings.Contains(p, "/linuxbrew/") {
		return "brew upgrade seniorkit"
	}
	return ""
}
