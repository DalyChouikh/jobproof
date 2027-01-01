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

// Span is where words stand in a text, in bytes. It's empty when they aren't there.
type Span struct{ Start, End int }

// Find looks for each of the words, the way In does.
func Find(text string, all ...string) []Span {
	var at []int
	page := plain(text, &at)
	out := make([]Span, len(all))
	for i, words := range all {
		q := Plain(words)
		start := strings.Index(page, q)
		if q == "" || start < 0 {
			continue
		}
		last := at[start+len(q)-1]
		_, size := utf8.DecodeRuneInString(text[last:])
		out[i] = Span{at[start], last + size}
		if strings.HasPrefix(text[last+size:], ".") && strings.HasSuffix(strings.TrimSpace(words), ".") {
			out[i].End++
		}
	}
	return out
}

// Plain makes two copies of the same words equal: case, spaces, quote marks and
// dashes don't count.
func Plain(s string) string { return strings.Trim(plain(s, nil), ignored) }

const ignored = " .…\""

// plain notes in at, when it isn't nil, where each byte of the result came from.
func plain(s string, at *[]int) string {
	var b strings.Builder
	b.Grow(len(s))
	gap := false
	for i, r := range s {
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
		before := b.Len()
		if gap && before > 0 {
			b.WriteByte(' ')
		}
		gap = false
		b.WriteRune(unicode.ToLower(r))
		if at != nil {
			for range b.Len() - before {
				*at = append(*at, i)
			}
		}
	}
	return b.String()
}
