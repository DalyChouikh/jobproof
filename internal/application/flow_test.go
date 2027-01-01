package application

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/DalyChouikh/jobproof/internal/ask"
	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/writing"
)

// through answers the questions of a flow, and does its work.
type through struct {
	*testing.T
	*Flow
}

func (x through) asks(want string) {
	x.Helper()
	got := ""
	if f := x.Field(); f != nil {
		got = f.Ask
	}
	if got != want {
		x.Fatalf("it asks %q, want %q", got, want)
	}
}

func (x through) says(values ...string) {
	x.Helper()
	if err := x.Take(values); err != nil {
		x.Fatalf("%q: %v", values, err)
	}
}

// as answers every question with what is picked already, until this one comes.
func (x through) as(question string) {
	x.Helper()
	for range 20 {
		f := x.Field()
		if f == nil || f.Ask == question {
			break
		}
		x.says(f.Picked...)
	}
	x.asks(question)
}

func (x through) works(ctx context.Context) error {
	x.Helper()
	if x.Task() == nil || x.Field() != nil {
		x.Fatal("there is nothing to do")
	}
	return x.Task().Do(ctx)()
}

func (x through) made() {
	x.Helper()
	if err := x.works(context.Background()); err != nil {
		x.Fatal(err)
	}
}

func stopped() context.Context {
	ctx, stop := context.WithCancel(context.Background())
	stop()
	return ctx
}

const whoWrites = "Who writes the first draft?"

func TestATextFromTheQuestionsToTheDraft(t *testing.T) {
	d, c := known(t)
	w := &writer{answers: []string{"{}", honest, honest}}
	d.Agents = []check.Agent{w}
	x := through{t, d.Compose(c, writing.Order{Kind: writing.Letter})}
	x.asks("Why do you want this job?")
	if !x.First() || x.Back() {
		t.Error("the name is known, so nothing was asked before")
	}
	x.says("I take the bus every day.")
	x.as(whoWrites)
	x.says("test")
	if task := x.Task(); task.By != "Test AI (Two)" || !strings.HasPrefix(task.Says, task.By) || x.Written != nil {
		t.Fatalf("%+v", task)
	}
	if err := x.works(context.Background()); err == nil {
		t.Error("took an empty draft")
	}
	x.asks(whoWrites)
	x.says("test")
	x.made()
	first := x.Written
	if x.Field() != nil || x.Task() != nil || first == nil || first.ID == 0 || first.Order.Why != "I take the bus every day." {
		t.Fatalf("%+v", first)
	}

	c = open(t, d, c.Job.ID)
	again := func() through {
		x := through{t, d.Compose(c, c.Pieces[0].Order)}
		x.as(whoWrites)
		x.says(ByMe)
		x.asks("You have this text already. Replace it?")
		return x
	}
	x = again()
	if !x.Back() {
		t.Error("no way back")
	}
	x.asks(whoWrites)
	x = again()
	x.says(ask.No)
	if x.Field() != nil || x.Written.Text != first.Text {
		t.Errorf("%+v", x.Written)
	}
	x = again()
	x.says(ask.Yes)
	if x.Written.ID != first.ID || x.Written.Text == first.Text {
		t.Errorf("%+v", x.Written)
	}
}

func TestStoppedWorkLeavesTheAnswers(t *testing.T) {
	d, c := known(t)
	d.Agents = []check.Agent{&writer{}}
	d.Printer = printer{context.Canceled}
	x := through{t, d.Tailor(c, true)}
	x.says(MakeOne)
	x.as("What stands on top?")
	x.says(Nobody)
	if err := x.works(stopped()); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	x.asks("What stands on top?")
	if x.Files != nil || len(names(t, d.Files)) != 0 {
		t.Error("made files")
	}
}

func TestAResumeFromTheQuestionsToTheFiles(t *testing.T) {
	d, c := known(t)
	d.Printer = printer{}
	w := &writer{answers: []string{aTop, aTop, aTop}}
	d.Agents = []check.Agent{w}
	begin := func() through {
		c = open(t, d, c.Job.ID)
		return through{t, d.Tailor(c, true)}
	}
	x := begin()
	if x.Opens([]string{OpenOwn}) != c.ResumePath || x.Opens([]string{MakeOne}) != "" || !x.First() {
		t.Error("the first question offers the user's own file")
	}
	x.says(MakeOne)
	x.asks("What goes in?")
	if x.First() || !x.Back() || x.Field().Picked[0] != MakeOne {
		t.Errorf("%+v", x.Field())
	}
	x.says(MakeOne)
	x.as("What stands on top?")
	x.says("test")
	x.made()
	x.asks("Is that right?")
	if x.Top == nil || x.Top.Piece.By != "Test AI (Two)" {
		t.Fatalf("%+v", x.Top)
	}
	x.says(ChangeTop)
	x.says("pdf")
	if x.asks("Is that right?"); x.Top.Piece.Text != "pdf" {
		t.Errorf("%+v", x.Top.Piece)
	}
	x.says(WriteAgain)
	x.made()
	x.says(UseTop)
	x.made()
	x.asks("What now?")
	if x.Files == nil || !strings.Contains(x.Files.Title, "Test AI (Two) wrote the headline") || x.Opens([]string{OpenPDF}) != x.Files.PDF || x.Opens([]string{OpenWord}) != x.Files.Word || !x.First() {
		t.Fatalf("%+v", x.Files)
	}
	word := x.Files.Word
	if x.says(Done); x.Field() != nil || x.Said != "" {
		t.Error("it isn't over")
	}

	change := func() {
		t.Helper()
		if err := os.WriteFile(word, []byte("changed in Word"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	x = begin()
	x.says(MakeOne)
	change()
	x.as("What stands on top?")
	x.says(Nobody)
	x.made()
	x.asks("Make a new one in its place?")
	x.says(ask.No)
	x.asks("What stands on top?")
	x.says(Nobody)
	x.made()
	x.says(ask.Yes)
	x.made()
	x.asks("What now?")

	change()
	x = begin()
	x.says(MakeOne)
	x.asks("Make a new one in its place?")
	x.says(ask.No)
	if x.asks("You have a resume for this job"); x.Field().Picked[0] != MakeOne {
		t.Errorf("%+v", x.Field())
	}
	x.says(RemoveIt)
	x.asks("Remove the resume for this job?")
	x.says(ask.Yes)
	if x.Field() != nil || x.Said != "Removed the resume for this job." || len(names(t, d.Files)) != 0 {
		t.Errorf("%q", x.Said)
	}
}

func TestTheFilesOfALetter(t *testing.T) {
	d, c := known(t)
	p, err := c.Start(writing.Order{Kind: writing.Letter})
	if err != nil {
		t.Fatal(err)
	}
	x := through{t, d.File(c, p, true)}
	if err := x.works(context.Background()); err == nil || x.Field() != nil || x.Task() != nil {
		t.Errorf("a letter with a gap: %v", err)
	}
	p.Text = "Dear Acme Team,\n\nI take the bus every day."
	x = through{t, d.File(c, p, false)}
	x.made()
	if x.asks("What now?"); len(x.Field().Options) != 1 {
		t.Errorf("%+v", x.Field())
	}
	if err := os.WriteFile(x.Files.Word, []byte("changed in Word"), 0o600); err != nil {
		t.Fatal(err)
	}
	c = open(t, d, c.Job.ID)
	for _, answer := range []string{ask.No, ask.Yes} {
		x = through{t, d.File(c, p, true)}
		x.made()
		x.asks("Make a new file in its place?")
		x.says(answer)
	}
	x.made()
	if x.asks("What now?"); len(names(t, d.Files)) != 1 {
		t.Errorf("%q", names(t, d.Files))
	}
}

func TestWhatAJobCanNeed(t *testing.T) {
	d, c := known(t)
	shown := func() []string {
		t.Helper()
		c = open(t, d, c.Job.ID)
		var out []string
		for _, x := range c.Items() {
			if x.Now || x.Ready {
				out = append(out, x.Name+": "+x.Note)
			}
		}
		return out
	}
	if got := shown(); !slices.Equal(got, []string{"Resume to send: one for this job helps"}) {
		t.Errorf("%q", got)
	}
	for _, o := range []writing.Order{{Kind: writing.Letter}, {Kind: writing.Answer, Question: "Why  us?"}} {
		p, err := c.Start(o)
		if err == nil {
			err = d.Save(c.Job.ID, p)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err := d.Resume(context.Background(), c, c.Plan().Suggest(), false); err != nil {
		t.Fatal(err)
	}
	if got := shown(); len(got) != 3 || got[0] != "Resume to send: made 29 Dec 2026" || !strings.HasPrefix(got[1], "Cover letter: 29 Dec 2026, ") || !strings.HasPrefix(got[2], "“Why us?”: ") {
		t.Errorf("%q", got)
	}
	kinds := 0
	for _, x := range c.Items() {
		if x.Kind == writing.Answer {
			kinds++
		}
	}
	if kinds != 2 {
		t.Errorf("a form can have several questions, and %d are offered", kinds)
	}
	if f := c.AskRemove(&c.Pieces[0]); strings.Contains(f.Hint, "also deletes") {
		t.Errorf("there is no file yet: %q", f.Hint)
	}
}
