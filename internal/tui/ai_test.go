package tui

import (
	"cmp"
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/profile"
)

const link = "https://acme.example.com/jobs/1"

type fakeAgent struct {
	id, name     string
	missing      bool
	err          error
	whileReading func(context.Context)
	answer       string
	asked        int
	model        string // of the last question
	state        check.Readiness
}

func (f *fakeAgent) ID() string      { return f.id }
func (f *fakeAgent) Name() string    { return f.name }
func (f *fakeAgent) Caution() string { return "Read this about " + f.name + " first." }
func (f *fakeAgent) Installed() bool { return !f.missing }
func (f *fakeAgent) Models() []check.Model {
	return []check.Model{{ID: "big-2", Name: "Big 2", Usual: true}, {ID: "small-1", Name: "Small 1", About: "For quick answers"}, {ID: check.OwnChoice, Name: "Its own"}}
}

func (f *fakeAgent) Look(context.Context) check.Readiness { return cmp.Or(f.state, check.Ready) }
func (f *fakeAgent) Setup() check.Setup {
	return check.Setup{Needs: "An account", Page: "https://ai.example.com", Open: "Open a terminal.", Install: "get " + f.id, SignIn: f.id + " login"}
}
func (f *fakeAgent) Ask(ctx context.Context, model, _, _ string) (*check.Answer, error) {
	f.asked++
	f.model = model
	if f.whileReading != nil {
		f.whileReading(ctx)
	}
	if f.answer != "" {
		return &check.Answer{Text: []byte(f.answer)}, f.err
	}
	return &check.Answer{Text: []byte(`{"languages":[{"name":"German","need":"required","quote":"Fluent German is a must."},{"name":"Dutch","need":"required","quote":"Dutch is needed"}]}`)}, f.err
}

func withAgents(t *testing.T, agents ...check.Agent) *person {
	t.Helper()
	p := sitDown(t, true)
	p.env.Desk.Agents = agents
	p.open()
	return p
}

func (p *person) choose(ai profile.AI) {
	p.t.Helper()
	u := p.profile()
	u.AI = ai
	if err := u.Save(p.env.Dir); err != nil {
		p.t.Fatal(err)
	}
}

func TestFullCheck(t *testing.T) {
	ai := &fakeAgent{id: "one", name: "First AI"}
	p := withAgents(t, ai, &fakeAgent{id: "two", name: "Second AI", missing: true})
	p.do("c", link, "enter")
	p.sees("ASK FIRST", "Press a for the full check", "a full check with AI")
	p.do("a")
	p.sees("Which AI should read the jobs?", "First AI (Big 2)  Ready", "Second AI  Not installed. Needs: An account", "nothing about you", "No AI, only quick checks")
	p.do("enter")
	p.sees("Which model should First AI use?", "Big 2  Suggested", "Small 1  For quick answers", "Its own")
	p.do("enter")
	p.sees("When should First AI (Big 2) read a job?", "Read this about First AI first.", "Only when I ask for it")
	p.do("esc")
	p.sees("Which model should First AI use?")
	p.do("enter")
	if ai.asked > 0 {
		t.Fatal("it started before the user had chosen")
	}
	p.do("enter")
	p.sees("CAN'T APPLY", "Full check: First AI (Big 2) read the ad on 28 Dec 2026", "First AI (Big 2) read the job")
	p.misses("full check with AI")
	p.do("end")
	p.sees("the ad doesn't prove it", "Dutch")
	if got := p.profile().AI; got.Use != "one" || got.Always || len(got.Models) != 0 || ai.asked != 1 || ai.model != "big-2" {
		t.Errorf("saved %+v, asked %d times", got, ai.asked)
	}
	p.do("r")
	p.sees("CAN'T APPLY", "Checked again")
	if ai.asked != 1 {
		t.Error("the same ad was read twice")
	}
}

func TestFullCheckAfterEveryCheck(t *testing.T) {
	ai := &fakeAgent{id: "one", name: "First AI"}
	p := withAgents(t, ai)
	p.track(check.Pasted{Text: ad, Company: "Tailspin"})
	p.choose(profile.AI{Use: "one", Always: true})
	p.do("enter")
	if p.sees("Press a for the full check with First AI"); ai.asked > 0 {
		t.Error("only looking at a job started the AI")
	}
	p.do("esc", "c", link, "enter")
	p.sees("CAN'T APPLY", "Full check")
}

func TestReadingCanBeStopped(t *testing.T) {
	ai := &fakeAgent{id: "one", name: "First AI", err: context.Canceled}
	p := withAgents(t, ai)
	p.choose(profile.AI{Use: "one"})
	p.do("c", link, "enter")
	ai.whileReading = func(ctx context.Context) {
		p.sees("First AI (Big 2) is reading the job", "esc stop reading", "ASK FIRST")
		p.do("esc")
		if ctx.Err() == nil {
			t.Error("the AI wasn't stopped")
		}
	}
	p.do("a")
	p.sees("Stopped. The quick check stays.", "ASK FIRST", "Press a for the full check")
	p.misses("canceled")
}

func TestReadingGoesOnUnderAnotherScreen(t *testing.T) {
	ai := &fakeAgent{id: "one", name: "First AI"}
	p := withAgents(t, ai)
	p.choose(profile.AI{Use: "one"})
	p.do("c", link, "enter")
	ai.whileReading = func(context.Context) { p.do("s") }
	p.do("a", "esc")
	p.sees("CAN'T APPLY", "Full check")
}

func TestReadingFails(t *testing.T) {
	p := withAgents(t, &fakeAgent{id: "one", name: "First AI", err: errors.New("First AI hit its limit")})
	p.choose(profile.AI{Use: "one"})
	p.do("c", link, "enter", "a")
	p.sees("First AI hit its limit.", "ASK FIRST", "Press a for the full check")
}

func TestQuitStopsTheAI(t *testing.T) {
	ai := &fakeAgent{id: "one", name: "First AI"}
	p := withAgents(t, ai)
	p.choose(profile.AI{Use: "one"})
	p.do("c", link, "enter")
	started, stopped := make(chan struct{}), false
	ai.whileReading = func(ctx context.Context) {
		close(started)
		<-ctx.Done()
		stopped = true
	}
	j := p.app.top().(*job)
	r := j.read()
	go func() {
		for _, c := range batch(r) {
			c()
		}
	}()
	<-started
	if j.quit(); !stopped {
		t.Error("the app closed before the AI had stopped")
	}
}

func TestChooseTheAIInTheProfile(t *testing.T) {
	p := withAgents(t, &fakeAgent{id: "one", name: "First AI"}, &fakeAgent{id: "two", name: "Second AI"})
	p.do("p", "up")
	p.sees("AI", "Nobody, only quick checks.")
	p.do("enter", "down", "enter", "down", "enter", "down", "enter")
	p.sees("Shall I test Second AI (Small 1)?")
	p.do("down", "enter")
	p.sees("Saved.", "Second AI (Small 1) reads every job you check.")
	if got := p.profile().AI; got.Models["two"] != "small-1" {
		t.Errorf("%+v", got)
	}
	p.do("enter")
	p.sees("▌ Second AI (Small 1)")
	p.do("enter")
	p.sees("▌ Small 1")
	p.do("esc")
	p.sees("Which AI should read the jobs?")
	p.do("down", "enter")
	p.sees("Nobody, only quick checks.")
	if got := p.profile().AI; got.Use != "" || got.Models["two"] != "small-1" {
		t.Errorf("%+v", got)
	}
}

func TestForgettingEnglishDoesNotRefuseTheJob(t *testing.T) {
	ai := &fakeAgent{id: "one", name: "First AI", answer: `{"languages":[{"name":"English","need":"required","quote":"Good English skills."},{"name":"German","need":"plus","quote":"Fluent German is a must."}]}`}
	p := withAgents(t, ai)
	u := p.profile()
	u.AI, u.Languages = profile.AI{Use: "one"}, []profile.Language{{Name: "French", Level: "B1"}}
	if err := u.Save(p.env.Dir); err != nil {
		t.Fatal(err)
	}
	p.do("c", link, "enter", "a")
	p.sees("ASK FIRST", "English, which isn't in your profile", "add it there")
	p.do("end")
	p.sees("Score", "Language  8/15", "It can't go over 65, because the language isn't settled.", "checked ask first")
	p.do("esc", "esc", "p")
	p.pick("Languages")
	p.do("english", "enter", "enter", "enter", "down", "down", "down", "enter")
	p.sees("You speak French (B1) and English")
	p.do("esc", "enter", "r")
	p.sees("CAN APPLY", "It asks for English; yours is", "Full check")
	if ai.asked != 1 {
		t.Errorf("asked the AI %d times", ai.asked)
	}
}

func TestNoAIOnTheComputer(t *testing.T) {
	p := withAgents(t, &fakeAgent{id: "one", name: "First AI", missing: true})
	p.do("c", link, "enter", "a")
	p.sees("First AI  Not installed")
	p.do("down", "enter")
	p.sees("ASK FIRST", "Press a for the full check")
}

func TestAnotherAnswerKeepsTheAI(t *testing.T) {
	p := withAgents(t, &fakeAgent{id: "one", name: "First AI"})
	want := profile.AI{Use: "one", Always: true, Models: map[string]string{"one": "small-1"}}
	p.choose(want)
	p.do("p")
	p.pick("Where you live")
	p.do("france", "enter", "enter")
	if u := p.profile(); !reflect.DeepEqual(u.AI, want) || !strings.Contains(u.Country, "FR") {
		t.Errorf("%+v in %s", u.AI, u.Country)
	}
}
