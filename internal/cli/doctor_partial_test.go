//go:build unix

package cli

// Real path: runDoctor, the function behind `inflate doctor`, with the git
// check answered by a stub; the stub returns what DiagnoseGit returns for a
// repository it could only partly read (ok=true with a non-nil error).

import (
	"errors"
	"strings"
	"testing"
)

func stubGitResult(t *testing.T, out string, ok bool, err error) {
	t.Helper()
	old := diagnoseGit
	diagnoseGit = func(string) (string, bool, error) { return out, ok, err }
	t.Cleanup(func() { diagnoseGit = old })
}

// 18.4
func TestDoctorWarnsWhenGitContextIsIncomplete(t *testing.T) {
	doctorHome(t)
	stubGitResult(t, "branch: main\n", true, errors.New("git context incomplete: diff stat could not be read"))
	report := runDoctor(false)
	want := "[✗] harvester: git incomplete (warn-only) — git context incomplete: diff stat could not be read"
	if !strings.Contains(report, want) {
		t.Errorf("report lacks %q:\n%s", want, report)
	}
}

// 18.5
func TestDoctorPassesWhenGitContextIsComplete(t *testing.T) {
	doctorHome(t)
	stubGitResult(t, "branch: main\n", true, nil)
	report := runDoctor(false)
	if !strings.Contains(report, "[✓] harvester: git in ") || strings.Contains(report, "harvester: git incomplete") {
		t.Errorf("report:\n%s", report)
	}
}
