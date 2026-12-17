package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A .env that cannot be read at all is not a syntax error.
func TestLoadDotenvReadErrorIsNotCalledSyntax(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	path := filepath.Join(ConfigDir(), ".env")
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}
	err := LoadDotenv()
	if err == nil || !strings.Contains(err.Error(), path) || strings.Contains(err.Error(), "invalid .env syntax") {
		t.Errorf("err = %v", err)
	}
}
