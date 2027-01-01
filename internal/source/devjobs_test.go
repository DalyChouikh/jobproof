package source

import "testing"

func TestKeepsTheWordsAndNotTheirMarks(t *testing.T) {
	for in, want := range map[string]string{
		"### Your mission":                   "Your mission",
		"Write **services** in __Go__":       "Write services in Go",
		"_“We build buses … join us!”_":      "“We build buses … join us!”",
		"(_m/w/d_), _all_ _people_.":         "(m/w/d), all people.",
		"Ask for user_id, or Mitarbeiter_in": "Ask for user_id, or Mitarbeiter_in",
		"See [the team](https://x/_a_/b)":    "See the team",
	} {
		if got := markdown(in); got != want {
			t.Errorf("%q became %q, want %q", in, got, want)
		}
	}
}
