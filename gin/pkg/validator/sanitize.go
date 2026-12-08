package validator

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// SanitizeUTF8 ensures s is valid UTF-8 and strips null bytes (\x00), invisible
// format/bidi control runes (unicode.Cf such as U+200B, U+FEFF, U+202E), and
// non-printable control characters (unicode.Cc other than \t, \n, \r).
// Uses a zero-allocation fast path when s contains only printable ASCII or \t/\n/\r.
//
// Params:
//   - s: string raw input text.
//
// Returns:
//   - string: sanitized valid UTF-8 string safe for PostgreSQL and UI/uniqueness checks.
func SanitizeUTF8(s string) string {
	if s == "" {
		return ""
	}

	needsClean := false
	for i := 0; i < len(s); i++ {
		b := s[i]
		if b >= 0x80 || (b < 0x20 && b != '\t' && b != '\n' && b != '\r') || b == 0x7f {
			needsClean = true
			break
		}
	}
	if !needsClean {
		return s
	}

	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "")
	}

	var b strings.Builder
	b.Grow(len(s))
	changed := false

	for _, r := range s {
		if r == 0 || unicode.Is(unicode.Cf, r) || (unicode.IsControl(r) && r != '\t' && r != '\n' && r != '\r') {
			changed = true
			continue
		}
		b.WriteRune(r)
	}

	if !changed {
		return s
	}
	return b.String()
}

// TruncateUTF8 truncates s to at most maxBytes bytes without splitting a multi-byte
// UTF-8 rune, guaranteeing valid UTF-8 output for PostgreSQL varchar columns.
//
// Params:
//   - s: string input text.
//   - maxBytes: int maximum allowed byte length.
//
// Returns:
//   - string: UTF-8 boundary-safe truncated string.
func TruncateUTF8(s string, maxBytes int) string {
	if maxBytes <= 0 || s == "" {
		return ""
	}
	if len(s) <= maxBytes {
		return s
	}

	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}
