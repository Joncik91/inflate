//go:build unix

package harvester

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Joncik91/inflate/internal/config"
)

// npFixture builds parent/ (no .git) holding app/, a repo with a fresh file,
// and puts a logging git in front of PATH.
func npFixture(t *testing.T) (parent, app, log string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", filepath.Join(root, "home"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "home", ".config"))
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	parent = filepath.Join(root, "parent")
	app = filepath.Join(parent, "app")
	if err := os.MkdirAll(app, 0o755); err != nil {
		t.Fatal(err)
	}
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(app, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"add", "main.go"},
		{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q", "-m", "first"},
	} {
		cmd := exec.Command(realGit, args...)
		cmd.Dir = app
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	bin := filepath.Join(root, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	log = filepath.Join(root, "git.log")
	script := "#!/bin/sh\necho \"$PWD $*\" >> '" + log + "'\nexec '" + realGit + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return parent, app, log
}

func npHarvest(t *testing.T, dir string) ContextBundle {
	t.Helper()
	h, err := New(Options{ProjectDir: dir, Profile: config.Profile{Identity: "tester"}})
	if err != nil {
		t.Fatal(err)
	}
	h.collectOnce()
	return h.Latest()
}

func TestHarvestNeverEntersAChildRepo(t *testing.T) {
	parent, _, log := npFixture(t)
	b := npHarvest(t, parent)
	if b.Git != "" || b.GitOK {
		t.Errorf("git context taken from a child folder:\n%s", b.Git)
	}
	if b.Cwd != parent {
		t.Errorf("Cwd = %q, want %q", b.Cwd, parent)
	}
	ran, err := os.ReadFile(log)
	// A missing log means no git ran at all.
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if strings.Contains(string(ran), filepath.Join("parent", "app")) {
		t.Errorf("git ran in the child:\n%s", ran)
	}
	if !slices.Contains(b.NeighborRepos, "app") {
		t.Errorf("NeighborRepos = %v, want app", b.NeighborRepos)
	}
}

func TestHarvestStillReadsItsOwnRepo(t *testing.T) {
	_, app, _ := npFixture(t)
	b := npHarvest(t, app)
	if !b.GitOK || !strings.Contains(b.Git, "branch: main") {
		t.Errorf("own repo not collected: ok=%v git=%q", b.GitOK, b.Git)
	}
}
