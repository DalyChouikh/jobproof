package posting

import "testing"

func TestTidy(t *testing.T) {
	for in, want := range map[string]string{
		"Fluent\x1b[2J German\x07 is  a must.":  "Fluent[2J German is a must.",
		"One\r\n\r\n\r\nTwo\tthree\u00a0 four ": "One\n\nTwo three four",
		"Français, für dich – 日本":               "Français, für dich – 日本",
	} {
		if got := Tidy(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}
