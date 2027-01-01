// Package sentence makes an error readable for people.
package sentence

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Of begins with a capital letter and ends with a full stop.
func Of(s string) string {
	s = strings.TrimSpace(s)
	if s != "" && !strings.ContainsAny(s[len(s)-1:], `.?!"`) {
		s += "."
	}
	return Capital(s)
}

func Capital(s string) string {
	first, size := utf8.DecodeRuneInString(s)
	if size == 0 {
		return s
	}
	return string(unicode.ToUpper(first)) + s[size:]
}
