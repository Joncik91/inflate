package harvester

import (
	"errors"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// catMarker is a filter that records that it ran and passes its input through.
func catMarker(t *testing.T, root, name string) (script, ran string) {
	t.Helper()
	script, ran = marker(t, root, name)
	mustWrite(t, script, "#!/bin/sh\n: > '"+ran+"'\nexec cat\n", 0o755)
	return script, ran
}

// newAttrRepo has one modified file, one file touched with identical bytes and
// a worktree attributes file assigning every path to filter name.
func newAttrRepo(t *testing.T, dir, name string) {
	t.Helper()
	newRepo(t, dir)
	mustWrite(t, filepath.Join(dir, "other.txt"), "same\n", 0o644)
	gitSetup(t, dir, "", "add", "other.txt")
	tree := gitSetup(t, dir, "", "write-tree")
	commit := gitSetup(t, dir, "", "commit-tree", tree, "-p", "HEAD", "-m", "second subject")
	gitSetup(t, dir, "", "update-ref", "refs/heads/main", commit)
	modify(t, dir)
	touchOther(t, dir)
	mustWrite(t, filepath.Join(dir, ".gitattributes"), "* filter="+name+"\n", 0o644)
}

var touches int

// touchOther makes git look at other.txt's content again: same bytes, a
// timestamp the index has not seen. Without it a status run hides the file.
func touchOther(t *testing.T, dir string) {
	t.Helper()
	touches++
	old := time.Now().Add(-time.Hour - time.Duration(touches)*time.Second)
	if err := os.Chtimes(filepath.Join(dir, "other.txt"), old, old); err != nil {
		t.Fatal(err)
	}
}

// newFilterRepo is the fixture of checks 2.1 and 2.7.
func newFilterRepo(t *testing.T, root string) (repo, ran string) {
	t.Helper()
	repo = filepath.Join(root, "filter")
	newAttrRepo(t, repo, "pf")
	script, ran := catMarker(t, root, "clean")
	gitSetup(t, repo, "", "config", "filter.pf.clean", script)
	return repo, ran
}

func mustNotRunFilter(t *testing.T, repo, ran string) {
	t.Helper()
	control(t, repo, ran, "status", "--porcelain")
	touchOther(t, repo)
	out, ok, err := DiagnoseGit(repo)
	if fired(ran) {
		t.Fatal("DiagnoseGit ran the repository's filter")
	}
	if !ok || !strings.Contains(out, "tracked.txt") {
		t.Fatalf("ok=%v err=%v out=%q", ok, err, out)
	}
}

// 2.1
func TestGitFilterCleanIsNotRun(t *testing.T) {
	needUnix(t)
	repo, ran := newFilterRepo(t, gitSandbox(t))
	mustNotRunFilter(t, repo, ran)
}

// 2.2
func TestGitFilterRequiredProcessIsNotRun(t *testing.T) {
	needUnix(t)
	root := gitSandbox(t)
	repo := filepath.Join(root, "repo")
	newAttrRepo(t, repo, "pp")
	script, ran := marker(t, root, "process")
	gitSetup(t, repo, "", "config", "filter.pp.process", script)
	gitSetup(t, repo, "", "config", "filter.pp.required", "true")
	mustNotRunFilter(t, repo, ran)
}

// 2.3
func TestGitFilterFromInfoAttributesIsNotRun(t *testing.T) {
	needUnix(t)
	root := gitSandbox(t)
	repo, ran := newFilterRepo(t, root)
	if err := os.Remove(filepath.Join(repo, ".gitattributes")); err != nil {
		t.Fatal(err)
	}
	mustMkdir(t, filepath.Join(repo, ".git", "info"))
	mustWrite(t, filepath.Join(repo, ".git", "info", "attributes"), "* filter=pf\n", 0o644)
	mustNotRunFilter(t, repo, ran)
}

// 2.4
func TestGitFilterNameWithEqualsIsNotRun(t *testing.T) {
	needUnix(t)
	root := gitSandbox(t)
	repo := filepath.Join(root, "repo")
	newAttrRepo(t, repo, "a=b")
	script, ran := catMarker(t, root, "clean")
	gitSetup(t, repo, "", "config", "filter.a=b.clean", script)
	mustNotRunFilter(t, repo, ran)
}

// 2.5
func TestGitFilterFromIncludedFileIsNotRun(t *testing.T) {
	needUnix(t)
	root := gitSandbox(t)
	repo := filepath.Join(root, "repo")
	newAttrRepo(t, repo, "inc")
	script, ran := catMarker(t, root, "clean")
	outside := filepath.Join(root, "outside.cfg")
	mustWrite(t, outside, "[filter \"inc\"]\n\tclean = "+script+"\n", 0o644)
	gitSetup(t, repo, "", "config", "include.path", outside)
	mustNotRunFilter(t, repo, ran)
}

// 2.6
func TestGitFilterFromWorktreeConfigIsNotRun(t *testing.T) {
	needUnix(t)
	root := gitSandbox(t)
	repo := filepath.Join(root, "repo")
	newAttrRepo(t, repo, "wt")
	script, ran := catMarker(t, root, "clean")
	gitSetup(t, repo, "", "config", "extensions.worktreeConfig", "true")
	gitSetup(t, repo, "", "config", "--worktree", "filter.wt.clean", script)
	mustNotRunFilter(t, repo, ran)
}

// 2.6b
func TestGitFilterNameCap(t *testing.T) {
	needUnix(t)
	root := gitSandbox(t)
	repo, ran := newFilterRepo(t, root)
	script, _ := catMarker(t, root, "clean")
	control(t, repo, ran, "status", "--porcelain")
	for i := 1; i < 64; i++ {
		gitSetup(t, repo, "", "config", fmt.Sprintf("filter.n%d.clean", i), script)
	}
	if _, ok, err := DiagnoseGit(repo); !ok {
		t.Fatalf("64 names: ok=false err=%v", err)
	}
	gitSetup(t, repo, "", "config", "filter.n64.clean", script)
	touchOther(t, repo)
	_, ok, err := DiagnoseGit(repo)
	if ok || !errors.Is(err, errTooManyFilters) {
		t.Fatalf("65 names: ok=%v err=%v, want errTooManyFilters", ok, err)
	}
	if fired(ran) {
		t.Fatal("DiagnoseGit ran the repository's filter")
	}
}

// 2.6c
func TestGitFilterFromGlobalConfigStillRuns(t *testing.T) {
	needUnix(t)
	root := gitSandbox(t)
	repo := filepath.Join(root, "repo")
	newAttrRepo(t, repo, "lfsx")
	script, ran := catMarker(t, root, "trusted")
	gitSetup(t, repo, "", "config", "--global", "filter.lfsx.clean", script)
	out, ok, err := DiagnoseGit(repo)
	if !ok || !strings.Contains(out, "tracked.txt") {
		t.Fatalf("ok=%v err=%v out=%q", ok, err, out)
	}
	if !fired(ran) {
		t.Fatal("the user's own global filter was switched off")
	}
}

func filterPairs(name string) []gitPair {
	return []gitPair{
		{"filter." + name + ".clean", ""},
		{"filter." + name + ".smudge", ""},
		{"filter." + name + ".process", ""},
		{"filter." + name + ".required", "false"},
	}
}

func TestDerivePairsFilters(t *testing.T) {
	recs := []configRecord{
		{"system", "filter.sys.clean", "x", true},
		{"global", "filter.glob.clean", "x", true},
		{"command", "filter.cmd.clean", "x", true},
		{"local", "user.name", "x", true},
		{"local", "filter.clean", "x", true},
		{"local", "filter.A.b.clean", "x", true},
		{"local", "filter.A.b.smudge", "x", true},
		{"worktree", "filter.wt.required", "true", true},
	}
	got, err := derivePairs(recs)
	want := append(filterPairs("A.b"), filterPairs("wt")...)
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("got %v err=%v, want %v", got, err, want)
	}
}

// Input space of slice 2: any bytes git accepts in a subsection name.
func TestGitFilterGeneratedNames(t *testing.T) {
	needUnix(t)
	root := gitSandbox(t)
	repo := filepath.Join(root, "repo")
	newAttrRepo(t, repo, "x")
	script, ran := catMarker(t, root, "clean")
	config := filepath.Join(repo, ".git", "config")
	base, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	alphabet := []string{"a", "b", "Z", "=", ".", " ", `"`, `\`, "é"}
	rng := rand.New(rand.NewSource(2))
	live := 0
	for n := range 200 {
		var sb strings.Builder
		for range 1 + rng.Intn(6) {
			sb.WriteString(alphabet[rng.Intn(len(alphabet))])
		}
		name := sb.String()
		mustWrite(t, config, string(base), 0o644)
		mustWrite(t, filepath.Join(repo, ".gitattributes"), "* filter="+name+"\n", 0o644)
		gitSetup(t, repo, "", "config", "filter."+name+".clean", script)
		// An attribute value cannot hold a space, so git never picks those up.
		if !strings.Contains(name, " ") {
			touchOther(t, repo)
			control(t, repo, ran, "status", "--porcelain")
			live++
		}
		touchOther(t, repo)
		_, ok, err := DiagnoseGit(repo)
		if !ok || fired(ran) {
			t.Fatalf("case %d name %q: ok=%v err=%v ran=%v", n, name, ok, err, fired(ran))
		}
		got, err := derivePairs([]configRecord{{"local", "filter." + name + ".clean", "x", true}})
		if err != nil || !slices.Equal(got, filterPairs(name)) {
			t.Fatalf("case %d name %q: pairs %v err=%v", n, name, got, err)
		}
	}
	if live < 80 {
		t.Fatalf("only %d live cases", live)
	}
}
