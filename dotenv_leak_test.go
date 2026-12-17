//go:build unix

package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestStartupDoesNotEchoEnvFile runs the built binary with a broken .env and
// reads what it printed and logged.
func TestStartupDoesNotEchoEnvFile(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "inflate")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v: %s", err, out)
	}
	home, cfg := filepath.Join(root, "home"), filepath.Join(root, "cfg")
	if err := os.MkdirAll(filepath.Join(cfg, "inflate"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg, "inflate", ".env"), []byte("K=\"FAKEKEYVALUE123\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin)
	cmd.Dir = root
	cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + home, "XDG_CONFIG_HOME=" + cfg}
	out, _ := cmd.CombinedOutput()
	log, err := os.ReadFile(filepath.Join(home, ".cache", "inflate", "inflate.log"))
	if err != nil {
		t.Fatalf("no log: %v: %s", err, out)
	}
	if !strings.Contains(string(log), "load .env") {
		t.Fatalf("the .env error was not logged: %s", log)
	}
	if strings.Contains(string(log)+string(out), "FAKEKEYVALUE123") {
		t.Error("the .env value reached the log or the screen")
	}
}
