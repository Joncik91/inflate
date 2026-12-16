//go:build unix

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Real path: the built binary's doctor command, run in a folder that only holds
// a child repo.
func TestDoctorInParentFolderDoesNotEnterChild(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(root, "inflate")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		// The toolchain is not always on PATH; use the one that runs the test.
		t.Fatalf("go build: %v: %s", err, out)
	}
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	parent := filepath.Join(root, "parent")
	app := filepath.Join(parent, "app")
	if err := os.MkdirAll(app, 0o755); err != nil {
		t.Fatal(err)
	}
	init := exec.Command(realGit, "init", "-q")
	init.Dir = app
	if out, err := init.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	shim := filepath.Join(root, "bin")
	if err := os.MkdirAll(shim, 0o755); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(root, "git.log")
	script := "#!/bin/sh\necho \"$PWD $*\" >> '" + log + "'\nexec '" + realGit + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(shim, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "doctor")
	cmd.Dir = parent
	cmd.Env = []string{"PATH=" + shim + ":/usr/bin:/bin", "HOME=" + filepath.Join(root, "home"), "PWD=" + parent}
	out, _ := cmd.CombinedOutput()
	if !strings.Contains(string(out), "harvester: git — ") {
		t.Errorf("doctor does not report git as unavailable:\n%s", out)
	}
	ran, err := os.ReadFile(log)
	// A missing log means no git ran at all.
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if strings.Contains(string(ran), filepath.Join("parent", "app")) {
		t.Errorf("git ran in the child:\n%s", ran)
	}
}
