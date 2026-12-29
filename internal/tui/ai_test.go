package tui

import (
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
}

func (f *fakeAgent) ID() string      { return f.id }
func (f *fakeAgent) Name() string    { return f.name }
func (f *fakeAgent) Caution() string { return "Read this about " + f.name + " first." }
func (f *fakeAgent) Installed() bool { return !f.missing }
func (f *fakeAgent) Ask(ctx context.Context, _, _ string) ([]byte, error) {
	f.asked++
	if f.whileReading != nil {
		f.whileReading(ctx)
	}
	if f.answer != "" {
		return []byte(f.answer), f.err
	}
	return []byte(`{"languages":[{"name":"German","need":"required","quote":"Fluent German is a must."},{"name":"Dutch","need":"required","quote":"Dutch is needed"}]}`), f.err
}

func withAgents(t *testing.T, agents ...check.Agent) *person {
	t.Helper()
	p := sitDown(t, true)
	p.env.Agents = agents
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
	p.sees("Which AI should read the jobs?", "First AI", "Not found: Second AI", "nothing about you", "No AI, only quick checks")
	p.do("enter")
	p.sees("When should First AI read a job?", "Read this about First AI first.", "Only when I press a")
	if ai.asked > 0 {
		t.Fatal("it started before the user had chosen")
	}
	p.do("enter")
	p.sees("CAN'T APPLY", "Full check: an AI read the ad", "First AI read the job")
	p.misses("full check with AI")
	p.do("end")
	p.sees("the ad doesn't prove it", "Dutch")
	if got := p.profile().AI; !reflect.DeepEqual(got, profile.AI{Use: "one"}) || ai.asked != 1 {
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
	if p.sees("Press a for the full check"); ai.asked > 0 {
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
		p.sees("First AI is reading the job", "esc stop reading", "ASK FIRST")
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
	p.do("enter", "down", "enter", "down", "enter")
	p.sees("Saved.", "Second AI reads every job you check.")
	p.do("enter")
	p.sees("▌ Second AI")
	p.do("enter", "esc")
	p.sees("Which AI should read the jobs?")
	p.do("down", "enter")
	p.sees("Nobody, only quick checks.")
	if got := p.profile().AI; !reflect.DeepEqual(got, profile.AI{}) {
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
	p.do("esc", "esc", "p", "down", "down", "down", "down", "down", "down")
	p.sees("English isn't in this list.")
	p.do("enter", "english", "enter", "enter", "enter", "down", "down", "down", "enter", "enter")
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
	p.sees("I found no AI on this computer", "Not found: First AI")
	p.do("enter")
	p.sees("ASK FIRST", "Press a for the full check")
}

func TestAnotherAnswerKeepsTheAI(t *testing.T) {
	p := withAgents(t, &fakeAgent{id: "one", name: "First AI"})
	want := profile.AI{Use: "one", Always: true}
	p.choose(want)
	p.do("p", "down", "down", "enter", "france", "enter", "enter", "enter")
	if u := p.profile(); !reflect.DeepEqual(u.AI, want) || !strings.Contains(u.Country, "FR") {
		t.Errorf("%+v in %s", u.AI, u.Country)
	}
}
