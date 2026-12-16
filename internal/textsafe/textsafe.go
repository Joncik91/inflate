// Package textsafe strips control sequences from text before it is shown or typed.
package textsafe

import (
	"strings"
)

// Display sanitises arbitrary text for on-screen display: invalid UTF-8
// bytes become U+FFFD, CRLF becomes LF, and every control rune outside
// \n and \t (C0 except those two, DEL, and the whole C1 range) is removed.
// Display is idempotent.
func Display(s string) string {
	s = strings.ToValidUTF8(s, "\uFFFD")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.Map(func(r rune) rune {
		if r < 0x20 && r != '\n' && r != '\t' {
			return -1
		}
		if r == 0x7F || (r >= 0x80 && r <= 0x9F) {
			return -1
		}
		return r
	}, s)
}

// OneLine flattens text to a single display-safe line: Display first,
// then every \n and \t becomes one space, then surrounding space is
// trimmed. OneLine is idempotent.
func OneLine(s string) string {
	s = Display(s)
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return ' '
		}
		return r
	}, s)
	return strings.TrimSpace(s)
}

