package when

import (
	"slices"
	"testing"
	"time"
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

func TestInWords(t *testing.T) {
	for text, want := range map[string]string{
		"2026-12-26":                      "26 Dec 2026",
		"the deadline was 2026-12-05":     "the deadline was 5 Dec 2026",
		"from 2026-01-01 to 2026-02-30":   "from 1 Jan 2026 to 2026-02-30",
		"26 Dec 2026":                     "26 Dec 2026",
		"in 2026-12, or job 2026-12-2634": "in 2026-12, or job 2026-12-2634",
		"":                                "",
	} {
		if got := InWords(text); got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
	if got := Dates("Apply until 26 Dec 2026"); len(got) != 1 || got[0] != "2026-12-26" {
		t.Errorf("what is shown can be read back: %v", got)
	}
}

func TestAge(t *testing.T) {
	now := time.Date(2026, 12, 28, 23, 30, 0, 0, time.UTC)
	for posted, want := range map[string]string{"2026-12-28": "today", "2026-12-27": "yesterday", "2026-12-20": "8 days old", "2026-12-01": "3 weeks old", "2026-09-01": "3 months old", "2023-01-01": "3 years old", "": "", "soon": ""} {
		if got := Age(posted, now); got != want {
			t.Errorf("%s: %q, want %q", posted, got, want)
		}
	}
	if got := Age("2026-12-29", now.Add(-time.Hour)); got != "today" {
		t.Error(got)
	}
}
