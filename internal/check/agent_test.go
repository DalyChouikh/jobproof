package check

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/reading"
	"github.com/DalyChouikh/jobproof/internal/verdict"
)

type fakeAgent struct {
	id      string
	missing bool
	answer  string
	err     error
	prompt  string
	model   string // that it says it used
	state   Readiness
}

var twoModels = []Model{{ID: "big-2", Name: "Big 2", Usual: true}, {ID: "small-1", Name: "Small 1", About: "For quick answers"}, {ID: OwnChoice, Name: "Its own"}}

func (f *fakeAgent) ID() string      { return f.id }
func (f *fakeAgent) Name() string    { return "Fake " + f.id }
func (f *fakeAgent) Caution() string { return "" }
func (f *fakeAgent) Installed() bool { return !f.missing }
func (f *fakeAgent) Models() []Model { return twoModels }
func (f *fakeAgent) Setup() Setup {
	return Setup{Needs: "An account", Install: "get " + f.id, SignIn: f.id + " login"}
}
func (f *fakeAgent) Look(context.Context) Readiness { return f.state }
func (f *fakeAgent) Ask(_ context.Context, _, prompt, schema string) (*Answer, error) {
	f.prompt = prompt
	if schema != reading.Schema && schema != trialForm {
		return nil, errors.New("wrong schema")
	}
	return &Answer{Text: []byte(f.answer), Model: f.model}, f.err
}

func with(f *fakeAgent) *AI {
	ai := With(f, "")
	return &ai
}

const answer = `{"languages":[{"name":"German","level":null,"need":"required","quote":"Fluent German is a must"},
	{"name":"English","level":null,"need":"required","quote":"Good English skills"},
	{"name":"Dutch","level":null,"need":"required","quote":"Fluent Dutch is a must"}],
	"enrolment":null,"right_to_work":null,"start":null,"length":null,"unpaid":null,"kind":null,"experience":null,"degree":null,"skills":[],"area":null}`

func TestReadWithAnAgent(t *testing.T) {
	c, _ := checker(t)
	quick, err := c.Text(Pasted{Text: ad, Company: "Acme", Location: "Berlin, Germany"})
	if err != nil {
		t.Fatal(err)
	}
	if !quick.NeedsReading() {
		t.Fatal("a quick check needs no reading")
	}
	by := &fakeAgent{id: "a", answer: answer}
	full, err := c.Read(context.Background(), quick.Job.ID, with(by))
	if err != nil {
		t.Fatal(err)
	}
	if full.NeedsReading() || full.Verdict.Verdict != verdict.Cant {
		t.Errorf("got %+v", full.Verdict)
	}
	if len(full.Verdict.Dropped) != 1 || !strings.Contains(full.Verdict.Dropped[0].What, "Dutch") {
		t.Errorf("the ad says nothing about Dutch: %+v", full.Verdict.Dropped)
	}
	if !strings.Contains(by.prompt, "Fluent German is a must.") {
		t.Errorf("the prompt misses something:\n%s", by.prompt)
	}

	const how = "Full check: Fake a (Big 2) read the ad on "
	if !strings.HasPrefix(full.How(), how) || !strings.HasPrefix(quick.How(), "Quick check without AI") {
		t.Errorf("%q, %q", full.How(), quick.How())
	}

	again, err := c.Text(Pasted{Text: ad, Company: "Acme", Location: "Berlin, Germany"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(again.How(), how) {
		t.Errorf("it forgot who read the ad: %q", again.How())
	}
	if again.New || again.Verdict.Quick || again.Verdict.Verdict != verdict.Cant || len(again.Verdict.Dropped) != 1 {
		t.Errorf("checking the same text again forgot the AI's reading: %+v", again.Verdict)
	}
	changed, err := c.Text(Pasted{Text: strings.Replace(ad, "Fluent German is a must. ", "", 1), Title: "Backend Intern", Company: "Acme", Location: "Berlin, Germany"})
	if err != nil {
		t.Fatal(err)
	}
	if changed.New || !changed.NeedsReading() || changed.ReadBy != "" {
		t.Error("the text changed, so the old reading is no longer true")
	}
}

func TestTakesTheAnswerOutOfItsFence(t *testing.T) {
	for _, answer := range []string{`{"a":{"b":1}}`, "```json\n{\"a\":{\"b\":1}}\n```", "Here it is: {\"a\":{\"b\":1}} Good luck!"} {
		if got := string(object([]byte(answer))); got != `{"a":{"b":1}}` {
			t.Errorf("%q from %q", got, answer)
		}
	}
	if got := string(object([]byte("I can't } do { this"))); got != "I can't } do { this" {
		t.Errorf("%q", got)
	}
}

func TestReadKeepsTheQuickCheck(t *testing.T) {
	for want, by := range map[string]*fakeAgent{
		"no more today":        {id: "a", err: errors.New("no more today")},
		"didn't fill the form": {id: "a", answer: "Sorry, I can't."},
	} {
		c, _ := checker(t)
		quick, err := c.Text(Pasted{Text: ad, Company: "Acme"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c.Read(context.Background(), quick.Job.ID, with(by)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("got %v, want %q", err, want)
		}
		again, err := c.Text(Pasted{Text: ad, Company: "Acme"})
		if err != nil || !again.Verdict.Quick || again.Verdict.Verdict != quick.Verdict.Verdict {
			t.Errorf("the quick check changed: %+v, %v", again, err)
		}
	}
}

func TestReadNeedsAJob(t *testing.T) {
	c, _ := checker(t)
	if _, err := c.Read(context.Background(), 7, with(&fakeAgent{id: "a"})); err == nil {
		t.Error("read a job that isn't there")
	}
}

func TestChoose(t *testing.T) {
	gone, here := &fakeAgent{id: "gone", missing: true}, &fakeAgent{id: "here"}
	both := []Agent{gone, here}
	for id, want := range map[string]string{"": "", "here": "", "gone": "can't find Fake gone", "other": "use one of: gone, here"} {
		a, err := Choose(both, id, nil)
		if want == "" && (err != nil || a.Agent != Agent(here)) {
			t.Errorf("%q: got %v, %v", id, a, err)
		}
		if want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("%q: got %v, want %q", id, err, want)
		}
	}
	if _, err := Choose([]Agent{gone}, "", nil); err == nil || !strings.Contains(err.Error(), "Install Fake gone") {
		t.Errorf("got %v", err)
	}
	if _, err := Choose(nil, "", nil); err == nil {
		t.Error("chose from nothing")
	}
}

func TestTheModelIsNamed(t *testing.T) {
	for _, x := range []struct{ saved, used, before, after string }{
		{"", "", "Fake a (Big 2)", "Fake a (Big 2)"},
		{"small-1", "small-1", "Fake a (Small 1)", "Fake a (Small 1)"},
		{"small-1", "big-2", "Fake a (Small 1)", "Fake a (Big 2)"},
		{"new-3", "", "Fake a (New 3)", "Fake a (New 3)"},
		{OwnChoice, "", "Fake a", "Fake a"},
		{OwnChoice, "small-1", "Fake a", "Fake a (Small 1)"},
	} {
		ai, err := Choose([]Agent{&fakeAgent{id: "a", model: x.used}}, "a", map[string]string{"a": x.saved, "b": "big-2"})
		if err != nil {
			t.Fatal(err)
		}
		_, by, err := ai.Ask(context.Background(), "", reading.Schema)
		if err != nil || ai.Label() != x.before || by != x.after {
			t.Errorf("%+v: %q, then %q, %v", x, ai.Label(), by, err)
		}
	}
	if m := ModelNamed(&fakeAgent{}, "small 1"); m.ID != "small-1" {
		t.Errorf("%+v", m)
	}
}

func TestTheUsualModelIsNotWrittenDown(t *testing.T) {
	a := &fakeAgent{id: "a"}
	saved := Remember(profile.AI{Use: "a"}, With(a, "small-1"))
	if saved.Models["a"] != "small-1" || saved.Use != "a" {
		t.Errorf("%+v", saved)
	}
	if again := Remember(saved, With(a, "Big 2")); len(again.Models) != 0 || saved.Models["a"] != "small-1" {
		t.Errorf("%+v, and before %+v", again, saved)
	}
}
