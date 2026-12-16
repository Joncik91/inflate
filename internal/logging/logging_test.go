//go:build unix

package logging

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func wantMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := fi.Mode().Perm(); got != want {
		t.Errorf("%s mode = %o, want %o", filepath.Base(path), got, want)
	}
}

func TestLogFilesArePrivate(t *testing.T) {
	prev := syscall.Umask(0o022)
	t.Cleanup(func() { syscall.Umask(prev) })
	dir := filepath.Join(t.TempDir(), "inflate")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"inflate.log", "crash.log"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("old\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Init(dir); err != nil {
		t.Fatal(err)
	}
	wantMode(t, filepath.Join(dir, "inflate.log"), 0o600)
	wantMode(t, dir, 0o700)
	WriteCrash(dir, "x")
	wantMode(t, filepath.Join(dir, "crash.log"), 0o600)
}
