package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Real path: the built binary's doctor command with its ping, through a proxy
// that refuses the connection.
func TestDoctorPingErrorHidesKey(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "inflate.exe")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v: %s", err, out)
	}
	cfg := filepath.Join(root, "cfg", "inflate")
	if err := os.MkdirAll(cfg, 0o700); err != nil {
		t.Fatal(err)
	}
	const secret = "FAKEKEYVALUE12345"
	body := "[provider]\nkind = \"google\"\nmodel = \"m\"\napi_key = \"" + secret + "\"\n"
	if err := os.WriteFile(filepath.Join(cfg, "config.toml"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "doctor")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "HOME="+filepath.Join(root, "home"), "XDG_CONFIG_HOME="+filepath.Join(root, "cfg"),
		"HTTPS_PROXY=http://127.0.0.1:1", "NO_PROXY=")
	out, _ := cmd.CombinedOutput()
	if !strings.Contains(string(out), "provider ping") {
		t.Fatalf("doctor did not ping:\n%s", out)
	}
	if strings.Contains(string(out), secret) {
		t.Errorf("doctor printed the key:\n%s", out)
	}
}
