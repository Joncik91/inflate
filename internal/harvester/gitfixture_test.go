package harvester

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func isUnix() bool { return runtime.GOOS != "windows" }

func needUnix(t *testing.T) {
	t.Helper()
	if !isUnix() {
		t.Skip("marker scripts need POSIX sh")
	}
}

// gitSandbox points git at empty user and system config and returns a fresh
// symlink-free root folder.
func gitSandbox(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(root, "home")
	mustMkdir(t, filepath.Join(home, ".config"))
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, name := range []string{"GIT_CONFIG_GLOBAL", "GIT_CONFIG_SYSTEM", "GIT_CONFIG_PARAMETERS", "GIT_CONFIG_COUNT", "GIT_DIR", "GIT_WORK_TREE"} {
		t.Setenv(name, "")
		os.Unsetenv(name)
	}
	return root
}

func mustMkdir(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
}

func mustWrite(t *testing.T, path, body string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
}

// git runs a setup command in dir and returns its trimmed stdout.
func gitSetup(t *testing.T, dir, stdin string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(stdin)
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid")
	out, err := cmd.Output()
	if err != nil {
		var stderr string
		if ee, ok := err.(*exec.ExitError); ok {
			stderr = string(ee.Stderr)
		}
		t.Fatalf("git %v: %v %s", args, err, stderr)
	}
	return strings.TrimSpace(string(out))
}

// newRepo makes dir a repo on main with one commit of tracked.txt.
func newRepo(t *testing.T, dir string) {
	t.Helper()
	mustMkdir(t, dir)
	gitSetup(t, dir, "", "init", "-q", "-b", "main")
	mustWrite(t, filepath.Join(dir, "tracked.txt"), "one\n", 0o644)
	gitSetup(t, dir, "", "add", "tracked.txt")
	tree := gitSetup(t, dir, "", "write-tree")
	commit := gitSetup(t, dir, "", "commit-tree", tree, "-m", "first subject")
	gitSetup(t, dir, "", "update-ref", "refs/heads/main", commit)
}

func modify(t *testing.T, repo string) {
	t.Helper()
	mustWrite(t, filepath.Join(repo, "tracked.txt"), "one\ntwo\n", 0o644)
}

// marker writes a script that records that it ran, and returns the script and
// the file it creates.
func marker(t *testing.T, root, name string) (script, ran string) {
	t.Helper()
	dir := filepath.Join(root, "markers")
	mustMkdir(t, dir)
	ran = filepath.Join(dir, name)
	script = filepath.Join(dir, name+".sh")
	mustWrite(t, script, "#!/bin/sh\n: > '"+ran+"'\n", 0o755)
	return script, ran
}

func fired(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// control runs the unhardened call and requires that it creates the marker,
// then removes it.
func control(t *testing.T, repo, ran string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = repo
	_ = cmd.Run()
	if !fired(ran) {
		t.Fatalf("fixture is not live: git %v did not run %s", args, ran)
	}
	if err := os.Remove(ran); err != nil {
		t.Fatal(err)
	}
}

// newFsmonitorRepo makes a repo with a modified file whose local config names a
// monitor script.
func newFsmonitorRepo(t *testing.T, root string) (repo, ran string) {
	t.Helper()
	repo = filepath.Join(root, "fsmonitor")
	newRepo(t, repo)
	modify(t, repo)
	script, ran := marker(t, root, "monitor")
	gitSetup(t, repo, "", "config", "core.fsmonitor", script)
	return repo, ran
}

// fakeGit puts a git in front of PATH that logs its arguments. With an empty
// body it then runs the real git; otherwise it runs body. The returned func
// gives the logged calls.
func fakeGit(t *testing.T, root, body string) func() []string {
	t.Helper()
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(root, "bin")
	mustMkdir(t, bin)
	log := filepath.Join(root, "git.log")
	if body == "" {
		body = "exec '" + real + "' \"$@\""
	}
	mustWrite(t, filepath.Join(bin, "git"), "#!/bin/sh\nprintf '%s\\n' \"$*\" >> '"+log+"'\n"+body+"\n", 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return func() []string {
		data, err := os.ReadFile(log)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			t.Fatal(err)
		}
		return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	}
}

// swapEnvFilter replaces gitEnvFilter for one test.
func swapEnvFilter(t *testing.T, f func([]string) []string) {
	t.Helper()
	old := gitEnvFilter
	gitEnvFilter = f
	t.Cleanup(func() { gitEnvFilter = old })
}
