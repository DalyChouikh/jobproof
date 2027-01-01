package setup

import (
	"strings"
	"testing"

	"github.com/DalyChouikh/jobproof/internal/ask"
	"github.com/DalyChouikh/jobproof/internal/profile"
)

func begin(t *testing.T, s *Session) *Interview {
	t.Helper()
	i, err := s.Interview()
	if err != nil {
		t.Fatal(err)
	}
	return i
}

func take(t *testing.T, i *Interview, answers ...string) {
	t.Helper()
	for _, a := range answers {
		if err := i.Take(strings.Split(a, ",")); err != nil {
			t.Fatalf("%s: %v", a, err)
		}
	}
}

func asks(t *testing.T, i *Interview, question string) {
	t.Helper()
	if f := i.Field(); f == nil || f.Ask != question {
		t.Fatalf("asks %+v, want %q", f, question)
	}
}

func TestInterviewGoesOnAndBack(t *testing.T) {
	s := open(t)
	i := begin(t, s)
	asks(t, i, "Where is your resume?")
	if at, of := i.Step(); !i.First() || at != 1 || of != len(Questions()) || !strings.HasPrefix(i.Greeting(), "Hello!") {
		t.Errorf("%d of %d: %q", at, of, i.Greeting())
	}
	if i.Back() {
		t.Error("went back from the first question")
	}
	take(t, i, noFile)
	asks(t, i, "What are you looking for?")
	if i.First() || i.Greeting() != "" {
		t.Error("the second question is like the first")
	}
	if err := i.Take(nil); err == nil {
		t.Error("took no answer")
	}
	take(t, i, profile.Job, "TN")
	asks(t, i, "Where can you already work without a permit?")
	take(t, i, "TN")
	asks(t, i, "Is that right?")
	if i.Understood() == "" || s.Profile().Country != "" {
		t.Errorf("understood %q, saved %q", i.Understood(), s.Profile().Country)
	}
	if !i.Back() || i.Understood() != "" {
		t.Error("stays with what it understood")
	}
	asks(t, i, "Where can you already work without a permit?")
	take(t, i, "TN", ask.No)
	asks(t, i, "Where do you live?")
	if f := i.Field(); len(f.Picked) != 1 || f.Picked[0] != "TN" {
		t.Errorf("forgot the answer: %v", f.Picked)
	}
	take(t, i, "FR", "FR", ask.Yes)
	if s.Profile().Country != "FR" {
		t.Errorf("%+v", s.Profile())
	}
	for i.Back() {
	}
	asks(t, i, "Where is your resume?")
	if begin(t, s).Greeting() == "" {
		t.Error("doesn't greet a user who comes back")
	}
}

func TestInterviewStopsForWhatItFound(t *testing.T) {
	s := open(t)
	i := begin(t, s)
	take(t, i, giveFile)
	if err := i.Take([]string{"/nowhere/cv.pdf"}); err == nil {
		t.Fatal("took a file that isn't there")
	}
	asks(t, i, "Which file is it?")
	take(t, i, latex)
	if i.Field() != nil || !i.Found() {
		t.Fatalf("goes on with %+v", i.Field())
	}
	if f := s.AskFound(false); len(f.Options) != 1 || s.Opens() != OpenQuestions {
		t.Errorf("%+v, opens %s", f.Options, s.Opens())
	}
	if said, err := s.Settle(SaveFound); err != nil || said != "Saved." || len(s.Profile().Skills) == 0 {
		t.Errorf("%q, %v", said, err)
	}
	if err := i.Continue(); err != nil || i.Found() {
		t.Error(err)
	}
	asks(t, i, "What are you looking for?")
	if _, err := s.Settle(LetAIRead); err == nil {
		t.Error("settled something that it can't do")
	}
}

func TestChangeAsksOneQuestion(t *testing.T) {
	s := open(t)
	i, err := s.Change("looking")
	if err != nil {
		t.Fatal(err)
	}
	if at, of := i.Step(); at+of > 0 || i.Back() || !i.First() || i.Greeting() != "" {
		t.Errorf("%d of %d, %q", at, of, i.Greeting())
	}
	take(t, i, profile.Job)
	if i.Field() != nil || i.Found() || s.Profile().Looking != profile.Job {
		t.Errorf("%+v", i.Field())
	}
	if _, err := s.Change("nothing"); err == nil {
		t.Error("asks something that isn't a question")
	}
}

func TestAChangeKeepsWhatAnotherWindowSaved(t *testing.T) {
	one := open(t)
	two, err := Open(one.Dir(), one.now)
	if err != nil {
		t.Fatal(err)
	}
	first, second := begin(t, one), begin(t, two)
	take(t, first, noFile, profile.Job, "TN", "TN", ask.Yes)
	take(t, second, noFile)
	now, err := Open(one.Dir(), one.now)
	if err != nil {
		t.Fatal(err)
	}
	if p := now.Profile(); p.Country != "TN" || p.Looking != profile.Job || !now.done("home") {
		t.Errorf("%+v", p)
	}
	asks(t, second, "What is the first month you can start?")
}
