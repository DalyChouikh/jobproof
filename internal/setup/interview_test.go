package setup

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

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
	if !i.First() || !strings.HasPrefix(i.Greeting(), "Hello!") {
		t.Errorf("%q", i.Greeting())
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
	take(t, i, profile.Job, "backend", "FR", "3", "2027-02")
	asks(t, i, "And the last month you could start?")
	if s.Profile().Start.From != "" {
		t.Error("saved half an answer")
	}
	if !i.Back() {
		t.Error("can't go back in a question")
	}
	asks(t, i, "What is the first month you can start?")
	if f := i.Field(); !slices.Equal(f.Picked, []string{"2027-02"}) {
		t.Errorf("forgot the answer: %v", f.Picked)
	}
	take(t, i, "2027-03", "2027-04")
	if s.Profile().Start.From != "2027-03" {
		t.Errorf("%+v", s.Profile())
	}
	want := []Stage{{string(Papers), 1, 1}, {string(Wanted), 5, 7}, {string(You), 0, 6}, {"AI", 0, 1}}
	if got := i.Stages(); !slices.Equal(got, want) {
		t.Errorf("%+v, want %+v", got, want)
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
	if got := i.Stages()[:2]; got[0] != (Stage{string(Papers), 1, 2}) || got[1].At != 0 {
		t.Errorf("counts what it found to %+v", got)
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
	if i.Stages() != nil || i.Back() || !i.First() || i.Greeting() != "" {
		t.Errorf("%+v, %q", i.Stages(), i.Greeting())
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
	take(t, first, noFile, profile.Job, "backend", "FR")
	take(t, second, noFile)
	now, err := Open(one.Dir(), one.now)
	if err != nil {
		t.Fatal(err)
	}
	if p := now.Profile(); !slices.Equal(p.Places, []string{"FR"}) || p.Looking != profile.Job || !now.done("places") {
		t.Errorf("%+v", p)
	}
	asks(t, second, "How many days a week could you work in the office?")
}

func TestKeepsTheResumeThatWasMoved(t *testing.T) {
	s := open(t)
	s.p.Resumes = []profile.Resume{{Name: "CV Backend.pdf", Path: filepath.Join(t.TempDir(), "CV Backend.pdf"), Skills: []string{"Go"}}}
	if err := s.p.Save(s.dir); err != nil {
		t.Fatal(err)
	}
	i, err := s.Review("")
	if err != nil {
		t.Fatal(err)
	}
	asks(t, i, "Which resume should I use?")
	if f := i.Field(); f.Options[0].Label != "Keep CV Backend.pdf" || !slices.Equal(f.Picked, []string{f.Options[0].Value}) {
		t.Errorf("%+v", f)
	}
	take(t, i, keepFiles)
	asks(t, i, "What are you looking for?")
	if kept := s.Profile().Resumes; len(kept) != 1 || !slices.Equal(kept[0].Skills, []string{"Go"}) {
		t.Errorf("%+v", kept)
	}
}

func TestReviewAsksEverythingAgain(t *testing.T) {
	s := open(t)
	take(t, begin(t, s), noFile, profile.Job, "backend", "FR", "3")
	i, err := s.Review("")
	if err != nil {
		t.Fatal(err)
	}
	asks(t, i, "Where is your resume?")
	take(t, i, noFile)
	asks(t, i, "What are you looking for?")
	if f := i.Field(); !slices.Equal(f.Picked, []string{profile.Job}) || i.First() {
		t.Errorf("%+v", f)
	}
	if i, err = s.Review("areas"); err != nil {
		t.Fatal(err)
	}
	asks(t, i, "Where do you want to work?")
	if i, err = s.Review("links"); err != nil || i.Field() != nil {
		t.Errorf("%+v, %v", i.Field(), err)
	}
}
