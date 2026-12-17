//go:build unix

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Real path: the built binary, run the way a user runs "inflate config edit".
func TestConfigEditLeavesPrivateFiles(t *testing.T) {
	tmp := t.TempDir()
	bin := filepath.Join(tmp, "inflate")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	run := func(cfgHome string, args ...string) {
		t.Helper()
		cmd := exec.Command(bin, args...)
		cmd.Env = append(os.Environ(), "XDG_CONFIG_HOME="+cfgHome, "HOME="+filepath.Join(tmp, "home"), "EDITOR=true")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
	}
	mode := func(path string) os.FileMode {
		t.Helper()
		fi, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		return fi.Mode().Perm()
	}

	fresh := filepath.Join(tmp, "fresh")
	run(fresh, "config")
	if m := mode(filepath.Join(fresh, "inflate", "config.toml")); m != 0o600 {
		t.Errorf("new config.toml mode = %o", m)
	}
	if m := mode(filepath.Join(fresh, "inflate")); m != 0o700 {
		t.Errorf("new config dir mode = %o", m)
	}

	old := filepath.Join(tmp, "old")
	dir := filepath.Join(old, "inflate")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, sub := range map[string]string{"config.toml": "config", "profile.toml": "profile", ".env": "env"} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("# mine\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, 0o644); err != nil {
			t.Fatal(err)
		}
		run(old, "config", sub)
		if m := mode(path); m != 0o600 {
			t.Errorf("old %s mode = %o", name, m)
		}
		if got, err := os.ReadFile(path); err != nil || string(got) != "# mine\n" {
			t.Errorf("%s changed: %q %v", name, got, err)
		}
	}
	if m := mode(dir); m != 0o700 {
		t.Errorf("old config dir mode = %o", m)
	}
}
