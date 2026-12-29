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

func TestTheSuggestionPutsWhatFitsFirst(t *testing.T) {
	c := Suggest(person(), met)
	if !slices.Equal(c.Skills, []string{"Redis", "Go", "Docker", "C", "PostgreSQL"}) {
		t.Errorf("skills: %v", c.Skills)
	}
	if len(c.Entries) != 6 || c.Entries[0] != "Bus times for Tunis" || !slices.Contains(c.Entries, "Software engineering, INSAT") {
		t.Errorf("entries: %q", c.Entries)
	}
}

func TestEveryLineIsTheUsersOwn(t *testing.T) {
	p := person()
	page, language, err := Page(p, Suggest(p, met))
	if err != nil || language != "English" {
		t.Fatal(language, err)
	}
	var got []string
	for _, l := range page.Lines {
		got = append(got, strings.TrimSpace(l.Text+"  "+l.Right))
	}
	want := []string{
		"Sami Ben Ali", "sami@example.com · Tunis · https://www.example.com/sami/",
		"Education", "Software engineering, INSAT  2022 to present",
		"Experience", "Tutor, INSAT  September 2026 to present", "Taught 20 students how to write C",
		"Backend intern, Contoso  June 2026 to August 2026", "Built an API in Go for 12 warehouses & 3 shops", "Moved the reports from MySQL to PostgreSQL",
		"Projects", "Bus times for Tunis | Go, Redis  October 2025", "Shows when the next bus comes at 300 stops",
		"Chess clock  May 2025", "Counts the time of two players", "Weather map  March 2025", "Shows the rain of the last hour",
		"Skills", "Redis, Go, Docker, C, PostgreSQL", "Languages", "French (C1), Arabic (native)",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got\n%s", strings.Join(got, "\n"))
	}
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
	back := career.Read("r.docx", d.Text, d.Links, now)
	if len(back.Entries) != 6 || len(back.Languages) != 2 || !slices.Contains(d.Links, "https://www.example.com/sami/") {
		t.Errorf("jobproof can't read its own resume: %+v", back)
	}
}

func TestHeadingsTakeTheLanguageOfTheLines(t *testing.T) {
	p := person()
	p.Career = []career.Entry{{Kind: career.Job, Title: "Stage backend, Contoso", From: "2026-06", To: career.Now, Lines: []string{"J'ai écrit une API pour les entrepôts de la société", "Migration des rapports vers PostgreSQL avec une équipe de trois personnes"}}}
	page, language, err := Page(p, Choice{Entries: []string{"Stage backend, Contoso"}, Skills: []string{"Go"}})
	if err != nil || language != "French" {
		t.Fatal(language, err)
	}
	last := page.Lines[len(page.Lines)-1].Text
	if page.Lines[2].Text != "Expérience" || page.Lines[3].Right != "06/2026 – aujourd'hui" || last != "français (C1), arabe (langue maternelle)" {
		t.Errorf("%+v", page.Lines)
	}
}

func TestNothingFromOutsideTheProfileGoesIn(t *testing.T) {
	p := person()
	for _, c := range []Choice{{Entries: []string{"CTO, Acme"}}, {Entries: []string{"Chess clock"}, Skills: []string{"Kubernetes"}}, {Skills: []string{"Go"}}} {
		if _, _, err := Page(p, c); err == nil {
			t.Errorf("made a resume with %+v", c)
		}
	}
	p.Contact = profile.Contact{}
	if _, _, err := Page(p, Suggest(p, met)); err == nil {
		t.Error("made a resume without a name")
	}
}
