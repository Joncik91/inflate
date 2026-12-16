package harvester

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// newPromisorRepo is a partial clone with the committed blob of the modified
// file removed, so a plain diff has to fetch it from url.
func newPromisorRepo(t *testing.T, repo, url string) {
	t.Helper()
	newRepo(t, repo)
	blob := gitSetup(t, repo, "", "rev-parse", "HEAD:tracked.txt")
	if err := os.Remove(filepath.Join(repo, ".git", "objects", blob[:2], blob[2:])); err != nil {
		t.Fatal(err)
	}
	modify(t, repo)
	gitSetup(t, repo, "", "config", "core.repositoryformatversion", "1")
	gitSetup(t, repo, "", "config", "extensions.partialclone", "origin")
	gitSetup(t, repo, "", "config", "remote.origin.promisor", "true")
	gitSetup(t, repo, "", "config", "remote.origin.url", url)
}

// newSSHPromisorRepo is the fixture of checks 3.2 and 3.6.
func newSSHPromisorRepo(t *testing.T, root string) (repo, ran string) {
	t.Helper()
	repo = filepath.Join(root, "promisor")
	newPromisorRepo(t, repo, "ssh://example.invalid/r")
	script, ran := marker(t, root, "ssh")
	mustWrite(t, script, "#!/bin/sh\n: > '"+ran+"'\nexit 1\n", 0o755)
	gitSetup(t, repo, "", "config", "core.sshCommand", script)
	return repo, ran
}

// newPathPromisorRepo fetches from a local path through a repo-named command.
func newPathPromisorRepo(t *testing.T, root string) (repo, ran string) {
	t.Helper()
	repo = filepath.Join(root, "repo")
	source := filepath.Join(root, "source")
	newRepo(t, source)
	newPromisorRepo(t, repo, source)
	script, ran := marker(t, root, "uploadpack")
	gitSetup(t, repo, "", "config", "remote.origin.uploadpack", script)
	return repo, ran
}

func mustNotFetch(t *testing.T, repo, ran string) {
	t.Helper()
	control(t, repo, ran, "diff", "--stat")
	start := time.Now()
	out, ok, err := DiagnoseGit(repo)
	took := time.Since(start)
	if fired(ran) {
		t.Fatal("DiagnoseGit started a fetch")
	}
	if !ok || !strings.Contains(out, "branch: main") {
		t.Fatalf("ok=%v err=%v out=%q", ok, err, out)
	}
	if took > time.Second {
		t.Errorf("DiagnoseGit took %v", took)
	}
}

// 3.1
func TestGitRouteSubmoduleIsNotRead(t *testing.T) {
	root := gitSandbox(t)
	repo := filepath.Join(root, "repo")
	newRepo(t, repo)
	sub := filepath.Join(repo, "vendored-sub")
	newRepo(t, sub)
	gitSetup(t, repo, "", "add", "vendored-sub")
	tree := gitSetup(t, repo, "", "write-tree")
	commit := gitSetup(t, repo, "", "commit-tree", tree, "-p", "HEAD", "-m", "second subject")
	gitSetup(t, repo, "", "update-ref", "refs/heads/main", commit)
	modify(t, sub)
	modify(t, repo)
	if got := gitSetup(t, repo, "", "status", "--porcelain"); !strings.Contains(got, "vendored-sub") {
		t.Fatalf("fixture is not live: %q", got)
	}
	out, ok, err := DiagnoseGit(repo)
	if !ok || !strings.Contains(out, "tracked.txt") {
		t.Fatalf("ok=%v err=%v out=%q", ok, err, out)
	}
	if strings.Contains(out, "vendored-sub") {
		t.Errorf("the submodule was read: %q", out)
	}
}

// 3.2
func TestGitRouteFetchOverSSH(t *testing.T) {
	needUnix(t)
	repo, ran := newSSHPromisorRepo(t, gitSandbox(t))
	mustNotFetch(t, repo, ran)
}

// 3.3
func TestGitRouteFetchFromPath(t *testing.T) {
	needUnix(t)
	repo, ran := newPathPromisorRepo(t, gitSandbox(t))
	mustNotFetch(t, repo, ran)
}

// 3.3b
func TestGitRouteFetchSSHAllowedByRepo(t *testing.T) {
	needUnix(t)
	repo, ran := newSSHPromisorRepo(t, gitSandbox(t))
	gitSetup(t, repo, "", "config", "protocol.ssh.allow", "always")
	mustNotFetch(t, repo, ran)
}

// 3.3c
func TestGitRouteFetchFileAllowedByRepo(t *testing.T) {
	needUnix(t)
	repo, ran := newPathPromisorRepo(t, gitSandbox(t))
	gitSetup(t, repo, "", "config", "protocol.file.allow", "always")
	mustNotFetch(t, repo, ran)
}

// 3.3c, second variant
func TestGitRouteFetchExtAllowedByRepo(t *testing.T) {
	needUnix(t)
	root := gitSandbox(t)
	repo := filepath.Join(root, "repo")
	script, ran := marker(t, root, "ext")
	newPromisorRepo(t, repo, "ext::"+script+" %S")
	gitSetup(t, repo, "", "config", "protocol.ext.allow", "always")
	mustNotFetch(t, repo, ran)
}

// 3.3d
func TestGitRouteFetchFileAllowedByUser(t *testing.T) {
	needUnix(t)
	root := gitSandbox(t)
	repo, ran := newPathPromisorRepo(t, root)
	mustWrite(t, filepath.Join(root, "home", ".gitconfig"), "[protocol \"file\"]\n\tallow = always\n", 0o644)
	mustNotFetch(t, repo, ran)
}

// 3.3e
func TestGitRouteProtocolPairs(t *testing.T) {
	recs := []configRecord{
		{"system", "protocol.sys.allow", "always", true},
		{"global", "protocol.file.allow", "user", true},
		{"local", "protocol.myhelper.allow", "always", true},
		{"worktree", "protocol.Wt.allow", "always", true},
		{"local", "protocol..allow", "always", true},
		{"local", "protocol.myhelper.allow", "never", true},
		{"command", "protocol.own.allow", "never", true},
		{"command", "protocol.allow", "never", true},
		{"local", "protocol.allow", "always", true},
		{"local", "protocol.version", "2", true},
	}
	got, err := derivePairs(recs)
	want := []gitPair{
		{"protocol.sys.allow", "never"},
		{"protocol.file.allow", "never"},
		{"protocol.myhelper.allow", "never"},
		{"protocol.Wt.allow", "never"},
		{"protocol..allow", "never"},
	}
	if err != nil || !equalPairs(got, want) {
		t.Fatalf("pairs = %v err=%v, want %v", got, err, want)
	}
}

func equalPairs(a, b []gitPair) bool {
	if len(a) != len(b) {
		return false
	}
	seen := map[gitPair]bool{}
	for _, p := range a {
		seen[p] = true
	}
	for _, p := range b {
		if !seen[p] {
			return false
		}
	}
	return true
}

// Filter names and protocol names share one cap of 64.
func TestGitRouteNameCapIsShared(t *testing.T) {
	recs := func(filters, protocols int) []configRecord {
		var out []configRecord
		for i := range filters {
			out = append(out, configRecord{"local", "filter.f" + strconv.Itoa(i) + ".clean", "x", true})
		}
		for i := range protocols {
			out = append(out, configRecord{"local", "protocol.p" + strconv.Itoa(i) + ".allow", "always", true})
		}
		return out
	}
	got, err := derivePairs(recs(32, 32))
	if err != nil || len(got) != 32*4+32 {
		t.Fatalf("64 names: %d pairs, err=%v", len(got), err)
	}
	for _, c := range [][2]int{{32, 33}, {0, 65}} {
		if _, err := derivePairs(recs(c[0], c[1])); !errors.Is(err, errTooManyFilters) {
			t.Errorf("%d filters and %d protocols: err=%v", c[0], c[1], err)
		}
	}
}

// 3.4
func TestGitRouteOtherWorkTree(t *testing.T) {
	root := gitSandbox(t)
	repo := filepath.Join(root, "repo")
	newRepo(t, repo)
	other := filepath.Join(root, "other")
	mustMkdir(t, other)
	mustWrite(t, filepath.Join(other, "PRIVATE-NOTES.txt"), "x\n", 0o644)
	gitSetup(t, repo, "", "config", "core.worktree", other)
	if got := gitSetup(t, repo, "", "status", "--porcelain"); !strings.Contains(got, "PRIVATE-NOTES.txt") {
		t.Fatalf("fixture is not live: %q", got)
	}
	out, _, _ := DiagnoseGit(repo)
	if strings.Contains(out, "PRIVATE-NOTES.txt") {
		t.Errorf("another work tree was read: %q", out)
	}
}

// 3.5
func TestGitRouteLinkedWorktree(t *testing.T) {
	root := gitSandbox(t)
	repo := filepath.Join(root, "repo")
	newRepo(t, repo)
	wt := filepath.Join(root, "linked")
	gitSetup(t, repo, "", "worktree", "add", "-q", "-b", "side", wt)
	if info, err := os.Stat(filepath.Join(wt, ".git")); err != nil || info.IsDir() {
		t.Fatalf("fixture: .git is not a file: %v", err)
	}
	out, ok, err := DiagnoseGit(wt)
	if !ok || !strings.Contains(out, "branch: side") {
		t.Fatalf("ok=%v err=%v out=%q", ok, err, out)
	}
}

// 3.5b
func TestGitRouteMonitorFromWorktreeConfig(t *testing.T) {
	needUnix(t)
	root := gitSandbox(t)
	repo := filepath.Join(root, "repo")
	newRepo(t, repo)
	modify(t, repo)
	script, ran := marker(t, root, "monitor")
	gitSetup(t, repo, "", "config", "extensions.worktreeConfig", "true")
	gitSetup(t, repo, "", "config", "--worktree", "core.fsmonitor", script)
	control(t, repo, ran, "status", "--porcelain")
	out, ok, err := DiagnoseGit(repo)
	if fired(ran) {
		t.Fatal("DiagnoseGit ran the monitor command")
	}
	if !ok || !strings.Contains(out, "tracked.txt") {
		t.Fatalf("ok=%v err=%v out=%q", ok, err, out)
	}
}
