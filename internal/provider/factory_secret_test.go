package provider

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Joncik91/inflate/internal/config"
)

func TestFactoryReadsKeyHeldOnlyInDotenv(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	if err := os.MkdirAll(filepath.Join(dir, "inflate"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "inflate", ".env"), []byte("INFLATE_T_FACTORY=fake-value\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := config.LoadDotenv(); err != nil {
		t.Fatal(err)
	}
	var c config.Config
	c.Provider.Kind, c.Provider.Model, c.Provider.APIKeyEnv = "anthropic", "m", "INFLATE_T_FACTORY"
	if p, err := NewFromConfig(c); err != nil || p == nil {
		t.Fatalf("NewFromConfig: %v", err)
	}
}
