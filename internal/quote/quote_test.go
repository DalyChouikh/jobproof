package quote

import "testing"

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
