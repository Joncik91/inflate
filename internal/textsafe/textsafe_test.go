package textsafe

import (
	"math/rand"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestDisplayDropsEscapeSequenceBytes(t *testing.T) {
	if got := Display("a\x1b]52;c;SGVsbG8=\x07b"); got != "a]52;c;SGVsbG8=b" {
		t.Errorf("got %q", got)
	}
}

func TestDisplayHandlesControlsAndBadBytes(t *testing.T) {
	for in, want := range map[string]string{
		"\u009b31m x": "31m x",
		"\x7f":        "",
		"\r\n":        "\n",
		"\r":          "",
		"\xff":        "�",
	} {
		if got := Display(in); got != want {
			t.Errorf("Display(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDisplayKeepsGoodText(t *testing.T) {
	in := "line1\nline2\tx \U0001F600 中文 é"
	if got := Display(in); got != in {
		t.Errorf("got %q", got)
	}
}

func TestOneLine(t *testing.T) {
	for in, want := range map[string]string{
		"rm -rf x\nsecond\r\nthird": "rm -rf x second third",
		"  a\tb\n":                  "a b",
		"x\x1b\ry":                  "xy",
	} {
		got := OneLine(in)
		if got != want {
			t.Errorf("OneLine(%q) = %q, want %q", in, got, want)
		}
		if again := OneLine(got); again != got {
			t.Errorf("not idempotent: %q then %q", got, again)
		}
	}
}

// reference is the contract written out longhand: the oracle for generated input.
func reference(s string) string {
	s = strings.ReplaceAll(strings.ToValidUTF8(s, "�"), "\r\n", "\n")
	var b strings.Builder
	for _, r := range s {
		control := (r <= 0x1f && r != '\n' && r != '\t') || r == 0x7f || (r >= 0x80 && r <= 0x9f)
		if !control {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func TestDisplayGeneratedInput(t *testing.T) {
	rng := rand.New(rand.NewSource(10))
	pieces := []string{"\x1b", "\x07", "\r", "\n", "\t", "\x00", "\x7f", "\u009b", "\u0085", "\xff", "\xc3", "a", " ", "é", "中"}
	for i := 0; i < 2000; i++ {
		buf := make([]byte, rng.Intn(201))
		for j := range buf {
			buf[j] = byte(rng.Intn(256))
		}
		in := string(buf)
		if i%2 == 1 {
			var b strings.Builder
			for j := rng.Intn(40); j > 0; j-- {
				b.WriteString(pieces[rng.Intn(len(pieces))])
			}
			in = b.String()
		}
		got := Display(in)
		if !utf8.ValidString(got) || got != reference(in) || Display(got) != got {
			t.Fatalf("case %d: Display(%q) = %q, want %q", i, in, got, reference(in))
		}
	}
}
