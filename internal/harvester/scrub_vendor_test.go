package harvester

// Real path: none, because the scrubber has no entry point of its own; slice 9's
// real path exercises it through the harvester.
//
// Every token is assembled at run time so no secret-shaped literal is committed.

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

const (
	vsAlnum  = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
	vsAlpha  = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	vsURL    = vsAlnum + "_-"
	vsBase32 = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"
	vsUpper  = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
)

type vsShape struct {
	name string
	// gen returns a whole token and the secret body inside it.
	gen func(r *rand.Rand) (string, string)
}

func vsRun(r *rand.Rand, alphabet string, lo, hi int) string {
	b := make([]byte, lo+r.Intn(hi-lo+1))
	for i := range b {
		b[i] = alphabet[r.Intn(len(alphabet))]
	}
	return string(b)
}

func vsPrefixed(prefix, alphabet string, lo, hi int) func(*rand.Rand) (string, string) {
	return func(r *rand.Rand) (string, string) {
		body := vsRun(r, alphabet, lo, hi)
		return prefix + body, body
	}
}

func vsShapes() []vsShape {
	var out []vsShape
	for _, kind := range []string{"sk", "rk"} {
		for _, mode := range []string{"live", "test", "prod"} {
			out = append(out, vsShape{"stripe-" + kind + "-" + mode, vsPrefixed(kind+"_"+mode+"_", vsAlnum, 10, 99)})
		}
	}
	for _, p := range []string{"A3TX", "ASIA", "ABIA", "ACCA"} {
		out = append(out, vsShape{"aws-" + p, vsPrefixed(p, vsBase32, 16, 16)})
	}
	return append(out,
		vsShape{"stripe-webhook", vsPrefixed("whsec_", vsAlnum, 16, 64)},
		vsShape{"aws-AKIA", vsPrefixed("AKIA", vsUpper, 16, 16)},
		vsShape{"gitlab", vsPrefixed("glpat-", vsURL, 20, 40)},
		vsShape{"huggingface", vsPrefixed("hf_", vsAlpha, 34, 34)},
		vsShape{"groq", vsPrefixed("gsk_", vsAlnum, 52, 52)},
		vsShape{"sendgrid", func(r *rand.Rand) (string, string) {
			a, b := vsRun(r, vsURL, 16, 32), vsRun(r, vsURL, 16, 64)
			return "SG." + a + "." + b, b
		}},
		vsShape{"telegram", func(r *rand.Rand) (string, string) {
			body := vsRun(r, vsURL, 33, 33)
			return vsRun(r, "0123456789", 8, 10) + ":AA" + body, body
		}},
	)
}

var vsContexts = []string{
	"%s",
	"KEY=%s",
	`{"value": "%s"}`,
	"https://example.com/cb?x=%s&y=1",
	"I pasted %s into the chat yesterday.",
}

func vsAssertGone(t *testing.T, name, in, body string, wantOne bool) {
	t.Helper()
	out, hits := Scrub(in)
	if hits < 1 || (wantOne && hits != 1) {
		t.Fatalf("%s: hits = %d for %q -> %q", name, hits, in, out)
	}
	for i := 0; i+8 <= len(body); i++ {
		if strings.Contains(out, body[i:i+8]) {
			t.Fatalf("%s: %q of the body survives: %q -> %q", name, body[i:i+8], in, out)
		}
	}
}

func TestScrubVendorShapes(t *testing.T) {
	for _, s := range vsShapes() {
		t.Run(s.name, func(t *testing.T) {
			r := rand.New(rand.NewSource(71))
			tok, body := s.gen(r)
			vsAssertGone(t, s.name, tok, body, true)
			vsAssertGone(t, s.name, "the value "+tok+" is mine", body, true)
		})
	}
	t.Run("akia-with-0189", func(t *testing.T) {
		body := "0189" + strings.Repeat("Q", 12)
		vsAssertGone(t, "akia", "AKIA"+body, body, true)
	})
}

func TestScrubVendorShapesGenerated(t *testing.T) {
	for _, s := range vsShapes() {
		t.Run(s.name, func(t *testing.T) {
			r := rand.New(rand.NewSource(7))
			for i := 0; i < 100; i++ {
				tok, body := s.gen(r)
				for _, c := range vsContexts {
					vsAssertGone(t, s.name, fmt.Sprintf(c, tok), body, false)
				}
			}
		})
	}
}

func TestScrubVendorNoFalsePositives(t *testing.T) {
	inputs := []string{
		"mkdir -p build/out", "ssh -p 22 host", "--token-file x", "docker login --password-stdin",
		"cp -p a b", "skill_test_runner", "ASIAN", "glpat-short", "SG.foo.bar", "12345:6789",
		"hf_hub_download",
	}
	for _, f := range benignFillers {
		for _, c := range vsContexts {
			// "KEY=" is itself a credential assignment in the existing scanner.
			if c != "KEY=%s" {
				inputs = append(inputs, fmt.Sprintf(c, f))
			}
		}
	}
	for _, in := range inputs {
		if out, hits := Scrub(in); hits != 0 {
			t.Errorf("hits = %d for %q -> %q", hits, in, out)
		}
	}
}
