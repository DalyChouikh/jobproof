package career

import (
	"testing"
	"time"
)

var now = time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)

func TestFindDates(t *testing.T) {
	for line, want := range map[string]dated{
		"Backend Engineering Intern June 2026 – August 2026":    {"2026-06", "2026-08", "Backend Engineering Intern"},
		"Queue Watcher | Go, Redis, Docker Jan. 2026 – Present": {"2026-01", Now, "Queue Watcher | Go, Redis, Docker"},
		"Stagiaire, Société Inventée 06/2026 – 08/2026":         {"2026-06", "2026-08", "Stagiaire, Société Inventée"},
		"Dummy Works (2023 - 2026)":                             {"2023", "2026", "Dummy Works"},
		"Werkstudent, Muster GmbH, 04/2025 – heute":             {"2025-04", Now, "Werkstudent, Muster GmbH"},
		"Sep – Dec 2024 Teaching assistant":                     {"2024-09", "2024-12", "Teaching assistant"},
		"Nov - Jan 2025":                                        {"2024-11", "2025-01", ""},
		"Intern 07/25 - 09/25":                                  {"2025-07", "2025-09", "Intern"},
		"2022-09 to 2024-06 Lycée":                              {"2022-09", "2024-06", "Lycée"},
		"septembre 2022 à juin 2025, Licence":                   {"2022-09", "2025-06", "Licence"},
		"Freelance developer since March 2025":                  {"2025-03", Now, "Freelance developer"},
		"BSc Computer Science, expected June 2027":              {"", "2027-06", "BSc Computer Science"},
		"AWS Cloud Practitioner, 2025":                          {"2025", "2025", "AWS Cloud Practitioner"},
		"Résumeur d'articles 2026":                              {"2026", "2026", "Résumeur d'articles"},
		"Practitioner (May 2024)":                               {"2024-05", "2024-05", "Practitioner"},
	} {
		got, ok := findDates(line)
		if !ok || got != want {
			t.Errorf("%q: %+v %v, want %+v", line, got, ok, want)
		}
	}
	for _, line := range []string{"Served 2,000 requests per minute", "Reduced the build from 14 to 5 minutes", "+216 00 000 000", "Won 2024 awards for design", "ISO 9001-2015 audits done", "June 2026 – May 2025", "Sep – Dec", "Room 12/2 to 14"} {
		if got, ok := findDates(line); ok {
			t.Errorf("%q isn't a date: %+v", line, got)
		}
	}
}

func TestMonths(t *testing.T) {
	job := func(from, to Date) Entry { return Entry{Kind: Job, From: from, To: to} }
	for _, x := range []struct {
		entries     []Entry
		least, most int
	}{
		{nil, 0, 0},
		{[]Entry{job("2026-06", "2026-08")}, 3, 3},
		{[]Entry{job("2026-06", "2026-08"), job("2026-07", "2026-09")}, 4, 4},
		{[]Entry{job("2026-10", Now)}, 3, 3},
		{[]Entry{job("2023", "2024")}, 2, 24},
		{[]Entry{job("2024", "2024")}, 0, 12},
		{[]Entry{job("2027-02", "2027-04")}, 0, 0},
		{[]Entry{{Kind: Project, From: "2020-01", To: Now}, {Kind: Job}}, 0, 0},
	} {
		if least, most := Months(x.entries, now); least != x.least || most != x.most {
			t.Errorf("%+v: %d to %d months, want %d to %d", x.entries, least, most, x.least, x.most)
		}
	}
}
