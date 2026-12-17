package provider

import (
	"net/http"
	"net/url"
	"strings"
)

// newHTTPClient returns a client that never follows redirects: a 3xx
// response surfaces as an ordinary non-2xx error instead of being
// followed (which could leak the API key to another host).
func newHTTPClient() *http.Client {
	return &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// redactKey replaces every occurrence of key (and of its URL-escaped
// form, when different) in s with [REDACTED]. An empty key is a no-op.
func redactKey(s, key string) string {
	if key == "" {
		return s
	}
	if q := url.QueryEscape(key); q != key {
		s = strings.ReplaceAll(s, q, "[REDACTED]")
	}
	return strings.ReplaceAll(s, key, "[REDACTED]")
}
