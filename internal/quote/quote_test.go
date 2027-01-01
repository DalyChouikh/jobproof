package quote

import (
	"strings"
	"testing"
)

func TestNames(t *testing.T) {
	for _, x := range []struct {
		text, words string
		want        bool
	}{
		{"You know JavaScript.", "Java", false},
		{"You know JavaScript and Java.", "java", true},
		{"You write C++.", "C", false},
		{"You write C++.", "C++", true},
		{"metadata at Meta", "Meta", true},
		{"metadata", "Meta", false},
		{"développeur équipe", "quipe", false},
		{"machine\nlearning", "Machine Learning", true},
		{"anything", "", false},
		{"anything", " . ", false},
	} {
		if got := Names(x.text, x.words); got != x.want {
			t.Errorf("%q in %q: %v", x.words, x.text, got)
		}
	}
}

func TestIn(t *testing.T) {
	if !In("You’re   a **great**\nengineer – really", "you're a great engineer - really") || In("text", "") || In("a text", "other") {
		t.Error("copies of the same words must be equal, and nothing else")
	}
}

func TestFind(t *testing.T) {
	text := "İstanbul office.\n- Fluent  **German** is a must. You’re a team player – really.\nEnglish"
	for _, x := range []struct{ words, want string }{
		{"fluent German is a must", "Fluent  **German** is a must"},
		{"Fluent German is a must.", "Fluent  **German** is a must."},
		{"you're a team player - really", "You’re a team player – really"},
		{"İstanbul office", "İstanbul office"},
		{"english", "English"},
		{"French", ""},
		{"", ""},
	} {
		at := Find(text, "nothing", x.words)[1]
		if got := text[at.Start:at.End]; got != x.want {
			t.Errorf("%q: found %q, want %q", x.words, got, x.want)
		}
	}
}

func BenchmarkPlain(b *testing.B) {
	text := strings.Repeat("You write services in Go with Docker – in a small team that shares what it knows.\n", 60)
	for b.Loop() {
		Plain(text)
	}
}
