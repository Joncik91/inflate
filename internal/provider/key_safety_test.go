package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const safeKey = "k-12345678"

var keyed = []struct {
	name string
	make func(key, url string) Provider
}{
	{"google", func(k, u string) Provider { return NewGoogle(k, "m", u) }},
	{"anthropic", func(k, u string) Provider { return NewAnthropic(k, "m", u) }},
	{"openai_compat", func(k, u string) Provider { return NewOpenAICompat(k, "m", u) }},
}

func streamErr(t *testing.T, p Provider) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ch, err := p.Stream(ctx, Request{System: "s", User: "u", MaxTokens: 5})
	if err != nil {
		return err.Error()
	}
	for range ch {
	}
	return ""
}

func TestGoogleKeyTravelsInHeaderOnly(t *testing.T) {
	var query, header string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query, header = r.URL.RawQuery, r.Header.Get("X-Goog-Api-Key")
		w.Write([]byte("data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"Hello world\"}]}}]}\n\n"))
	}))
	defer srv.Close()
	if msg := streamErr(t, NewGoogle(safeKey, "m", srv.URL)); msg != "" {
		t.Fatal(msg)
	}
	if strings.Contains(query, "key=") || strings.Contains(query, safeKey) {
		t.Errorf("key in the URL query: %q", query)
	}
	if header != safeKey {
		t.Errorf("X-Goog-Api-Key = %q, want %q", header, safeKey)
	}
}

func TestKeyedProvidersDoNotFollowRedirects(t *testing.T) {
	for _, k := range keyed {
		t.Run(k.name, func(t *testing.T) {
			var hits int
			other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits++ }))
			defer other.Close()
			first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, other.URL+"/x", http.StatusFound)
			}))
			defer first.Close()
			msg := streamErr(t, k.make(safeKey, first.URL))
			if hits != 0 {
				t.Errorf("redirect target got %d requests", hits)
			}
			if !strings.Contains(msg, "302") {
				t.Errorf("error = %q, want it to mention 302", msg)
			}
		})
	}
}

func TestEchoedKeyIsRedacted(t *testing.T) {
	// "k1" covers a redaction that skips short keys.
	for _, key := range []string{safeKey, "k1", "a b+c/d"} {
		for _, k := range keyed {
			t.Run(k.name+"/"+key, func(t *testing.T) {
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					w.WriteHeader(http.StatusUnauthorized)
					w.Write([]byte("bad credential <" + key + ">"))
				}))
				defer srv.Close()
				msg := streamErr(t, k.make(key, srv.URL))
				if strings.Contains(msg, "<"+key+">") || !strings.Contains(msg, "<[REDACTED]>") {
					t.Errorf("error = %q", msg)
				}
			})
		}
	}
}

func TestTransportErrorHasNoKey(t *testing.T) {
	for _, k := range keyed {
		t.Run(k.name, func(t *testing.T) {
			// The key is part of the address too, so any client that prints
			// the URL would show it.
			msg := streamErr(t, k.make(safeKey, "http://127.0.0.1:1/"+safeKey))
			if msg == "" || strings.Contains(msg, safeKey) {
				t.Errorf("error = %q", msg)
			}
		})
	}
}
