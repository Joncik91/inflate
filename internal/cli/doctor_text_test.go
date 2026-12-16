//go:build unix

package cli

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// doctorHome gives doctor an empty home and config folder.
func doctorHome(t *testing.T) (cfgDir string) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("HOME", filepath.Join(root, "home"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "cfg"))
	cfgDir = filepath.Join(root, "cfg", "inflate")
	mustMkdir(t, cfgDir)
	return cfgDir
}

func writeMode(t *testing.T, path, body string, mode os.FileMode) {
	t.Helper()
	mustWrite(t, path, body)
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

const inlineKeyConfig = "[provider]\nkind = \"anthropic\"\nmodel = \"m\"\napi_key = \"x\"\n"

func exposedLine(report, name string) bool {
	return containsLineWithMark(report, "✗", name+" was readable by other users")
}

func TestDoctorWarnsAboutReadableInlineKey(t *testing.T) {
	cfg := filepath.Join(doctorHome(t), "config.toml")
	writeMode(t, cfg, inlineKeyConfig, 0o644)
	if report := runDoctor(false); !exposedLine(report, "config.toml") {
		t.Errorf("no warning:\n%s", report)
	}
	writeMode(t, cfg, inlineKeyConfig, 0o600)
	if report := runDoctor(false); exposedLine(report, "config.toml") {
		t.Errorf("warning for a private file:\n%s", report)
	}
}

func TestDoctorIgnoresReadableConfigWithoutKey(t *testing.T) {
	cfg := filepath.Join(doctorHome(t), "config.toml")
	writeMode(t, cfg, "[provider]\nkind = \"anthropic\"\nmodel = \"m\"\n", 0o644)
	if report := runDoctor(false); exposedLine(report, "config.toml") {
		t.Errorf("warning for a config without a key:\n%s", report)
	}
}

func TestDoctorWarnsAboutReadableEnvFile(t *testing.T) {
	dir := doctorHome(t)
	writeMode(t, filepath.Join(dir, "config.toml"), inlineKeyConfig, 0o600)
	env := filepath.Join(dir, ".env")
	writeMode(t, env, "K=v\n", 0o644)
	if report := runDoctor(false); !exposedLine(report, ".env") {
		t.Errorf("no warning:\n%s", report)
	}
	writeMode(t, env, "K=v\n", 0o600)
	if report := runDoctor(false); exposedLine(report, ".env") {
		t.Errorf("warning for a private file:\n%s", report)
	}
}

func stubGit(t *testing.T, msg string) {
	t.Helper()
	old := diagnoseGit
	diagnoseGit = func(string) (string, bool, error) { return "", false, errors.New(msg) }
	t.Cleanup(func() { diagnoseGit = old })
}

func TestDoctorDoesNotTellUsersToTrustAnyFolder(t *testing.T) {
	doctorHome(t)
	stubGit(t, "git context unavailable: fatal: detected dubious ownership in repository")
	report := runDoctor(false)
	want := "git refuses this folder because another user owns it. Only mark it safe if you trust its contents: git config --global --add safe.directory "
	if !strings.Contains(report, want) {
		t.Errorf("hint missing:\n%s", report)
	}
}

func TestDoctorReportHasNoControlCharacters(t *testing.T) {
	dir := doctorHome(t)
	writeMode(t, filepath.Join(dir, "run.lock"), "1\x1b[2J\nx\n", 0o600)
	cwd := filepath.Join(t.TempDir(), "d\x1b]0;t\x07")
	mustMkdir(t, cwd)
	t.Chdir(cwd)
	stubGit(t, "bad \x1b]52;c;eA==\x07 thing")
	report := runDoctor(false)
	if strings.ContainsAny(report, "\x1b\x07") {
		t.Errorf("control characters in report: %q", report)
	}
	for _, want := range []string{"harvester: git — bad", "lockfile present (PID 1"} {
		if !strings.Contains(report, want) {
			t.Errorf("report lacks %q:\n%s", want, report)
		}
	}
}
