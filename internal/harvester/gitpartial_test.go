package harvester

// Real path: DiagnoseGit and CollectGit on a real repository whose index file
// is unreadable, so the diff and status commands fail while rev-parse and log
// still work; the repository is built by the test with the real git.

import (
	"path/filepath"
	"strings"
	"testing"
)

const partialMarker = "incomplete: diff stat, modified, staged, untracked could not be read\n"

func corruptIndexRepo(t *testing.T) string {
	repo := normalRepo(t, gitSandbox(t))
	mustWrite(t, filepath.Join(repo, ".git", "index"), "not an index", 0o644)
	return repo
}

// 18.1
func TestGitPartialNamesTheMissingSections(t *testing.T) {
	out, ok, err := DiagnoseGit(corruptIndexRepo(t))
	if !ok {
		t.Fatalf("ok=false err=%v", err)
	}
	for _, want := range []string{"branch: main\n", "first subject", partialMarker} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if err == nil || !strings.Contains(err.Error(), "git context incomplete: diff stat, modified, staged, untracked") {
		t.Errorf("err = %v", err)
	}
}

// 18.2
func TestGitPartialSilentWhenAllSectionsRead(t *testing.T) {
	out, ok, err := DiagnoseGit(normalRepo(t, gitSandbox(t)))
	if !ok || err != nil {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if strings.Contains(out, "incomplete") {
		t.Errorf("marker in a complete context:\n%s", out)
	}
}

// 18.3
func TestGitPartialMarkerReachesCollectGit(t *testing.T) {
	out, ok := CollectGit(corruptIndexRepo(t))
	if !ok || !strings.Contains(out, partialMarker) {
		t.Errorf("ok=%v out=%q", ok, out)
	}
}
