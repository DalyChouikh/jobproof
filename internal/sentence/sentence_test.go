package sentence

import "testing"

func TestOf(t *testing.T) {
	for s, want := range map[string]string{"": "", "  ": "", "a link": "A link.", "Is it?": "Is it?", "über alles": "Über alles.", `run "jobproof setup"`: `Run "jobproof setup"`} {
		if got := Of(s); got != want {
			t.Errorf("%q: %q, want %q", s, got, want)
		}
	}
}
