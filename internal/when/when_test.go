package when

import (
	"slices"
	"testing"
)

func TestDatesInFields(t *testing.T) {
	for in, want := range map[string][]string{
		"2026-12-11":                {"2026-12-11"},
		"2026-12-11T10:59:32-05:00": {"2026-12-11"},
		"2027-01-31T00:00":          {"2027-01-31"},
		"2026-12-11 10:59:32":       {"2026-12-11"},
		"2026-13-41T00:00":          nil,
		"ref 2026-12-1123":          nil,
	} {
		if got := Dates(in); !slices.Equal(got, want) {
			t.Errorf("%q: %q", in, got)
		}
	}
}
