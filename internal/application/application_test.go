package application

import (
	"context"
	"errors"
	"fmt"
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
func (w *writer) Models() []check.Model {
	return []check.Model{{ID: "test-2", Name: "Two", Usual: true}, {ID: "test-1", Name: "One"}}
}

func (w *writer) Look(context.Context) check.Readiness { return check.Ready }
func (w *writer) Setup() check.Setup {
	return check.Setup{Needs: "An account", Install: "get it", SignIn: "sign in"}
}
func (w *writer) Ask(_ context.Context, model, prompt, _ string) (*check.Answer, error) {
	w.prompts = append(w.prompts, prompt)
	if len(w.answers) < len(w.prompts) {
		return nil, errors.New("no answer left")
	}
	return &check.Answer{Text: []byte(w.answers[len(w.prompts)-1]), Model: model}, nil
}

func ai(answers ...string) (*writer, *check.AI) {
	w := &writer{answers: answers}
	by := check.With(w, "")
	return w, &by
}

const (
	invented = `{"sentences":[{"text":"I take the bus every day.","paragraph":1,"from":["W1"],"quote":null},{"text":"I led a team and know Kubernetes.","paragraph":2,"from":["F2"],"quote":null}]}`
	honest   = `{"sentences":[{"text":"I take the bus every day.","paragraph":1,"from":["W1"],"quote":null},{"text":"At Contoso I built an API in Go for 12 warehouses.","paragraph":2,"from":["F2"],"quote":null}]}`
)

func TestADraftThatInventsGoesBackOnce(t *testing.T) {
	d, job := desk(t)
	c := open(t, d, job)
	order := writing.Order{Kind: writing.Letter, Why: "I take the bus every day"}
	w, by := ai(invented, honest)
	p, err := c.Draft(context.Background(), order, by)
	if err != nil {
		t.Fatal(err)
	}
	if len(w.prompts) != 2 || !strings.Contains(w.prompts[1], "- Kubernetes: The ad names it") {
		t.Errorf("the second prompt says nothing about the finding:\n%s", w.prompts[len(w.prompts)-1])
	}
	if !strings.Contains(p.Text, "API in Go") || p.By != "Test AI (Two)" || len(p.Proofs) != 2 {
		t.Errorf("%+v", p)
	}
	for name, answers := range map[string][]string{"worse": {honest, invented}, "failed": {invented}, "nonsense": {invented, "{}"}} {
		w, by := ai(answers...)
		if _, err := c.Draft(context.Background(), order, by); err != nil || len(w.prompts) > 2 {
			t.Errorf("%s: %v after %d prompts", name, err, len(w.prompts))
		}
	}
	if _, err := c.Draft(context.Background(), order, second(ai("{}"))); err == nil {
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

func second[A, B any](_ A, b B) B { return b }

func TestTheContactComesFromTheResume(t *testing.T) {
	d, job := desk(t)
	c := open(t, d, job)
	if got := c.Reach(); got.Name != "Sami Ben Ali" || !slices.Equal(got.Ways, []string{"sami@example.com", "Tunis"}) {
		t.Errorf("proposed %+v", got)
	}
	c.Profile.Contact.Reach = "sami@example.org"
	for _, got := range []Reach{c.Reach(), d.Reach(c.Profile)} {
		if !slices.Equal(got.Ways, []string{"sami@example.org", "sami@example.com", "Tunis"}) {
			t.Errorf("%q", got)
		}
	}
}

// known has the name and the address that a file needs.
func known(t *testing.T) (*Desk, *Case) {
	t.Helper()
	d, job := desk(t)
	if err := d.SaveContact(profile.Contact{Name: "Sami Ben Ali", Reach: "sami@example.com"}); err != nil {
		t.Fatal(err)
	}
	return d, open(t, d, job)
}

func names(t *testing.T, folder string) []string {
	t.Helper()
	list, err := os.ReadDir(folder)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	var out []string
	for _, e := range list {
		out = append(out, e.Name())
	}
	return out
}

const resumeName = "Sami Ben Ali - Resume - Acme Vans"

func TestOneResumeForOneJob(t *testing.T) {
	d, c := known(t)
	ctx := context.Background()
	c.Profile.Contact = profile.Contact{}
	if _, err := d.Resume(ctx, c, c.Plan().Suggest(), false); err == nil {
		t.Error("made a resume without a name")
	}
	c = open(t, d, c.Job.ID)
	made, err := d.Resume(ctx, c, c.Plan().Suggest(), false)
	if err != nil || made.PDF != "" || made.NoPDF == "" || filepath.Base(made.Word) != resumeName+".docx" {
		t.Fatalf("%+v %v", made, err)
	}
	d.Printer = printer{}
	c = open(t, d, c.Job.ID)
	if c.OwnResume == nil || c.OwnResume.Changed() || c.OwnResume.Word != made.Word {
		t.Fatalf("it remembers %+v", c.OwnResume)
	}
	if _, err = d.Resume(ctx, c, c.Plan().Suggest(), false); err != nil {
		t.Fatal(err)
	}
	if got := names(t, d.Files); !slices.Equal(got, []string{resumeName + ".docx", resumeName + ".pdf"}) {
		t.Errorf("after the second one: %q", got)
	}

	if err := os.WriteFile(made.Word, []byte("changed in Word"), 0o600); err != nil {
		t.Fatal(err)
	}
	c = open(t, d, c.Job.ID)
	if _, err := d.Resume(ctx, c, c.Plan().Suggest(), false); !errors.Is(err, ErrChanged) || !c.OwnResume.Changed() {
		t.Errorf("the user's own changes: %v", err)
	}
	if b, _ := os.ReadFile(made.Word); string(b) != "changed in Word" {
		t.Error("the user's own changes are gone")
	}
	if _, err := d.Resume(ctx, c, c.Plan().Suggest(), true); err != nil {
		t.Error(err)
	}
	if err := os.WriteFile(made.Word, []byte("changed again"), 0o600); err != nil {
		t.Fatal(err)
	}
	c = open(t, d, c.Job.ID)
	if err := d.RemoveResume(c, false); !errors.Is(err, ErrChanged) || c.OwnResume == nil {
		t.Errorf("removed the user's own changes: %v", err)
	}
	if err := d.RemoveResume(c, true); err != nil || c.OwnResume != nil {
		t.Errorf("%v, %+v", err, c.OwnResume)
	}
	if got := names(t, d.Files); len(got) != 0 {
		t.Errorf("after removing it: %q", got)
	}
	if c = open(t, d, c.Job.ID); c.OwnResume != nil {
		t.Errorf("it still knows %+v", c.OwnResume)
	}
	if err := d.RemoveResume(c, false); err == nil {
		t.Error("removed what isn't there")
	}
}

func TestAFileOfAnotherJobIsNeverReplaced(t *testing.T) {
	d, c := known(t)
	if err := os.MkdirAll(d.Files, 0o700); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(d.Files, resumeName+".pdf")
	if err := os.WriteFile(other, []byte("for another job"), 0o600); err != nil {
		t.Fatal(err)
	}
	made, err := d.Resume(context.Background(), c, c.Plan().Suggest(), false)
	if err != nil || filepath.Base(made.Word) != resumeName+" (2).docx" {
		t.Fatalf("%+v %v", made, err)
	}
	if err := d.RemoveResume(c, false); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(other); string(b) != "for another job" {
		t.Error("the other file is gone")
	}
}

func TestTheSpareFolder(t *testing.T) {
	d, c := known(t)
	blocked := filepath.Join(t.TempDir(), "Documents")
	if err := os.WriteFile(blocked, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	d.Files, d.Spare = filepath.Join(blocked, "jobproof"), filepath.Join(t.TempDir(), "jobproof")
	made, err := d.Resume(context.Background(), c, c.Plan().Suggest(), false)
	if err != nil || filepath.Dir(made.Word) != d.Spare || !strings.Contains(strings.Join(made.Remarks(), " "), "I can't write in "+d.Files) {
		t.Fatalf("%+v %v", made, err)
	}
	if got, _ := d.Folder(); got != d.Spare {
		t.Errorf("the next file goes to %s", got)
	}
	if made, err = d.Resume(context.Background(), c, c.Plan().Suggest(), false); err != nil || strings.Contains(strings.Join(made.Remarks(), " "), "I can't write") {
		t.Errorf("it tells the same again: %+v %v", made, err)
	}
	if err := d.ChooseFolder(filepath.Join(blocked, "x")); err == nil {
		t.Error("took a folder that can't be written")
	}
	mine := filepath.Join(t.TempDir(), "My files")
	if err := d.ChooseFolder(` "` + mine + `" `); err != nil {
		t.Fatal(err)
	}
	c = open(t, d, c.Job.ID)
	if made, err = d.Resume(context.Background(), c, c.Plan().Suggest(), false); err != nil || filepath.Dir(made.Word) != mine || len(names(t, d.Spare)) != 0 {
		t.Errorf("%+v %v, and %q stays", made, err, names(t, d.Spare))
	}
	if err := d.ChooseFolder(""); err != nil {
		t.Fatal(err)
	}
	if got, _ := d.Folder(); got != d.Files {
		t.Errorf("the usual folder isn't back: %s", got)
	}
	d.Spare = ""
	c = open(t, d, c.Job.ID)
	if _, err := d.Resume(context.Background(), c, c.Plan().Suggest(), false); err == nil || !strings.Contains(err.Error(), "jobproof settings --folder") {
		t.Errorf("%v", err)
	}
	if got := names(t, mine); len(got) != 1 {
		t.Errorf("a failed one leaves %q of the one before", got)
	}
}

// pages prints a PDF with one page for this many letters.
type pages struct{ letters int }

func (p pages) Print(_ context.Context, html string) ([]byte, error) {
	n := 1 + len(html)/p.letters
	objects := []string{"<</Type/Catalog/Pages 2 0 R>>", fmt.Sprintf("<</Type/Pages/Count %d/Kids[%s]>>", n, func() (kids string) {
		for i := range n {
			kids += fmt.Sprintf("%d 0 R ", i+3)
		}
		return kids
	}())}
	for range n {
		objects = append(objects, "<</Type/Page/Parent 2 0 R/MediaBox[0 0 595 842]>>")
	}
	out, table := "%PDF-1.4\n", fmt.Sprintf("xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for i, o := range objects {
		table += fmt.Sprintf("%010d 00000 n \n", len(out))
		out += fmt.Sprintf("%d 0 obj%sendobj\n", i+1, o)
	}
	return fmt.Appendf(nil, "%s%strailer<</Size %d/Root 1 0 R>>\nstartxref\n%d\n%%%%EOF", out, table, len(objects)+1, len(out)), nil
}

func TestAResumeGetsShorterUntilItFits(t *testing.T) {
	d, c := known(t)
	for i := range 6 {
		c.Profile.Career = append(c.Profile.Career, career.Entry{Kind: career.Project, Title: fmt.Sprintf("Bus map number %d", i+1), From: "2025", To: "2025", Lines: []string{"Shows the stops of one town on a map", "Tells when the next bus comes"}})
	}
	c.Profile.Career[0].Lines = append(c.Profile.Career[0].Lines, "Wrote the guide for the warehouses", "Answered the questions of the drivers")
	choice := c.Plan().Suggest()
	choice.Pages = 1
	html := func() int {
		draft, err := c.Plan().Make(choice)
		if err != nil {
			t.Fatal(err)
		}
		return len(draft.Page().HTML())
	}
	d.Printer = pages{html() - 100}
	made, err := d.Resume(context.Background(), c, choice, false)
	if err != nil || made.Pages != 1 || !strings.HasPrefix(strings.Join(made.Remarks(), " "), "To stay on one page I left out what fits this job least: ") {
		t.Fatalf("%+v %v", made, err)
	}
	d.Printer = pages{100}
	if made, err = d.Resume(context.Background(), c, choice, false); err != nil || !strings.Contains(strings.Join(made.Remarks(), " "), "Take out what fits this job least") {
		t.Errorf("%+v %v", made, err)
	}
}

func TestALetterAsAFile(t *testing.T) {
	d, c := known(t)
	d.Printer = printer{errors.New("Edge didn't start")}
	p, err := c.Start(writing.Order{Kind: writing.Letter, Language: "German", Why: "Ich fahre jeden Tag Bus"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Letter(context.Background(), c, p, false); err == nil {
		t.Error("made a file of a letter with a gap")
	}
	p.Text = regexp.MustCompile(`\[[^]]+\]`).ReplaceAllString(p.Text, "Bei Contoso habe ich eine API in Go gebaut.")
	letter, err := d.Letter(context.Background(), c, p, false)
	if err != nil || filepath.Base(letter.Word) != "Sami Ben Ali - Anschreiben - Acme Vans.docx" || !strings.Contains(letter.NoPDF, "Edge didn't start") {
		t.Fatalf("%+v %v", letter, err)
	}
	text, err := document.Read(letter.Word)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"29. Dezember 2026", "Bewerbung als Backend Intern", "Sehr geehrtes Team von Acme: Vans,", "ich fahre jeden Tag Bus.", "Mit freundlichen Grüßen\nSami Ben Ali"} {
		if !strings.Contains(text.Text, want) {
			t.Errorf("the letter has no %q:\n%s", want, text.Text)
		}
	}
	if c = open(t, d, c.Job.ID); c.OwnLetter == nil || c.OwnResume != nil {
		t.Errorf("it remembers %+v and %+v", c.OwnLetter, c.OwnResume)
	}
	if err := d.Remove(c, p, false); err != nil || len(names(t, d.Files)) != 0 {
		t.Errorf("%v, left %q", err, names(t, d.Files))
	}
}

func TestAStoppedPrintLeavesTheOldFile(t *testing.T) {
	d, c := known(t)
	if _, err := d.Resume(context.Background(), c, c.Plan().Suggest(), false); err != nil {
		t.Fatal(err)
	}
	before := names(t, d.Files)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	d.Printer = printer{ctx.Err()}
	if _, err := d.Resume(ctx, c, c.Plan().Suggest(), false); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	if left := names(t, d.Files); !slices.Equal(left, before) {
		t.Errorf("left %v", left)
	}
}

const aTop = `{"sentences":[{"text":"Software Engineering Student | Go, PostgreSQL","paragraph":1,"from":["F1"],"quote":null},{"text":"Built an API in Go for 12 warehouses at Contoso.","paragraph":2,"from":["F2"],"quote":null}]}`

func TestTheTopOfAResumeIsWrittenAndChecked(t *testing.T) {
	d, c := known(t)
	choice := c.Plan().Suggest()
	_, by := ai(aTop)
	p, err := c.Draft(context.Background(), c.Top(choice), by)
	if err != nil {
		t.Fatal(err)
	}
	if found, err := c.Check(p); err != nil || writing.ToFix(found) != 0 {
		t.Errorf("%+v %v", found, err)
	}
	choice = p.WithTop(choice)
	made, err := d.Resume(context.Background(), c, choice, false)
	if err != nil {
		t.Fatal(err)
	}
	text, err := document.Read(made.Word)
	if err != nil || !strings.HasPrefix(text.Text, "Sami Ben Ali\nSoftware Engineering Student | Go, PostgreSQL\nsami@example.com") || !strings.Contains(text.Text, "Built an API in Go for 12 warehouses at Contoso.") {
		t.Errorf("%v\n%s", err, text.Text)
	}
	c = open(t, d, c.Job.ID)
	if again := c.Choice(); again.Headline != choice.Headline || again.TopBy != "Test AI (Two)" {
		t.Errorf("it forgot what the resume was made with: %+v", again)
	}
	choice.Summary = "Expert in Kubernetes."
	var u *Unproven
	if _, err := d.Resume(context.Background(), c, choice, false); !errors.As(err, &u) || len(u.Found) != 2 {
		t.Errorf("%v", err)
	}
	choice.Confirmed = []string{"Expert", "Kubernetes"}
	if _, err := d.Resume(context.Background(), c, choice, false); err != nil {
		t.Errorf("confirmed: %v", err)
	}
	if found, _ := c.CheckTop(c.Plan().Suggest()); found != nil {
		t.Errorf("the user's own words: %+v", found)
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
