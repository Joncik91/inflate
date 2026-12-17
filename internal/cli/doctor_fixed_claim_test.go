//go:build unix

package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const fixedClaim = "permissions are fixed now"

func exposedHint(t *testing.T, report, name string) string {
	t.Helper()
	for _, line := range strings.Split(report, "\n") {
		if strings.Contains(line, name+" was readable by other users") {
			return line
		}
	}
	t.Fatalf("no %s warning:\n%s", name, report)
	return ""
}

// checkStillOpen: a file that is still readable is never reported as repaired.
func checkStillOpen(t *testing.T, report, name, path string) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o077 == 0 {
		t.Fatalf("%s became private; the case needs a file that stays open", name)
	}
	line := exposedHint(t, report, name)
	if strings.Contains(line, fixedClaim) || !strings.Contains(line, "chmod 600 "+path) {
		t.Errorf("wrong hint for a file that is still readable: %s", line)
	}
}

func TestDoctorUnparseableEnvIsNotReportedAsFixed(t *testing.T) {
	dir := doctorHome(t)
	writeMode(t, filepath.Join(dir, "config.toml"), inlineKeyConfig, 0o600)
	env := filepath.Join(dir, ".env")
	writeMode(t, env, "K=\"FAKEKEYVALUE123\n", 0o644)
	checkStillOpen(t, runDoctor(false), ".env", env)
}

func TestDoctorEnvWithoutConfigIsNotReportedAsFixed(t *testing.T) {
	env := filepath.Join(doctorHome(t), ".env")
	writeMode(t, env, "K=v\n", 0o644)
	checkStillOpen(t, runDoctor(false), ".env", env)
}

func TestDoctorEnvBesideBrokenConfigIsNotReportedAsFixed(t *testing.T) {
	dir := doctorHome(t)
	writeMode(t, filepath.Join(dir, "config.toml"), "[provider\n", 0o600)
	env := filepath.Join(dir, ".env")
	writeMode(t, env, "K=v\n", 0o644)
	checkStillOpen(t, runDoctor(false), ".env", env)
}

func TestDoctorReportsEachFileByItsOwnState(t *testing.T) {
	dir := doctorHome(t)
	writeMode(t, filepath.Join(dir, "config.toml"), inlineKeyConfig, 0o644)
	env := filepath.Join(dir, ".env")
	writeMode(t, env, "K=\"FAKEKEYVALUE123\n", 0o644)
	report := runDoctor(false)
	if line := exposedHint(t, report, "config.toml"); !strings.Contains(line, fixedClaim) {
		t.Errorf("repaired file not reported as fixed: %s", line)
	}
	checkStillOpen(t, report, ".env", env)
}
