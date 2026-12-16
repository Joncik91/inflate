package output

import (
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Joncik91/inflate/internal/textsafe"
)

// stubXdotool puts an xdotool on PATH that records its arguments and stdin.
func stubXdotool(t *testing.T) (read func() (argv []string, stdin string)) {
	t.Helper()
	dir := t.TempDir()
	argvFile, stdinFile := filepath.Join(dir, "argv"), filepath.Join(dir, "stdin")
	script := "#!/bin/sh\nfor a in \"$@\"; do printf '%s\\n' \"$a\"; done > '" + argvFile + "'\ncat > '" + stdinFile + "'\n"
	if err := os.WriteFile(filepath.Join(dir, "xdotool"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":/usr/bin:/bin")
	return func() ([]string, string) {
		a, err := os.ReadFile(argvFile)
		if err != nil {
			t.Fatal(err)
		}
		in, err := os.ReadFile(stdinFile)
		if err != nil {
			t.Fatal(err)
		}
		return strings.Split(strings.TrimSuffix(string(a), "\n"), "\n"), string(in)
	}
}

var fixedArgv = []string{"type", "--delay", "4", "--file", "-"}

func paste(t *testing.T, text string, window int) ([]string, string) {
	t.Helper()
	read := stubXdotool(t)
	if err := Paste(text, window); err != nil {
		t.Fatal(err)
	}
	return read()
}

func TestPasteSendsOptionLookingTextOnStdin(t *testing.T) {
	argv, stdin := paste(t, "--file=/etc/hostname", 0)
	if !slices.Equal(argv, fixedArgv) {
		t.Errorf("argv = %q, want %q", argv, fixedArgv)
	}
	if stdin != "--file=/etc/hostname" {
		t.Errorf("stdin = %q", stdin)
	}
}

func TestPasteTypesOneLine(t *testing.T) {
	_, stdin := paste(t, "rm -rf x\nsecond\r\nthird", 0)
	if stdin != "rm -rf x second third" {
		t.Errorf("stdin = %q", stdin)
	}
}

func TestPasteTargetsWindow(t *testing.T) {
	argv, _ := paste(t, "hi", 4242)
	want := []string{"type", "--delay", "4", "--window", "4242", "--file", "-"}
	if !slices.Equal(argv, want) {
		t.Errorf("argv = %q, want %q", argv, want)
	}
}

func TestPasteWithoutXdotool(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	err := Paste("hi", 0)
	if err == nil || err.Error() != "xdotool not installed" {
		t.Fatalf("err = %v", err)
	}
}

func TestPasteGenerated(t *testing.T) {
	rng := rand.New(rand.NewSource(11))
	parts := []string{"\n", "\t", "\r", "\r\n", "-", "--", "=", "\"", "'", " ", "a", "Return", "é", "界", "🙂", "\x1b", "--window", "$(x)", "\\"}
	read := stubXdotool(t)
	for n := range 500 {
		var sb strings.Builder
		for range rng.Intn(12) {
			sb.WriteString(parts[rng.Intn(len(parts))])
		}
		text := sb.String()
		if err := Paste(text, 0); err != nil {
			t.Fatalf("case %d %q: %v", n, text, err)
		}
		argv, stdin := read()
		if !slices.Equal(argv, fixedArgv) {
			t.Fatalf("case %d %q: argv = %q", n, text, argv)
		}
		if stdin != textsafe.OneLine(text) || strings.ContainsAny(stdin, "\n\r") {
			t.Fatalf("case %d %q: stdin = %q", n, text, stdin)
		}
	}
}
