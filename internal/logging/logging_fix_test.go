//go:build unix

package logging

import (
	"os"
	"path/filepath"
	"testing"
)

func oldLog(t *testing.T, path string, size int64) {
	t.Helper()
	if err := os.WriteFile(path, []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, size); err != nil {
		t.Fatal(err)
	}
}

func TestRotatedLogIsPrivate(t *testing.T) {
	dir := t.TempDir()
	oldLog(t, filepath.Join(dir, "inflate.log"), maxLogBytes+1)
	if _, err := Init(dir); err != nil {
		t.Fatal(err)
	}
	wantMode(t, filepath.Join(dir, "inflate.log.1"), 0o600)
}

func TestEarlierRotatedLogIsTightened(t *testing.T) {
	dir := t.TempDir()
	oldLog(t, filepath.Join(dir, "inflate.log.1"), 4)
	if _, err := Init(dir); err != nil {
		t.Fatal(err)
	}
	wantMode(t, filepath.Join(dir, "inflate.log.1"), 0o600)
}
