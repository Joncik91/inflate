package harvester

import (
	"os"
	"path/filepath"
	"testing"
)

// appendConfig adds text to a config file; git cannot set an empty subsection
// name from the command line in every version, a file can always hold one.
func appendConfig(t *testing.T, file, text string) {
	t.Helper()
	old, err := os.ReadFile(file)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	mustWrite(t, file, string(old)+text, 0o644)
}

// A filter whose name is the empty string is a filter like any other.
func TestGitFilterEmptyNameIsNotRun(t *testing.T) {
	needUnix(t)
	root := gitSandbox(t)
	repo := filepath.Join(root, "repo")
	newAttrRepo(t, repo, "")
	script, ran := catMarker(t, root, "clean")
	appendConfig(t, filepath.Join(repo, ".git", "config"), "[filter \"\"]\n\tclean = "+script+"\n")
	mustNotRunFilter(t, repo, ran)
}

func TestGitFilterEmptyNameProcessIsNotRun(t *testing.T) {
	needUnix(t)
	root := gitSandbox(t)
	repo := filepath.Join(root, "repo")
	newAttrRepo(t, repo, "")
	script, ran := marker(t, root, "process")
	appendConfig(t, filepath.Join(repo, ".git", "config"), "[filter \"\"]\n\tprocess = "+script+"\n\trequired = true\n")
	mustNotRunFilter(t, repo, ran)
}

func TestGitFilterEmptyNameFromWorktreeConfigIsNotRun(t *testing.T) {
	needUnix(t)
	root := gitSandbox(t)
	repo := filepath.Join(root, "repo")
	newAttrRepo(t, repo, "")
	script, ran := catMarker(t, root, "clean")
	gitSetup(t, repo, "", "config", "extensions.worktreeConfig", "true")
	appendConfig(t, filepath.Join(repo, ".git", "config.worktree"), "[filter \"\"]\n\tclean = "+script+"\n")
	mustNotRunFilter(t, repo, ran)
}
