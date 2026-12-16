// Real path: none, because the JSONL path runs only from the TUI harvest;
// harvester_test.go drives `collectOnce` with a temp Claude projects dir, the
// same code path the TUI calls.

package harvester

import (
	"encoding/json"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/Joncik91/inflate/internal/config"
)

// Every token is built at run time.
const tokenChars = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"

func body(rng *rand.Rand, alphabet string, n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = alphabet[rng.Intn(len(alphabet))]
	}
	return string(b)
}

// shapes are token forms the scrubber knows: prefix plus a random body.
var shapes = []func(*rand.Rand) (prefix, rest string){
	func(r *rand.Rand) (string, string) { return "gh" + "p_", body(r, tokenChars, 36) },
	func(r *rand.Rand) (string, string) { return "sk_" + "live_", body(r, tokenChars, 24) },
	func(r *rand.Rand) (string, string) { return "whsec" + "_", body(r, tokenChars, 32) },
	func(r *rand.Rand) (string, string) { return "gl" + "pat-", body(r, tokenChars, 20) },
	func(r *rand.Rand) (string, string) { return "h" + "f_", body(r, tokenChars[:52], 34) },
	func(r *rand.Rand) (string, string) { return "gs" + "k_", body(r, tokenChars, 52) },
}

type ev struct{ role, text string }

func writeEvents(t *testing.T, dir string, events []ev) {
	t.Helper()
	var sb strings.Builder
	for _, e := range events {
		line, err := json.Marshal(map[string]any{
			"type":    e.role,
			"message": map[string]any{"role": e.role, "content": e.text},
		})
		if err != nil {
			t.Fatal(err)
		}
		sb.Write(line)
		sb.WriteByte('\n')
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "s.jsonl"), []byte(sb.String()), 0o600); err != nil {
		t.Fatal(err)
	}
}

func noResidue(t *testing.T, out, rest string) {
	t.Helper()
	for i := 0; i+8 <= len(rest); i++ {
		if strings.Contains(out, rest[i:i+8]) {
			t.Fatalf("part of a token survives (window %d) in %q", i, out)
		}
	}
}

// inMessage is one assistant reply with the token starting at offset at.
func inMessage(at int, token string) []ev {
	return []ev{{"assistant", strings.Repeat("a", at-1) + " " + token}}
}

// inBlock is one error line placed so that the token starts near byte at of
// the rendered block ("errors / stack traces:\n" is 23 bytes, the indent 2).
func inBlock(at int, token string) []ev {
	head := "Error "
	return []ev{{"user", head + strings.Repeat("-", at-25-len(head)-1) + " " + token + " " + strings.Repeat("-", 900)}}
}

// 9.1
func TestJSONLScrubBeforeMessageCut(t *testing.T) {
	rng := rand.New(rand.NewSource(91))
	prefix, rest := shapes[0](rng)
	dir := t.TempDir()
	writeEvents(t, dir, inMessage(180, prefix+rest))
	out, ok := CollectJSONL(dir)
	if !ok || !strings.Contains(out, "[REDACTED]") {
		t.Fatalf("ok=%v out=%q", ok, out)
	}
	noResidue(t, out, rest)
}

// 9.2
func TestJSONLScrubBeforeBlockCut(t *testing.T) {
	rng := rand.New(rand.NewSource(92))
	prefix, rest := shapes[0](rng)
	dir := t.TempDir()
	writeEvents(t, dir, inBlock(3980, prefix+rest))
	out, ok := CollectJSONL(dir)
	if !ok || !strings.Contains(out, "[REDACTED]") || !strings.Contains(out, "(truncated)") {
		t.Fatalf("ok=%v out tail=%q", ok, out[max(0, len(out)-120):])
	}
	noResidue(t, out, rest)
}

// 9.3
func TestJSONLRedactionCount(t *testing.T) {
	rng := rand.New(rand.NewSource(93))
	p1, r1 := shapes[0](rng)
	p2, r2 := shapes[1](rng)
	pw := "Ab3d" + "Ef9h"
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	history := filepath.Join(home, "history")
	if err := os.WriteFile(history, []byte("ls\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HISTFILE", history)
	project := filepath.Join(home, "project")
	if err := os.Mkdir(project, 0o700); err != nil {
		t.Fatal(err)
	}
	projects := filepath.Join(home, "claude-projects")
	sessions := filepath.Join(home, "claude-sessions")
	writeEvents(t, filepath.Join(projects, ProjectDirName(project)), []ev{
		{"assistant", "the token is " + p1 + r1},
		{"assistant", "the key is " + p2 + r2},
		{"assistant", "run sshpass -p " + pw + " ssh host"},
	})
	out, n, ok := CollectJSONLForSession(project, sessions, projects)
	if !ok || n != 3 || strings.Count(out, "[REDACTED]") != 3 {
		t.Fatalf("ok=%v n=%d out=%q", ok, n, out)
	}
	for _, rest := range []string{r1, r2, pw} {
		noResidue(t, out, rest)
	}
	h, err := New(Options{ProjectDir: project, ClaudeProjectsRoot: projects, ClaudeSessionsDir: sessions, Profile: config.Profile{}})
	if err != nil {
		t.Fatal(err)
	}
	h.collectOnce()
	bundle := h.Latest()
	if !bundle.JSONLOK || bundle.Redacted != 3 {
		t.Errorf("JSONLOK=%v Redacted=%d, want 3; %q", bundle.JSONLOK, bundle.Redacted, bundle.JSONL)
	}
	for _, rest := range []string{r1, r2, pw} {
		noResidue(t, bundle.JSONL, rest)
	}
}

// 9.4: captured from the fixture before this change. File order comes from a
// map, so lines are compared sorted.
func TestJSONLBenignTextUnchanged(t *testing.T) {
	golden := "files referenced:\n  src/main.go\n  src/foo.rs:47\nrecent assistant replies:\n  - hi back, edit src/main.go please\n  - thread 'main' panicked at src/foo.rs:47 called Option::unwrap() on None\n"
	got, ok := CollectJSONL("testdata")
	sorted := func(s string) string {
		lines := strings.Split(s, "\n")
		sort.Strings(lines)
		return strings.Join(lines, "\n")
	}
	if !ok || sorted(got) != sorted(golden) {
		t.Fatalf("ok=%v got %q, want %q", ok, got, golden)
	}
}

// Input space: token type, and position relative to both cuts.
func TestJSONLScrubGenerated(t *testing.T) {
	rng := rand.New(rand.NewSource(9))
	root := t.TempDir()
	for n := range 300 {
		prefix, rest := shapes[rng.Intn(len(shapes))](rng)
		var events []ev
		if n%2 == 0 {
			events = inMessage(150+rng.Intn(101), prefix+rest)
		} else {
			events = inBlock(3900+rng.Intn(201), prefix+rest)
		}
		project := filepath.Join(root, "none")
		writeEvents(t, filepath.Join(root, ProjectDirName(project)), events)
		out, count, ok := CollectJSONLForSession(project, filepath.Join(root, "sessions"), root)
		if !ok || count != 1 {
			t.Fatalf("case %d: ok=%v count=%d", n, ok, count)
		}
		noResidue(t, out, rest)
	}
}
