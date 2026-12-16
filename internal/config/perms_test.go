//go:build unix

package config

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// privateDir points ConfigDir at a temp folder. With old set it pre-creates
// that folder as 0755, the way v0.1.5 left it.
func privateDir(t *testing.T, old bool) string {
	t.Helper()
	prev := syscall.Umask(0o022)
	t.Cleanup(func() { syscall.Umask(prev) })
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir := ConfigDir()
	if old {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func oldFile(t *testing.T, path, body string) os.FileInfo {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return fi
}

func wantMode(t *testing.T, path string, want os.FileMode) os.FileInfo {
	t.Helper()
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := fi.Mode().Perm(); got != want {
		t.Errorf("%s mode = %o, want %o", filepath.Base(path), got, want)
	}
	return fi
}

func TestSaveConfigCreatesPrivateFileAndDir(t *testing.T) {
	dir := privateDir(t, false)
	if err := SaveConfig(Config{}); err != nil {
		t.Fatal(err)
	}
	wantMode(t, filepath.Join(dir, "config.toml"), 0o600)
	wantMode(t, dir, 0o700)
}

func TestSaveProfileCreatesPrivateFile(t *testing.T) {
	dir := privateDir(t, false)
	if err := SaveProfile(Profile{Identity: "x"}); err != nil {
		t.Fatal(err)
	}
	wantMode(t, filepath.Join(dir, "profile.toml"), 0o600)
	wantMode(t, dir, 0o700)
}

func TestSaveConfigReplacesReadableFile(t *testing.T) {
	dir := privateDir(t, true)
	path := filepath.Join(dir, "config.toml")
	before := oldFile(t, path, "auto_paste = false\n")
	var c Config
	c.Provider.APIKey = "FAKE-inline"
	if err := SaveConfig(c); err != nil {
		t.Fatal(err)
	}
	after := wantMode(t, path, 0o600)
	wantMode(t, dir, 0o700)
	if os.SameFile(before, after) {
		t.Error("config.toml was rewritten in place")
	}
	left, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 1 {
		t.Errorf("folder holds %d entries, want only config.toml", len(left))
	}
}

func TestWriteEnvVarReplacesReadableFile(t *testing.T) {
	dir := privateDir(t, true)
	path := filepath.Join(dir, ".env")
	before := oldFile(t, path, "# note\nOTHER=1\n")
	if err := WriteEnvVar("K", "v"); err != nil {
		t.Fatal(err)
	}
	after := wantMode(t, path, 0o600)
	if os.SameFile(before, after) {
		t.Error(".env was rewritten in place")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"# note", "OTHER=1", "K=v"} {
		if !strings.Contains(string(data), line+"\n") {
			t.Errorf("line %q missing", line)
		}
	}
}

func TestSaveConfigKeepsSymlinkedFile(t *testing.T) {
	dir := privateDir(t, true)
	other := t.TempDir()
	if err := os.Chmod(other, 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(other, "dotfiles-config.toml")
	oldFile(t, target, "auto_paste = false\n")
	link := filepath.Join(dir, "config.toml")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if err := SaveConfig(Config{AutoPaste: true}); err != nil {
		t.Fatal(err)
	}
	li, err := os.Lstat(link)
	if err != nil {
		t.Fatal(err)
	}
	if li.Mode()&os.ModeSymlink == 0 {
		t.Error("symlink was replaced by a regular file")
	}
	wantMode(t, target, 0o600)
	wantMode(t, other, 0o755)
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "auto_paste = true") {
		t.Errorf("target not updated: %q", data)
	}
}

func TestLoadTightensOldFiles(t *testing.T) {
	dir := privateDir(t, true)
	env, cfg := filepath.Join(dir, ".env"), filepath.Join(dir, "config.toml")
	oldFile(t, env, "K=v\n")
	oldFile(t, cfg, "auto_paste = true\n")
	if err := LoadDotenv(); err != nil {
		t.Fatal(err)
	}
	wantMode(t, env, 0o600)
	wantMode(t, dir, 0o700)
	if _, err := LoadConfig(); err != nil {
		t.Fatal(err)
	}
	wantMode(t, cfg, 0o600)
	for path, want := range map[string]string{env: "K=v\n", cfg: "auto_paste = true\n"} {
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != want {
			t.Errorf("%s changed: %q", filepath.Base(path), got)
		}
	}
}
