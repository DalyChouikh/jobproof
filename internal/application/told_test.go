package application

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DalyChouikh/jobproof/internal/ask"
	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/setup"
)

type careful struct{ check.Agent }

func (careful) ID() string            { return "careful" }
func (careful) Name() string          { return "Careful AI" }
func (careful) Installed() bool       { return true }
func (careful) Caution() string       { return "Read this first." }
func (careful) Models() []check.Model { return []check.Model{{ID: "one", Usual: true}} }

type plain struct{ careful }

func (plain) ID() string      { return "plain" }
func (plain) Name() string    { return "Plain AI" }
func (plain) Caution() string { return "" }

func TestToldHasEveryAnswer(t *testing.T) {
	d, _ := desk(t)
	s, err := setup.Open(d.Dir, today)
	if err != nil {
		t.Fatal(err)
	}
	all, err := d.Told(s)
	if err != nil {
		t.Fatal(err)
	}
	rows := 0
	for _, section := range all {
		rows += len(section.Rows)
		for _, x := range section.Rows {
			if x.Name == "" || x.Ask == "" || x.Answer == "" {
				t.Errorf("%+v has a gap", x)
			}
			questions, err := d.AskAgain(x.ID, s.Profile())
			if err != nil {
				t.Error(err)
			}
			if _, err := s.Change(x.ID); x.ID != ToldAI && (err == nil) == (questions != nil) {
				t.Errorf("%s can't be changed, or in two ways", x.ID)
			}
		}
	}
	if rows != len(s.Questions())+4 {
		t.Errorf("%d rows for %d questions", rows, len(s.Questions()))
	}
}

func TestShortAnswers(t *testing.T) {
	for want, c := range map[string]profile.Contact{"Sami Ben Ali": {Name: "Sami Ben Ali"}, "sami@example.com": {Reach: "sami@example.com"}, "Sami · Tunis": {Name: "Sami", Reach: "Tunis"}} {
		if got := contactSentence(c); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
	if got := sampleSentence("Dear  team,\n" + strings.Repeat("é", 100)); got != "“Dear team, "+strings.Repeat("é", sampleShown-12)+"…”" {
		t.Error(got)
	}
}

func TestAnAIReadsTheResumeOnlyAfterAYes(t *testing.T) {
	d := &Desk{Agents: []check.Agent{careful{}, plain{}}}
	for answers, want := range map[string]string{"no": "", "careful no": "", "careful yes": "careful", "plain": "plain"} {
		got := ""
		q := ask.InOrder(d.AskToRead(&profile.Profile{}, func(ai check.AI) { got += ai.ID() })...)
		for _, a := range strings.Fields(answers) {
			if err := q.Take([]string{a}); err != nil {
				t.Fatal(err)
			}
		}
		if q.Field() != nil || got != want {
			t.Errorf("%s: %q reads it, want %q", answers, got, want)
		}
	}
	if err := ask.InOrder(d.AskToRead(&profile.Profile{}, nil)...).Take([]string{"other"}); err == nil {
		t.Error("takes an AI that isn't there")
	}
}

func TestKeepCopy(t *testing.T) {
	d, _ := desk(t)
	text := func(more string) []byte {
		return []byte("Sami Ben Ali, backend engineer in Tunis, built an API in Go. " + more)
	}
	var fresh []string
	keep := func(name string, content []byte, want string) {
		t.Helper()
		path, err := d.KeepCopy(name, content, fresh)
		if err != nil || filepath.Base(path) != want || filepath.Dir(path) != setup.CopiesIn(d.Dir) {
			t.Fatalf("%s %v, want %s", path, err, want)
		}
		fresh = append(fresh, path)
	}
	keep(`../..\CV: Go.txt`, text("1"), "CV Go.txt")
	keep("CV Go.txt", text("1"), "CV Go.txt")
	keep("CV Go.txt", text("2"), "CV Go (2).txt")
	fresh = nil
	keep("CV Go.txt", text("3"), "CV Go.txt")

	if err := d.change(func(p *profile.Profile) { p.Resumes = []profile.Resume{{Name: "CV Go.txt", Path: fresh[0]}} }); err != nil {
		t.Fatal(err)
	}
	fresh = nil
	keep("CV Go.txt", text("4"), "CV Go (2).txt")

	for _, name := range []string{"CV.png", ".pdf", "", "CV.pdf"} {
		if path, err := d.KeepCopy(name, text(""), nil); err == nil {
			t.Errorf("kept %s", path)
		}
	}
	if _, err := os.Stat(filepath.Join(setup.CopiesIn(d.Dir), "CV.pdf")); err == nil {
		t.Error("keeps a file that it can't read")
	}

	letter, err := d.KeepCopy("Letter.txt", []byte(strings.Repeat("I wrote this on my own. ", 20)), nil)
	if err == nil {
		err = d.SampleFrom(letter)
	}
	if _, gone := os.Stat(letter); err != nil || gone == nil {
		t.Errorf("%v; the copy of a letter stays", err)
	}
}
