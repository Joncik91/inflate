//go:build unix

package config

import (
	"os"
	"path/filepath"
	"testing"
)

// openDirWith writes a file at mode into a 0755 config folder.
func openDirWith(t *testing.T, name, body string, mode os.FileMode) (dir string) {
	t.Helper()
	dir = privateDir(t, true)
	path := filepath.Join(dir, name)
	oldFile(t, path, body)
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestLoadDotenvTightensFolderOfPrivateFile(t *testing.T) {
	dir := openDirWith(t, ".env", "K=v\n", 0o600)
	if err := LoadDotenv(); err != nil {
		t.Fatal(err)
	}
	wantMode(t, dir, 0o700)
}

func TestLoadConfigTightensFolderOfPrivateFile(t *testing.T) {
	dir := openDirWith(t, "config.toml", "auto_paste = true\n", 0o600)
	if _, err := LoadConfig(); err != nil {
		t.Fatal(err)
	}
	wantMode(t, dir, 0o700)
}

func TestLoadProfileTightensOldFile(t *testing.T) {
	dir := openDirWith(t, "profile.toml", "identity = \"x\"\n", 0o644)
	if _, err := LoadProfile(); err != nil {
		t.Fatal(err)
	}
	wantMode(t, filepath.Join(dir, "profile.toml"), 0o600)
	wantMode(t, dir, 0o700)
}

func TestLoadConfigTightensUnparsableFile(t *testing.T) {
	dir := openDirWith(t, "config.toml", "not = [toml\n", 0o644)
	if _, err := LoadConfig(); err == nil {
		t.Fatal("expected a parse error")
	}
	wantMode(t, filepath.Join(dir, "config.toml"), 0o600)
	wantMode(t, dir, 0o700)
}

// linkConfig makes config.toml a symlink to dest inside a 0755 config folder.
func linkConfig(t *testing.T, dest string) (dir, link string) {
	t.Helper()
	dir = privateDir(t, true)
	link = filepath.Join(dir, "config.toml")
	if err := os.Symlink(dest, link); err != nil {
		t.Fatal(err)
	}
	return dir, link
}

func wantLink(t *testing.T, path string) {
	t.Helper()
	fi, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("%s is no longer a symlink", filepath.Base(path))
	}
}

func TestSaveConfigThroughLinkTightensConfigFolder(t *testing.T) {
	other := t.TempDir()
	target := filepath.Join(other, "c.toml")
	oldFile(t, target, "auto_paste = false\n")
	dir, _ := linkConfig(t, target)
	if err := SaveConfig(Config{}); err != nil {
		t.Fatal(err)
	}
	wantMode(t, dir, 0o700)
}

func TestSaveConfigCreatesMissingLinkTarget(t *testing.T) {
	other := t.TempDir()
	target := filepath.Join(other, "not-yet.toml")
	_, link := linkConfig(t, target)
	if err := SaveConfig(Config{}); err != nil {
		t.Fatal(err)
	}
	wantLink(t, link)
	wantMode(t, target, 0o600)
}

func TestSaveConfigFollowsRelativeLinkChain(t *testing.T) {
	_, link := linkConfig(t, "second.toml")
	second := filepath.Join(filepath.Dir(link), "second.toml")
	if err := os.Symlink("third.toml", second); err != nil {
		t.Fatal(err)
	}
	if err := SaveConfig(Config{}); err != nil {
		t.Fatal(err)
	}
	wantLink(t, link)
	wantLink(t, second)
	wantMode(t, filepath.Join(filepath.Dir(link), "third.toml"), 0o600)
}

func TestSaveConfigKeepsLinkWhenTargetFolderMissing(t *testing.T) {
	_, link := linkConfig(t, filepath.Join(t.TempDir(), "gone", "c.toml"))
	if err := SaveConfig(Config{}); err == nil {
		t.Error("expected an error for a link into a missing folder")
	}
	wantLink(t, link)
}
