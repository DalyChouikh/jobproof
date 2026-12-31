package posting

import (
	"slices"
	"strings"
	"testing"
)

func TestTidy(t *testing.T) {
	for in, want := range map[string]string{
		"Fluent\x1b[2J German\x07 is  a must.":                                                       "Fluent[2J German is a must.",
		"One\r\n\r\n\r\nTwo\tthree\u00a0 four ":                                                      "One\n\nTwo three four",
		"Our team [data:image/png;base64," + strings.Repeat("iVBORw0KGgo", 30000) + "] is in Berlin": "Our team is in Berlin",
		"Français, für dich – 日本":                                                                    "Français, für dich – 日本",
	} {
		if got := Tidy(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

func TestGermanAbbreviationsDoNotEndASentence(t *testing.T) {
	got := Sentences("Studium (z. B. Informatik o. Ä.) und 20 Stunden pro Woche. Erfahrung u. a. Java. We work in C. You like it.")
	want := []string{"Studium (z. B. Informatik o. Ä.) und 20 Stunden pro Woche.", "Erfahrung u. a. Java.", "We work in C.", "You like it."}
	if !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
}

func TestDegreesDoNotEndASentence(t *testing.T) {
	got := Sentences("Currently enrolled in a B.S. or M.S. program. You finish a Ph.D. We like that.")
	if len(got) != 3 || got[0] != "Currently enrolled in a B.S. or M.S. program." || got[2] != "We like that." {
		t.Errorf("%q", got)
	}
}
