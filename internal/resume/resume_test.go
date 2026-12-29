package resume

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DalyChouikh/jobproof/internal/career"
	"github.com/DalyChouikh/jobproof/internal/document"
	"github.com/DalyChouikh/jobproof/internal/link"
	"github.com/DalyChouikh/jobproof/internal/paper"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/quote"
	"github.com/DalyChouikh/jobproof/internal/score"
)

var now = time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)

func person() *profile.Profile {
	return &profile.Profile{
		Study: &profile.Study{School: "INSAT Tunis", Country: "TN", Until: "2027"}, Contact: profile.Contact{Name: "Sami Ben Ali", Reach: "sami@example.com · Tunis"},
		Links:     []string{"https://www.example.com/sami/"},
		Languages: []profile.Language{{Name: "French", Level: "C1"}, {Name: "Arabic", Level: "native"}},
		Skills:    []string{"Go", "PostgreSQL", "Docker", "Redis"},
		Career: []career.Entry{
			{Kind: career.Job, Title: "Backend intern, Contoso", From: "2026-06", To: "2026-08", Lines: []string{"Built an API in Go for 12 warehouses & 3 shops", "Moved the reports from MySQL to PostgreSQL"}},
			{Kind: career.Job, Title: "Tutor, INSAT", From: "2026-09", To: career.Now, Lines: []string{"Taught 20 students how to write C"}},
			{Kind: career.Project, Title: "Bus times for Tunis | Go, Redis", From: "2025-10", Lines: []string{"Shows when the next bus comes at 300 stops"}},
			{Kind: career.Project, Title: "Chess clock", From: "2025-05", Lines: []string{"Counts the time of two players"}},
			{Kind: career.Project, Title: "Weather map", From: "2025-03", Lines: []string{"Shows the rain of the last hour"}},
			{Kind: career.Project, Title: "Recipe list", From: "2024-03", Lines: []string{"Keeps the recipes of my family"}},
			{Kind: career.Education, Title: "Software engineering, INSAT", From: "2022", To: career.Now},
		},
	}
}

var met = score.Score{Met: []score.Met{{Skill: "Redis", In: []string{"Bus times for Tunis"}}, {Skill: "Go", In: []string{"Bus times for Tunis", "Backend intern, Contoso"}}, {Skill: "Docker"}, {Skill: "C", Plus: true, In: []string{"Tutor, INSAT"}}}}

func TestAResumeIsOnlyNeededWhenTheUsersOwnLeavesSomethingOut(t *testing.T) {
	for _, x := range []struct {
		sent, text, why string
		needed          bool
		absent          []string
	}{
		{"", "", "You have no resume file yet.", true, nil},
		{"backend.pdf", "I use Go, Redis, Docker and C every day in the shell.", "backend.pdf already says everything you have that the ad names.", false, nil},
		{"backend.pdf", "I use Go, Redis and Docker.", "backend.pdf has everything that the ad needs from you. It only leaves out C, which is a plus.", false, []string{"C"}},
		{"ai.pdf", "I use Python, Go and C.", "ai.pdf doesn't say Redis or Docker. You have it and the ad names it.", true, []string{"Redis", "Docker"}},
	} {
		n := Look(met, x.sent, x.text)
		if n.Needed != x.needed || n.Why != x.why || !slices.Equal(n.Absent, x.absent) {
			t.Errorf("%q: %+v", x.text, n)
		}
	}
}

func plan(p *profile.Profile) *Plan {
	return &Plan{Profile: p, Score: met, Title: "Backend intern", Ad: "You know Redis and Go.", Now: now}
}

func TestTheSuggestionPutsWhatFitsFirst(t *testing.T) {
	c := plan(person()).Suggest()
	if !slices.Equal(c.Skills, []string{"Docker", "Go", "Redis", "C", "PostgreSQL"}) {
		t.Errorf("skills: %v", c.Skills)
	}
	if want := []string{"Backend intern, Contoso", "Tutor, INSAT", "Software engineering, INSAT", "Bus times for Tunis", "Chess clock", "Weather map"}; !slices.Equal(c.Entries, want) {
		t.Errorf("entries: %q", c.Entries)
	}
}

func shown(page *paper.Page) string {
	marks := map[paper.Style]string{paper.Heading: "# ", paper.Entry: "## ", paper.Bullet: "- ", paper.Detail: "  "}
	var out []string
	for _, l := range page.Lines {
		text := marks[l.Style] + strings.TrimSpace(l.Lead+" "+l.Text)
		for _, x := range l.Links {
			if strings.Contains(l.Text, x.Words) {
				text += " <" + x.Words + ">"
			}
		}
		out = append(out, text)
	}
	return strings.Join(out, "\n")
}

func made(t *testing.T, p *Plan, c Choice) *Draft {
	t.Helper()
	d, err := p.Make(c)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func readBack(t *testing.T, page *paper.Page) career.Found {
	t.Helper()
	word, err := page.Word()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "r.docx")
	if err := os.WriteFile(path, word, 0o600); err != nil {
		t.Fatal(err)
	}
	d, err := document.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range page.Lines {
		if l.Style != paper.Contact && !quote.In(d.Text, l.Text) {
			t.Errorf("the Word file lost %q", l.Text)
		}
	}
	return career.Read("r.docx", d.Text, d.Links, now)
}

func TestWithoutAFileTheProfileIsEnough(t *testing.T) {
	p := plan(person())
	d := made(t, p, p.Suggest())
	want := `Sami Ben Ali
sami@example.com · Tunis
example.com/sami <example.com/sami>
# Education
## Software engineering, INSAT
  2022 – Present
# Experience
## Tutor, INSAT
  Sep 2026 – Present
- Taught 20 students how to write C
## Backend intern, Contoso
  Jun 2026 – Aug 2026
- Built an API in Go for 12 warehouses & 3 shops
- Moved the reports from MySQL to PostgreSQL
# Projects
## Bus times for Tunis
  Go, Redis · Oct 2025
- Shows when the next bus comes at 300 stops
## Chess clock
  May 2025
- Counts the time of two players
## Weather map
  Mar 2025
- Shows the rain of the last hour
# Skills
Docker, Go, Redis, C, PostgreSQL
# Languages
French (C1), Arabic (native)`
	if got := shown(d.Page()); got != want || d.Language != "English" {
		t.Errorf("%s, got\n%s", d.Language, got)
	}
	back := readBack(t, d.Page())
	if len(back.Entries) != 6 || len(back.Languages) != 2 || !slices.Equal(back.Links, []string{"https://www.example.com/sami"}) {
		t.Errorf("jobproof can't read its own resume: %+v", back)
	}
}

const ownResume = `Sami Ben Ali
Backend Developer (Go) - Final-Year Intern, from March 2027
Tunis, Tunisia · Happy to move · sami@example.com
github.com/sami-example | Portfolio
Summary
Backend developer with two internships.
Technical skills
- Languages: Python, TypeScript (Node.js, Deno), Go
- Data: MySQL, Redis (streams, pub/sub)
Professional experience
Backend Intern - Contoso
Tunis, Tunisia · Jun 2026 - Aug 2026
- Built an API in Go for 12 warehouses
- Wrote 40 tests
Projects
Queue Watcher - finds stuck jobs
Go, Redis · 2025
- Used by two teams
Education
Engineering diploma in Computer Networks
Example School · 2024 - 2027 (expected)
- The internship is mandatory: 4-6 months
Certifications
- Tailspin Certified Developer (Credly badge)
Leadership and community
Student Club - Member
Tunis · Jan 2023 - Present
- Ran 4 workshops
Languages
Arabic: native · French: C1`

const otherResume = `Sami Ben Ali
Skills
- Testing: Vitest, Playwright
- Languages: Rust
Projects
Bus Times - shows the next bus
Rust, Playwright · 2024
- Reads open data
Chess clock
2023
- Counts the time of two players`

// fromFiles is a person whose profile was read from two resumes.
func fromFiles() *Plan {
	lines := strings.Split(ownResume, "\n")
	line := func(words string) int {
		return slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, words) })
	}
	first := career.Read("own.pdf", ownResume, []link.Link{
		{Words: "Portfolio", URL: "https://portfolio.example/sami", Line: line("Portfolio")},
		{Words: "Queue Watcher", URL: "https://github.com/sami-example/queue", Line: line("Queue Watcher")},
		{Words: "Tailspin Certified Developer (Credly badge)", URL: "https://badges.example/1", Line: line("Tailspin")},
	}, now)
	second := career.Read("other.pdf", otherResume, nil, now)
	return &Plan{
		Profile: &profile.Profile{
			Contact: profile.Contact{Name: "Sami Ben Ali", Reach: strings.Join(first.Sheet.Reach, " · ")}, Links: append(first.Links, "https://sami.example.com"),
			Study:     &profile.Study{School: "Example School", Country: "TN", Until: "2027"},
			Languages: []profile.Language{{Name: "Arabic", Level: "native"}, {Name: "French", Level: "C1"}},
			Career:    career.Merge(first.Entries, second.Entries), Skills: slices.Concat(first.Skills, second.Skills),
		},
		File: "own.pdf", Sheet: first.Sheet, Others: []career.Sheet{second.Sheet},
		Score: score.Score{Met: []score.Met{{Skill: "Redis"}, {Skill: "Playwright"}}},
		Title: "Backend Developer (Go)", Ad: "You know Redis and Playwright. You write services in Go.", Now: now,
	}
}

func TestANewResumeKeepsTheStructureOfTheClosestOne(t *testing.T) {
	p := fromFiles()
	page := made(t, p, p.Suggest()).Page()
	want := `Sami Ben Ali
Backend Developer (Go) - Final-Year Intern, from March 2027
Tunis, Tunisia · Happy to move · sami@example.com
github.com/sami-example · Portfolio · sami.example.com <github.com/sami-example> <Portfolio> <sami.example.com>
# Summary
Backend developer with two internships.
# Technical skills
Languages: Go, Python, TypeScript (Node.js, Deno)
Data: Redis (streams, pub/sub), MySQL
Testing: Playwright
# Professional experience
## Backend Intern - Contoso
  Tunis, Tunisia · Jun 2026 – Aug 2026
- Built an API in Go for 12 warehouses
- Wrote 40 tests
# Projects
## Queue Watcher - finds stuck jobs
  Go, Redis · GitHub · 2025 <GitHub>
- Used by two teams
## Bus Times - shows the next bus
  Rust, Playwright · 2024
- Reads open data
## Chess clock
  2023
- Counts the time of two players
# Education
## Engineering diploma in Computer Networks
  Example School · 2024 – 2027 (expected)
- The internship is mandatory: 4-6 months
# Certifications
- Tailspin Certified Developer (Credly badge) <Credly badge>
# Leadership and community
## Student Club - Member
  Tunis · Jan 2023 – Present
- Ran 4 workshops
# Languages
Arabic: native · French: C1`
	if got := shown(page); got != want {
		t.Errorf("got\n%s", got)
	}

	back := readBack(t, page)
	if len(back.Unsplit) > 0 || !slices.Equal(back.Links, []string{"https://github.com/sami-example", "https://portfolio.example/sami", "https://sami.example.com"}) {
		t.Errorf("unsplit %v, links %q", back.Unsplit, back.Links)
	}
	if back.Sheet.Headline != p.Sheet.Headline || back.Sheet.Summary != p.Sheet.Summary || !slices.Equal(back.Sheet.Reach, p.Sheet.Reach) {
		t.Errorf("the top changed: %+v", back.Sheet)
	}
	for _, e := range p.Profile.Career {
		i := slices.IndexFunc(back.Entries, e.Same)
		if i < 0 || !slices.Equal(back.Entries[i].Lines, e.Lines) || len(back.Entries[i].Links) != len(e.Links) {
			t.Errorf("%q didn't survive: %+v", e.Title, back.Entries)
		}
	}
	if n := len(back.Sheet.Sections[0].Groups); n != 3 {
		t.Errorf("%d groups of skills: %+v", n, back.Sheet.Sections[0].Groups)
	}
}

func TestTheUserPicksWhatGoesIn(t *testing.T) {
	p := fromFiles()
	c := p.Suggest()
	c.Entries, c.Skills = []string{"Backend Intern - Contoso · Tunis, Tunisia", "Chess clock"}, []string{"Go", "Rust", "Docker"}
	c.Headline, c.Summary = "", ""
	if _, err := p.Make(c); err == nil {
		t.Error("Docker isn't theirs")
	}
	c.Skills = []string{"Go", "Rust"}
	got := shown(made(t, p, c).Page())
	for _, not := range []string{"Summary", "Backend Developer (Go)", "Queue", "Python", "Education", "Tailspin", "Data:"} {
		if strings.Contains(got, not) {
			t.Errorf("%q is still there:\n%s", not, got)
		}
	}
	if !strings.Contains(got, "Languages: Go, Rust") {
		t.Errorf("got\n%s", got)
	}
}

func TestAShorterResumeLosesWhatFitsLeast(t *testing.T) {
	p := fromFiles()
	d := made(t, p, p.Suggest())
	whole := d.Size()
	if !d.Fit(whole-0.08) || !strings.Contains(shown(d.Page()), "Built an API in Go") {
		t.Errorf("got\n%s", shown(d.Page()))
	}
	if got := shown(d.Page()); strings.Contains(got, "Ran 4 workshops") {
		t.Errorf("what proves nothing should go first:\n%s", got)
	}
	for i, at := range d.out {
		if at.line != noLine && d.isOut(spot{at.section, at.item, noLine}) {
			continue
		}
		more := *d
		if more.out = slices.Delete(slices.Clone(d.out), i, i+1); more.Size() <= whole-0.08 {
			t.Errorf("%+v still has room", at)
		}
	}
	if d.Fit(0.1) {
		t.Error("nothing fits on a tenth of a page")
	}
	got := shown(d.Page())
	for _, stays := range []string{"Backend Intern", "Built an API in Go", "Engineering diploma", "mandatory", "Tailspin", "Languages"} {
		if !strings.Contains(got, stays) {
			t.Errorf("%q has to stay:\n%s", stays, got)
		}
	}
	if entries, _, lines := d.LeftOut(); !slices.Contains(entries, "Chess clock") || lines == 0 {
		t.Errorf("left out: %q and %d lines", entries, lines)
	}
}

func TestHeadingsTakeTheLanguageOfTheLines(t *testing.T) {
	p := person()
	p.Career = []career.Entry{{Kind: career.Job, Title: "Stage backend, Contoso", From: "2026-06", To: career.Now, Lines: []string{"J'ai écrit une API pour les entrepôts de la société", "Migration des rapports vers PostgreSQL avec une équipe de trois personnes"}}}
	d := made(t, plan(p), Choice{Entries: []string{"Stage backend, Contoso"}, Skills: []string{"Go"}})
	got := shown(d.Page())
	for _, want := range []string{"# Expérience\n", "06/2026 – aujourd'hui\n", "\nfrançais (C1), arabe (langue maternelle)"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
	if d.Language != "French" {
		t.Error(d.Language)
	}
}

func TestNothingFromOutsideTheProfileGoesIn(t *testing.T) {
	p := person()
	for _, c := range []Choice{{Entries: []string{"CTO, Acme"}}, {Entries: []string{"Chess clock"}, Skills: []string{"Kubernetes"}}, {Skills: []string{"Go"}}, {Entries: []string{"Chess clock"}, Pages: 3}} {
		if _, err := plan(p).Make(c); err == nil {
			t.Errorf("made a resume with %+v", c)
		}
	}
	p.Contact = profile.Contact{}
	if _, err := plan(p).Make(plan(p).Suggest()); err == nil {
		t.Error("made a resume without a name")
	}
}
