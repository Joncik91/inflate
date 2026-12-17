//go:build unix

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Real path: the built binary's doctor command with a key only in .env and a
// git that records the environment it was given.
func TestDoctorChildProcessesDoNotGetDotenvKey(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "inflate")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v: %s", err, out)
	}
	work := filepath.Join(root, "work")
	cfg := filepath.Join(root, "cfg", "inflate")
	shim := filepath.Join(root, "bin")
	for _, d := range []string{filepath.Join(work, ".git"), cfg, shim} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	const secret = "FAKEDOTENVVALUE98765"
	dump := filepath.Join(root, "env.dump")
	for path, body := range map[string]string{
		filepath.Join(cfg, ".env"):        "ANTHROPIC_API_KEY=" + secret + "\n",
		filepath.Join(cfg, "config.toml"): "[provider]\nkind = \"anthropic\"\nmodel = \"m\"\napi_key_env = \"ANTHROPIC_API_KEY\"\n",
		filepath.Join(shim, "git"):        "#!/bin/sh\nenv >> '" + dump + "'\nexit 128\n",
	} {
		if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command(bin, "doctor")
	cmd.Dir = work
	cmd.Env = []string{"PATH=" + shim + ":/usr/bin:/bin", "HOME=" + filepath.Join(root, "home"),
		"XDG_CONFIG_HOME=" + filepath.Join(root, "cfg"), "HTTPS_PROXY=http://127.0.0.1:1"}
	out, _ := cmd.CombinedOutput()
	got, err := os.ReadFile(dump)
	if err != nil {
		t.Fatalf("git was never run: %v\n%s", err, out)
	}
	if strings.Contains(string(got), secret) {
		t.Error("a child process received the key from .env")
	}
}
