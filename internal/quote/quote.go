// Package quote tells whether words are really in a text.
package quote

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// In ignores what copying changes, such as line breaks and the kind of dash.
func In(text, words string) bool {
	words = Plain(words)
	return words != "" && strings.Contains(Plain(text), words)
}

// Names is stricter than In: "Java" isn't in "JavaScript", nor "C" in "C++".
func Names(text, words string) bool {
	text, words = Plain(text), Plain(words)
	for from := 0; words != ""; {
		i := strings.Index(text[from:], words)
		if i < 0 {
			return false
		}
		start, end := from+i, from+i+len(words)
		before, _ := utf8.DecodeLastRuneInString(text[:start])
		after, _ := utf8.DecodeRuneInString(text[end:])
		if !partOfWord(before) && !partOfWord(after) && after != '+' && after != '#' {
			return true
		}
		from = end
	}
	return false
}

func partOfWord(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

// Plain makes two copies of the same words equal: case, spaces, quote marks and
// dashes don't count.
func Plain(s string) string {
	var b strings.Builder
	gap := false
	for _, r := range strings.ToLower(s) {
		switch {
		case unicode.IsSpace(r) || r == '\u200b' || r == '*' || r == '_':
			gap = true
			continue
		case r == '’' || r == '‘' || r == '`' || r == '´':
			r = '\''
		case r == '“' || r == '”' || r == '„' || r == '«' || r == '»':
			r = '"'
		case r == '–' || r == '—' || r == '‑' || r == '−':
			r = '-'
		}
		if gap && b.Len() > 0 {
			b.WriteByte(' ')
		}
		gap = false
		b.WriteRune(r)
	}
	return strings.Trim(b.String(), " .…\"")
}
