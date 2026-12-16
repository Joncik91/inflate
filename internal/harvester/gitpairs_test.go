package harvester

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Slice 1 derives no settings of its own from the repository listing.
func TestDerivePairsAddsNothingYet(t *testing.T) {
	recs := []configRecord{{"local", "diff.autorefreshindex", "true", true}}
	pairs, err := derivePairs(recs)
	if err != nil || len(pairs) != 0 {
		t.Fatalf("pairs = %v, err = %v", pairs, err)
	}
}

// Check 1.12: every git process of a harvest carries the same three settings.
func TestGitHardenEveryCallCarriesFixedPairs(t *testing.T) {
	needUnix(t)
	root := gitSandbox(t)
	repo := filepath.Join(root, "repo")
	newRepo(t, repo)
	modify(t, repo)
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(root, "env.log")
	fakeGit(t, root, "echo \"$GIT_CONFIG_COUNT $GIT_CONFIG_KEY_0=$GIT_CONFIG_VALUE_0 $GIT_CONFIG_KEY_1=$GIT_CONFIG_VALUE_1 $GIT_CONFIG_KEY_2=$GIT_CONFIG_VALUE_2 $GIT_CONFIG_KEY_3=$GIT_CONFIG_VALUE_3\" >> '"+log+"'\nexec '"+real+"' \"$@\"")
	if _, ok := CollectGit(repo); !ok {
		t.Fatal("ok=false")
	}
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	if len(lines) != 8 {
		t.Fatalf("git ran %d times, want 8", len(lines))
	}
	want := "4 core.fsmonitor=false log.showSignature=false diff.autoRefreshIndex=false protocol.allow=never"
	for i, line := range lines {
		if line != want {
			t.Errorf("call %d: %q, want %q", i+1, line, want)
		}
	}
}
