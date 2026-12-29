package career

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/DalyChouikh/jobproof/internal/link"
)

const wholeResume = `Sami Ben Ali
Backend Developer (Go) - Final-Year Intern, from March 2027
Tunis, Tunisia · Happy to move · sami@example.com · +216 20 000 000
linkedin.com/in/sami-example | github.com/sami-example | sami.example.com | Portfolio
Summary
Backend developer with three internships in teams that ship every week. Built an API in Go
for 12 warehouses, and the tests that go with it.
Technical skills
- Languages: Go, TypeScript (Node.js, Deno), SQL
- Backend: PostgreSQL, Redis (streams, pub/sub), Docker (multi-stage builds, compose), message
queues, Kafka
- Practices: Agile, Code review
Professional experience
Backend Intern - Contoso
Tunis, Tunisia · Jun 2026 - Sep 2026
- Built an API in Go for 12 warehouses, which replaced a spreadsheet that five people had to
update by hand
- Wrote 40 tests
Freelance Developer - Fabrikam
Remote · Oct 2023 - Present
- Keeps a booking page alive for 3 shops
Projects
Queue Watcher - finds jobs that are stuck in a queue
Go, Redis, Docker · 2025
- Used by two teams
Bus Times - shows the next bus at 300 stops
TypeScript, React
- Reads open data
Education
Engineering Degree in Computer Networks (five-year degree, Master of
Engineering level)
Example School of Computing (ESC), Example University · 2024 - 2027
(expected)
- Coursework: databases, statistics, compilers, networks, operating systems, security, and
statistics
Bachelor of Applied Mathematics
Example School of Computing (ESC), Example University · 2021 - 2024
Certifications
- Tailspin Certified Developer, Associate (Credly badge)
- Northwind Data Fundamentals (Credly badge)
Leadership and community
Student Club - Member
Tunis · Jan 2023 - Present
- Ran 4 workshops for 60 students
Languages
Arabic: native · English: B2 (TOEIC 850) · French: B1`

func lineOf(t *testing.T, text, words string) int {
	t.Helper()
	i := slices.IndexFunc(strings.Split(text, "\n"), func(l string) bool { return strings.Contains(l, words) })
	if i < 0 {
		t.Fatalf("no %q", words)
	}
	return i
}

func resumeLinks(t *testing.T) []link.Link {
	var out []link.Link
	for _, x := range [][2]string{
		{"sami@example.com", "mailto:sami@example.com"}, {"github.com/sami-example", "https://github.com/sami-example"},
		{"Portfolio", "https://portfolio.example/sami"},
		{"Tailspin Certified Developer, Associate (Credly badge)", "https://badges.example/1"},
		{"Northwind Data Fundamentals (Credly badge)", "https://badges.example/2"},
		{"Queue Watcher", "https://github.com/sami-example/queue-watcher"},
	} {
		out = append(out, link.Link{Words: x[0], URL: x[1], Line: lineOf(t, wholeResume, x[0])})
	}
	return out
}

func TestReadAResumeWithItsStructure(t *testing.T) {
	f := Read("cv.pdf", wholeResume, resumeLinks(t), now)
	want := `job: Backend Intern - Contoso · Tunis, Tunisia [June 2026 to September 2026] Built an API in Go for 12 warehouses, which replaced a spreadsheet that five people had to update by hand / Wrote 40 tests
job: Freelance Developer - Fabrikam · Remote [October 2023 to now] Keeps a booking page alive for 3 shops
project: Queue Watcher - finds jobs that are stuck in a queue · Go, Redis, Docker [2025] Used by two teams
project: Bus Times - shows the next bus at 300 stops · TypeScript, React [] Reads open data
education: Engineering Degree in Computer Networks (five-year degree, Master of Engineering level) · Example School of Computing (ESC), Example University [2024 to 2027] Coursework: databases, statistics, compilers, networks, operating systems, security, and statistics
education: Bachelor of Applied Mathematics · Example School of Computing (ESC), Example University [2021 to 2024] 
certificate: Tailspin Certified Developer, Associate (Credly badge) [] 
certificate: Northwind Data Fundamentals (Credly badge) [] 
other: Student Club - Member · Tunis [January 2023 to now] Ran 4 workshops for 60 students`
	if got := outline(f); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	s := f.Sheet
	if s.Name != "Sami Ben Ali" || s.Headline != "Backend Developer (Go) - Final-Year Intern, from March 2027" {
		t.Errorf("name %q, headline %q", s.Name, s.Headline)
	}
	if want := []string{"Tunis, Tunisia", "Happy to move", "sami@example.com", "+216 20 000 000"}; !slices.Equal(s.Reach, want) {
		t.Errorf("reach: %q", s.Reach)
	}
	if want := []string{"https://linkedin.com/in/sami-example", "https://github.com/sami-example", "https://sami.example.com", "https://portfolio.example/sami"}; !slices.Equal(f.Links, want) {
		t.Errorf("links: %q", f.Links)
	}
	if want := "Backend developer with three internships in teams that ship every week. Built an API in Go for 12 warehouses, and the tests that go with it."; s.Summary != want {
		t.Errorf("summary: %q", s.Summary)
	}
	var headings []string
	for _, x := range s.Sections {
		headings = append(headings, fmt.Sprintf("%s %s", x.Kind, x.Heading))
	}
	if want := []string{"skills Technical skills", "job Professional experience", "project Projects", "education Education", "certificate Certifications", "other Leadership and community", "languages Languages"}; !slices.Equal(headings, want) {
		t.Errorf("headings: %q", headings)
	}
	if want := []Group{
		{"Languages", []string{"Go", "TypeScript (Node.js, Deno)", "SQL"}},
		{"Backend", []string{"PostgreSQL", "Redis (streams, pub/sub)", "Docker (multi-stage builds, compose)", "message queues", "Kafka"}},
		{"Practices", []string{"Agile", "Code review"}},
	}; !reflect.DeepEqual(s.Sections[0].Groups, want) {
		t.Errorf("groups: %+v", s.Sections[0].Groups)
	}
	if f.Degree != "master" || f.Study.Until != "2027" || len(f.Unsplit) > 0 || spoken(f) != "Arabic native, English B2, French B1" {
		t.Errorf("degree %q, study %+v, unsplit %v, languages %s", f.Degree, f.Study, f.Unsplit, spoken(f))
	}
}

func TestALinkStaysWithItsEntry(t *testing.T) {
	var got []string
	for _, e := range Read("cv.pdf", wholeResume, resumeLinks(t), now).Entries {
		for _, l := range e.Links {
			got = append(got, e.Name()+" > "+l.URL)
		}
	}
	want := []string{
		"Queue Watcher - finds jobs that are stuck in a queue > https://github.com/sami-example/queue-watcher",
		"Tailspin Certified Developer, Associate (Credly badge) > https://badges.example/1",
		"Northwind Data Fundamentals (Credly badge) > https://badges.example/2",
	}
	if !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
}

func TestTheTopOfAResume(t *testing.T) {
	for name, x := range map[string]struct{ text, want string }{
		"private details stay out": {
			"LINA EXAMPLE\nBorn 12.03.2003 in Tunis | Nationality: Tunisian | Single\n12 rue de Marseille, 1000 Tunis\nTel: +216 20 000 000, Email: lina@example.com\nExperience",
			`"LINA EXAMPLE" "" [Tunis +216 20 000 000 lina@example.com] ""`,
		},
		"all in one line": {
			"Lina Example | Tunis | lina@example.com | https://lina.example.com/\nExperience",
			`"Lina Example" "" [Tunis lina@example.com] "https://lina.example.com"`,
		},
		"a contact section at the side": {
			"Lina Example\nData Engineer\nContact\nParis, France\n0601020304\nlina@example.com\nlinkedin.com/in/lina-example\nExperience",
			`"Lina Example" "Data Engineer" [Paris, France 0601020304 lina@example.com] "https://linkedin.com/in/lina-example"`,
		},
		"a summary without a heading": {
			"Lina Example\nData Engineer\nI clean data for a hospital. I like boring pipelines.\nlina@example.com\nExperience",
			`"Lina Example" "Data Engineer" [lina@example.com] "" I clean data for a hospital. I like boring pipelines.`,
		},
		"tools in the headline aren't sites": {
			"Lina Example\nWeb Developer (Vue · Nuxt · Deno) - Intern, from May 2027\nTunis · lina@example.com\nExperience",
			`"Lina Example" "Web Developer (Vue · Nuxt · Deno) - Intern, from May 2027" [Tunis lina@example.com] ""`,
		},
		"no name": {"Curriculum vitae 2026\nlina@example.com\nExperience", `"" "" [lina@example.com] ""`},
	} {
		f := Read("cv.txt", x.text, nil, now)
		s := f.Sheet
		if got := strings.TrimSpace(fmt.Sprintf("%q %q %v %q %s", s.Name, s.Headline, s.Reach, strings.Join(f.Links, " "), s.Summary)); got != x.want {
			t.Errorf("%s: got\n%s\nwant\n%s", name, got, x.want)
		}
	}
}

func TestTheSameEntryInTwoResumes(t *testing.T) {
	a := Entry{Kind: Job, Title: "Backend Intern - Contoso · Tunis, Tunisia", From: "2026-07", To: "2026-08"}
	for title, same := range map[string]bool{"Backend Intern - Contoso · Tunis": true, "backend intern - contoso · Tunis, Tunisia": true, "Backend Intern - Fabrikam · Tunis": false} {
		if b := (Entry{Kind: Job, Title: title, From: a.From, To: a.To}); a.Same(b) != same {
			t.Errorf("%q: %v", title, !same)
		}
	}
	x, y := Entry{Kind: Job, Title: "Intern · Contoso", From: "2025", To: "2025"}, Entry{Kind: Job, Title: "Intern · Fabrikam", From: "2025", To: "2025"}
	if x.Same(y) {
		t.Error("two companies became one")
	}
}
