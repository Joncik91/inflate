package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDotenvErrorKeepsValueOut(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir := ConfigDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, ".env")
	if err := os.WriteFile(path, []byte("K=\"FAKEKEYVALUE123\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := LoadDotenv()
	if err == nil {
		t.Fatal("expected an error")
	}
	if want := "read " + path + ": invalid .env syntax"; err.Error() != want {
		t.Errorf("err = %q, want %q", err, want)
	}
}
