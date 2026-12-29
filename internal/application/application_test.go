package application

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DalyChouikh/jobproof/internal/career"
	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/document"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/resume"
	"github.com/DalyChouikh/jobproof/internal/store"
	"github.com/DalyChouikh/jobproof/internal/verdict"
	"github.com/DalyChouikh/jobproof/internal/writing"
)

var today = time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)

func now() time.Time { return today }

const ad = `At Acme we plan the routes of 4,000 delivery vans a day.
You write services in Go that calculate routes for our drivers.
You need Go, Docker and PostgreSQL. Kubernetes is a must.
Our office is in Leipzig and we speak English. The internship takes 6 months.`

type printer struct{ err error }

func (p printer) Print(_ context.Context, html string) ([]byte, error) {
	return []byte("%PDF " + html), p.err
}

// desk has one job that was checked, and one of the user's own resumes.
func desk(t *testing.T) (*Desk, int64) {
	t.Helper()
	dir := t.TempDir()
	own := filepath.Join(dir, "backend.txt")
	if err := os.WriteFile(own, []byte("Sami  Ben Ali\nsami@example.com, Tunis\n\nExperience\nBackend intern, Contoso, June 2026 - August 2026\n- Built an API in Go for 12 warehouses on PostgreSQL\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	p := &profile.Profile{
		Looking: profile.Internship, Country: "TN", WorkIn: []string{"TN"}, Study: &profile.Study{School: "INSAT Tunis", Country: "TN", Until: "2027"},
		Start: profile.Start{From: "2027-02", To: "2027-03"}, Length: profile.Length{Min: 4, Max: 6},
		Languages: []profile.Language{{Name: "English", Level: "B2"}}, Areas: []string{"backend"}, Places: []string{"DE"},
		Resumes: []profile.Resume{{Name: "backend.txt", Area: "general", Path: own, Skills: []string{"Go", "PostgreSQL"}}},
		Skills:  []string{"Go", "PostgreSQL", "Docker"},
		Career:  []career.Entry{{Kind: career.Job, Title: "Backend intern, Contoso", From: "2026-06", To: "2026-08", Lines: []string{"Built an API in Go for 12 warehouses on PostgreSQL", "Packed it with Docker"}}},
		Rules:   profile.DefaultRules(),
	}
	if err := p.Save(dir); err != nil {
		t.Fatal(err)
	}
	checker, err := check.New(dir, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	o, err := checker.Text(check.Pasted{Text: ad, Title: "Backend Intern (m/f/d)", Company: "Acme: Vans GmbH", Location: "Leipzig, Germany", SeenOpen: true})
	if err != nil {
		t.Fatal(err)
	}
	return &Desk{Dir: dir, Files: filepath.Join(dir, "files"), Now: now}, o.Job.ID
}

func open(t *testing.T, d *Desk, job int64) *Case {
	t.Helper()
	c, err := d.Open(job)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

type writer struct {
	answers []string
	prompts []string
}

func (w *writer) ID() string      { return "test" }
func (w *writer) Name() string    { return "Test AI" }
func (w *writer) Installed() bool { return true }
func (w *writer) Caution() string { return "" }
func (w *writer) Ask(_ context.Context, prompt, _ string) ([]byte, error) {
	w.prompts = append(w.prompts, prompt)
	if len(w.answers) < len(w.prompts) {
		return nil, errors.New("no answer left")
	}
	return []byte(w.answers[len(w.prompts)-1]), nil
}

const (
	invented = `{"sentences":[{"text":"I take the bus every day.","paragraph":1,"from":["W1"],"quote":null},{"text":"I led a team and know Kubernetes.","paragraph":2,"from":["F2"],"quote":null}]}`
	honest   = `{"sentences":[{"text":"I take the bus every day.","paragraph":1,"from":["W1"],"quote":null},{"text":"At Contoso I built an API in Go for 12 warehouses.","paragraph":2,"from":["F2"],"quote":null}]}`
)

func TestADraftThatInventsGoesBackOnce(t *testing.T) {
	d, job := desk(t)
	c := open(t, d, job)
	order := writing.Order{Kind: writing.Letter, Why: "I take the bus every day"}
	w := &writer{answers: []string{invented, honest}}
	p, err := c.Draft(context.Background(), order, w)
	if err != nil {
		t.Fatal(err)
	}
	if len(w.prompts) != 2 || !strings.Contains(w.prompts[1], "- Kubernetes: The ad names it") {
		t.Errorf("the second prompt says nothing about the finding:\n%s", w.prompts[len(w.prompts)-1])
	}
	if !strings.Contains(p.Text, "API in Go") || p.By != "Test AI" || len(p.Proofs) != 2 {
		t.Errorf("%+v", p)
	}
	for name, answers := range map[string][]string{"worse": {honest, invented}, "failed": {invented}, "nonsense": {invented, "{}"}} {
		w := &writer{answers: answers}
		if _, err := c.Draft(context.Background(), order, w); err != nil || len(w.prompts) > 2 {
			t.Errorf("%s: %v after %d prompts", name, err, len(w.prompts))
		}
	}
	if _, err := c.Draft(context.Background(), order, &writer{answers: []string{"{}"}}); err == nil {
		t.Error("took an empty draft")
	}
}

func TestDoubtsStayUntilTheUserSettlesThem(t *testing.T) {
	d, job := desk(t)
	c := open(t, d, job)
	draft, err := writing.ParseDraft([]byte(`{"sentences":[{"text":"People there loved my work.","paragraph":1,"from":[],"quote":null}]}`))
	if err != nil {
		t.Fatal(err)
	}
	p, err := c.Judge(writing.Order{Kind: writing.Letter, Why: "I like maps"}, draft, "an agent")
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Save(job, p); err != nil {
		t.Fatal(err)
	}
	saved := open(t, d, job).Pieces
	if len(saved) != 1 || saved[0].Text != p.Text || saved[0].Order.Why != "I like maps" || saved[0].SavedAt == "" {
		t.Fatalf("%+v", saved)
	}
	doubt := func(p *Piece) bool {
		found, err := c.Check(p)
		if err != nil {
			t.Fatal(err)
		}
		return slices.ContainsFunc(found, func(f writing.Finding) bool { return f.Words == "People there loved my work." })
	}
	if !doubt(&saved[0]) {
		t.Error("the doubt is gone after saving")
	}
	saved[0].Confirm("People there loved my work.")
	if doubt(&saved[0]) {
		t.Error("the doubt is still there after the user confirmed it")
	}
	saved[0].Order.Confirmed, saved[0].Text = nil, "I like maps."
	if doubt(&saved[0]) {
		t.Error("the doubt is still there without its sentence")
	}
}

func TestWhatToWriteNext(t *testing.T) {
	d, job := desk(t)
	kinds := func() []writing.Kind {
		var out []writing.Kind
		for _, s := range open(t, d, job).Suggestions {
			out = append(out, s.Kind)
		}
		return out
	}
	set := func(status string, day time.Time) {
		d.Now = func() time.Time { return day }
		st, err := store.Open(d.Dir, d.Now)
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		if _, err := st.SetStatus(job, status, ""); err != nil {
			t.Fatal(err)
		}
	}
	if got := kinds(); len(got) != 0 {
		t.Errorf("before applying, when the answer is clear: %v", got)
	}
	if err := d.SaveContact(profile.Contact{Name: "Sami Ben Ali"}); err != nil {
		t.Fatal(err)
	}
	c := open(t, d, job)
	c.Verdict.Verdict = verdict.Ask
	if got := c.suggest(); len(got) != 1 || got[0].Kind != writing.Question {
		t.Errorf("before applying, when something is open: %v", got)
	}
	early, err := c.Start(writing.Order{Kind: writing.FollowUp})
	if err != nil {
		t.Fatal(err)
	}
	if found, _ := c.Check(early); len(found) != 1 || !strings.Contains(found[0].Why, "haven't applied here yet") {
		t.Errorf("an email that says \"I applied\" before the application: %+v", found)
	}
	set("Applied", today)
	if found, _ := open(t, d, job).Check(early); len(found) != 0 {
		t.Errorf("after the application: %+v", found)
	}
	if got := kinds(); len(got) != 0 {
		t.Errorf("on the day of the application: %v", got)
	}
	d.Now = func() time.Time { return today.AddDate(0, 0, patience) }
	if got := kinds(); !slices.Equal(got, []writing.Kind{writing.FollowUp}) {
		t.Errorf("after %d days: %v", patience, got)
	}
	p, err := open(t, d, job).Start(writing.Order{Kind: writing.FollowUp})
	if err != nil || !strings.Contains(p.Text, "on 29 December 2026") {
		t.Fatalf("%+v %v", p, err)
	}
	if err := d.Save(job, p); err != nil {
		t.Fatal(err)
	}
	if got := kinds(); len(got) != 0 {
		t.Errorf("after the follow-up: %v", got)
	}
	set("Interview", today.AddDate(0, 0, patience+2))
	if got := kinds(); !slices.Equal(got, []writing.Kind{writing.Thanks}) {
		t.Errorf("at the interview: %v", got)
	}
}

func TestTheResumeOfTheUserIsReadAgain(t *testing.T) {
	d, job := desk(t)
	c := open(t, d, job)
	if !c.Need.Needed || !slices.Equal(c.Need.Absent, []string{"Docker"}) || c.Need.Send != "backend.txt" {
		t.Errorf("%+v", c.Need)
	}
	path := c.ResumePath
	b, _ := os.ReadFile(path)
	if err := os.WriteFile(path, append(b, "- Packed it with Docker\n"...), 0o600); err != nil {
		t.Fatal(err)
	}
	if c = open(t, d, job); c.Need.Needed {
		t.Errorf("%+v", c.Need)
	}
}

func TestFiles(t *testing.T) {
	d, job := desk(t)
	c := open(t, d, job)
	proposed := c.Contact()
	if proposed != (profile.Contact{Name: "Sami Ben Ali", Reach: "sami@example.com"}) {
		t.Errorf("contact: %+v", proposed)
	}
	if _, err := d.Resume(context.Background(), c, resume.Suggest(c.Profile, c.Score)); err == nil {
		t.Error("made a resume without a name")
	}
	if err := d.SaveContact(proposed); err != nil {
		t.Fatal(err)
	}
	c = open(t, d, job)
	made, err := d.Resume(context.Background(), c, resume.Suggest(c.Profile, c.Score))
	if err != nil || made.PDF != "" || made.NoPDF == "" || filepath.Base(made.Word) != "Sami Ben Ali - Resume - Acme Vans.docx" {
		t.Fatalf("%+v %v", made, err)
	}
	d.Printer = printer{}
	if m := open(t, d, job).OwnResume; m == nil || m.Detail != filepath.Base(made.Word) {
		t.Errorf("the history says %+v", m)
	}
	again, err := d.Resume(context.Background(), c, resume.Suggest(c.Profile, c.Score))
	if err != nil || filepath.Base(again.Word) != "Sami Ben Ali - Resume - Acme Vans (2).docx" || filepath.Base(again.PDF) != "Sami Ben Ali - Resume - Acme Vans (2).pdf" {
		t.Fatalf("%+v %v", again, err)
	}
	d.Printer = printer{errors.New("Edge didn't start")}
	p, err := c.Start(writing.Order{Kind: writing.Letter, Language: "German", Why: "Ich fahre jeden Tag Bus"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Letter(context.Background(), c, p); err == nil {
		t.Error("made a file of a letter with a gap")
	}
	p.Text = regexp.MustCompile(`\[[^]]+\]`).ReplaceAllString(p.Text, "Bei Contoso habe ich eine API in Go gebaut.")
	letter, err := d.Letter(context.Background(), c, p)
	if err != nil || filepath.Base(letter.Word) != "Sami Ben Ali - Anschreiben - Acme Vans.docx" || !strings.Contains(letter.NoPDF, "Edge didn't start") {
		t.Fatalf("%+v %v", letter, err)
	}
	text, err := document.Read(letter.Word)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"29. Dezember 2026", "Bewerbung als Backend Intern", "ich fahre jeden Tag Bus.", "Mit freundlichen Grüßen\nSami Ben Ali"} {
		if !strings.Contains(text.Text, want) {
			t.Errorf("the letter has no %q:\n%s", want, text.Text)
		}
	}
}

func TestAStoppedPrintLeavesNoFile(t *testing.T) {
	d, job := desk(t)
	if err := d.SaveContact(profile.Contact{Name: "Sami Ben Ali", Reach: "sami@example.com"}); err != nil {
		t.Fatal(err)
	}
	c := open(t, d, job)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	d.Printer = printer{ctx.Err()}
	if _, err := d.Resume(ctx, c, resume.Suggest(c.Profile, c.Score)); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	if left, _ := os.ReadDir(d.Files); len(left) != 0 {
		t.Errorf("left %v", left)
	}
}

func TestFileNamesWorkOnWindows(t *testing.T) {
	for in, want := range map[string]string{
		`A/B: "Best" <Vans>?`:        "Sami - Resume - A B Best Vans",
		"  Dots...  ":                "Sami - Resume - Dots",
		"":                           "Sami - Resume",
		strings.Repeat("long ", 100): strings.TrimRight(("Sami - Resume - " + strings.Repeat("long ", 100))[:longestName], " "),
	} {
		if got := fileName("Sami", "Resume", in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}
