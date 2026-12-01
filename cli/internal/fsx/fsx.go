// Package fsx holds filesystem helpers with crash-safe semantics.
package fsx

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// WriteFileAtomic writes data to path via a temp file in the same directory
// and a rename, so readers see either the old or the new file, never a
// partial one. An existing file keeps its permissions; new files get perm.
func WriteFileAtomic(path string, data []byte, perm fs.FileMode) (err error) {
	dir := filepath.Dir(path)
	if info, statErr := os.Stat(path); statErr == nil {
		perm = info.Mode().Perm()
	} else if !errors.Is(statErr, fs.ErrNotExist) {
		return statErr
	}

	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".seniorkit-*")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmp.Name())
		}
	}()
	if _, err = tmp.Write(data); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err = tmp.Sync(); err != nil {
		return fmt.Errorf("sync %s: %w", path, err)
	}
	if err = tmp.Chmod(perm); err != nil {
		return fmt.Errorf("chmod %s: %w", path, err)
	}
	if err = tmp.Close(); err != nil {
		return fmt.Errorf("close %s: %w", path, err)
	}
	if err = os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("rename into %s: %w", path, err)
	}
	return nil
}

// IsSymlink reports whether path exists and is a symbolic link.
func IsSymlink(path string) (bool, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return info.Mode()&fs.ModeSymlink != 0, nil
}

// The *In functions work on a slash-separated path relative to root and
// refuse to leave it: a ".." element, an absolute path, or a symlink that
// points outside root is an error (see os.Root). A project's own files, such
// as a committed symlink or its state file, cannot redirect them elsewhere.

// ReadFileIn reads root/rel.
func ReadFileIn(root, rel string) ([]byte, error) {
	r, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	return r.ReadFile(filepath.FromSlash(rel))
}

// IsSymlinkIn reports whether root/rel exists and is a symbolic link.
func IsSymlinkIn(root, rel string) (bool, error) {
	r, err := os.OpenRoot(root)
	if err != nil {
		return false, err
	}
	defer func() { _ = r.Close() }()
	info, err := r.Lstat(filepath.FromSlash(rel))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return info.Mode()&fs.ModeSymlink != 0, nil
}

// RemoveIn deletes root/rel. A missing file is not an error.
func RemoveIn(root, rel string) error {
	r, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }()
	if err := r.Remove(filepath.FromSlash(rel)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// WriteFileAtomicIn is WriteFileAtomic for root/rel. It creates missing
// parent directories.
func WriteFileAtomicIn(root, rel string, data []byte, perm fs.FileMode) (err error) {
	r, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }()
	name := filepath.FromSlash(rel)
	if dir := filepath.Dir(name); dir != "." {
		if err := r.MkdirAll(dir, 0o750); err != nil {
			return err
		}
	}
	if info, statErr := r.Stat(name); statErr == nil {
		perm = info.Mode().Perm()
	} else if !errors.Is(statErr, fs.ErrNotExist) {
		return statErr
	}
	tmpName := filepath.Join(filepath.Dir(name), "."+filepath.Base(name)+".seniorkit-"+rand.Text())
	tmp, err := r.OpenFile(tmpName, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrPermission) {
		return fmt.Errorf("cannot write %s: no permission to write in its folder: %w", rel, fs.ErrPermission)
	}
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tmp.Close()
			_ = r.Remove(tmpName)
		}
	}()
	if _, err = tmp.Write(data); err != nil {
		return fmt.Errorf("write %s: %w", rel, err)
	}
	if err = tmp.Sync(); err != nil {
		return fmt.Errorf("sync %s: %w", rel, err)
	}
	if err = tmp.Chmod(perm); err != nil {
		return fmt.Errorf("chmod %s: %w", rel, err)
	}
	if err = tmp.Close(); err != nil {
		return fmt.Errorf("close %s: %w", rel, err)
	}
	if err = r.Rename(tmpName, name); err != nil {
		return fmt.Errorf("rename into %s: %w", rel, err)
	}
	return nil
}

// CanWriteIn reports whether root/rel can be written: it creates the folders
// rel needs and a probe file in its folder, then removes both, so nothing is
// left behind. It catches a folder a sandbox keeps read-only (Codex keeps
// .codex/, .agents/, and .git/ read-only) before any file is written.
func CanWriteIn(root, rel string) (err error) {
	r, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }()
	dir := filepath.Dir(filepath.FromSlash(rel))
	created := "" // the topmost folder this probe creates
	for d := dir; d != "." && d != string(filepath.Separator); d = filepath.Dir(d) {
		if _, statErr := r.Stat(d); !errors.Is(statErr, fs.ErrNotExist) {
			break
		}
		created = d
	}
	if created != "" {
		defer func() {
			for d := dir; ; d = filepath.Dir(d) {
				_ = r.Remove(d)
				if d == created {
					return
				}
			}
		}()
		if err := r.MkdirAll(dir, 0o750); err != nil {
			return fmt.Errorf("cannot write %s: cannot create its folder: %w", rel, err)
		}
	}
	probe := filepath.Join(dir, ".seniorkit-probe-"+rand.Text())
	f, err := r.OpenFile(probe, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("cannot write %s: %w", rel, err)
	}
	_ = f.Close()
	return r.Remove(probe)
}

// RemoveEmptyParentsIn removes the folders above root/rel that are now
// empty, up to but not including root. A folder with anything in it stays.
func RemoveEmptyParentsIn(root, rel string) {
	r, err := os.OpenRoot(root)
	if err != nil {
		return
	}
	defer func() { _ = r.Close() }()
	for dir := filepath.Dir(filepath.FromSlash(rel)); dir != "." && dir != string(filepath.Separator); dir = filepath.Dir(dir) {
		if r.Remove(dir) != nil { // not empty, or not ours to remove
			return
		}
	}
}

// SymlinkedParent returns the first directory on the way to root/rel that
// is a symbolic link, as a slash path relative to root, or "" if none is.
func SymlinkedParent(root, rel string) string {
	dir := filepath.Dir(filepath.FromSlash(rel))
	if dir == "." {
		return ""
	}
	cur := ""
	for _, part := range strings.Split(dir, string(filepath.Separator)) {
		cur = filepath.Join(cur, part)
		if link, err := IsSymlink(filepath.Join(root, cur)); err == nil && link {
			return filepath.ToSlash(cur)
		}
	}
	return ""
}
