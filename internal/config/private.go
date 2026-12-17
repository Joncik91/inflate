package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// supportsChmod reports whether per-file permission bits exist. Windows
// has no unix-style mode bits, so TightenPrivate is a no-op there.
var supportsChmod = runtime.GOOS != "windows"

// maxSymlinkDepth bounds symlink chain resolution in WritePrivate.
const maxSymlinkDepth = 40

// WritePrivate atomically writes data to path with private permissions:
// the file itself is 0600 and inflate's config folder is 0700. The write
// goes through a temp file in the target's directory that is renamed over
// path, so secret bytes never land in a world-readable inode — an existing
// readable file is replaced, not rewritten in place. When path is a
// symlink (including dangling, relative, or chained links) the final
// target is written — via a temp file in the target's directory — and
// every link is left in place; the target's own folder is never chmodded.
// A plain missing file still gets its folder created. Any temp file is
// removed if a step fails.
func WritePrivate(path string, data []byte) error {
	linkDir := filepath.Dir(path)
	final, err := resolveSymlinks(path)
	if err != nil {
		return err
	}
	dir := filepath.Dir(final)
	// A plain missing file gets its folder created. For a symlink whose
	// target's folder is missing we only auto-create inflate's own config
	// folder; anything else is an error and the link stays untouched.
	if _, err := os.Stat(dir); err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if !sameDir(dir, ConfigDir()) {
			return fmt.Errorf("target folder %s does not exist", dir)
		}
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	// Tighten only inflate's own config folder — the folder holding the
	// given path, which for a symlink is the link's folder, never the
	// target's folder (a dotfiles folder the user manages).
	if sameDir(linkDir, ConfigDir()) {
		if err := os.Chmod(linkDir, 0o700); err != nil {
			return err
		}
	}
	f, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	cleanup := func() {
		f.Close()
		os.Remove(tmp)
	}
	if _, err := f.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := f.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, final); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// resolveSymlinks follows a chain of symlinks (dangling, relative, or
// nested) to the final path, which may itself not exist yet.
func resolveSymlinks(path string) (string, error) {
	for i := 0; i < maxSymlinkDepth; i++ {
		fi, err := os.Lstat(path)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return path, nil
			}
			return "", err
		}
		if fi.Mode()&os.ModeSymlink == 0 {
			return path, nil
		}
		dest, err := os.Readlink(path)
		if err != nil {
			return "", err
		}
		if !filepath.IsAbs(dest) {
			dest = filepath.Join(filepath.Dir(path), dest)
		}
		path = dest
	}
	return "", errors.New("too many levels of symlinks")
}

// TightenPrivate tightens an existing file to 0600 — following a symlink
// to its target, which is left in place — and its folder to 0700. For a
// symlink, the tightened folder is the link's folder, never the target's.
// The folder is tightened even when the file is already 0600, since group
// or other bits on the folder still expose the file's presence. It is a
// no-op on platforms without chmod.
func TightenPrivate(path string) error {
	if !supportsChmod {
		return nil
	}
	fi, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if fi.Mode().Perm()&0o077 != 0 {
		if err := os.Chmod(path, 0o600); err != nil {
			return err
		}
	}
	return os.Chmod(filepath.Dir(path), 0o700)
}

// sameDir reports whether two paths name the same directory.
func sameDir(a, b string) bool {
	ra, err := filepath.Abs(a)
	if err != nil {
		return false
	}
	rb, err := filepath.Abs(b)
	if err != nil {
		return false
	}
	return filepath.Clean(ra) == filepath.Clean(rb)
}
