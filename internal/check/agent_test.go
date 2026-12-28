package check

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/DalyChouikh/jobproof/internal/reading"
	"github.com/DalyChouikh/jobproof/internal/verdict"
)

type fakeAgent struct {
	id      string
	missing bool
	answer  string
	err     error
	prompt  string
}

func (f *fakeAgent) ID() string      { return f.id }
func (f *fakeAgent) Name() string    { return "Fake " + f.id }
func (f *fakeAgent) Caution() string { return "" }
func (f *fakeAgent) Installed() bool { return !f.missing }
func (f *fakeAgent) Ask(_ context.Context, prompt, schema string) ([]byte, error) {
	f.prompt = prompt
	if schema != reading.Schema {
		return nil, errors.New("wrong schema")
	}
	return []byte(f.answer), f.err
}

const answer = `{"languages":[{"name":"German","level":null,"need":"required","quote":"Fluent German is a must"},
	{"name":"English","level":null,"need":"required","quote":"Good English skills"},
	{"name":"Dutch","level":null,"need":"required","quote":"Fluent Dutch is a must"}],
	"enrolment":null,"right_to_work":null,"start":null,"length":null,"unpaid":null,"area":"backend","fit":null}`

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
	full, err := c.Read(context.Background(), quick.Job.ID, by)
	if err != nil {
		t.Fatal(err)
	}
	if full.NeedsReading() || full.Verdict.Verdict != verdict.Cant {
		t.Errorf("got %+v", full.Verdict)
	}
	if len(full.Verdict.Dropped) != 1 || !strings.Contains(full.Verdict.Dropped[0].What, "Dutch") {
		t.Errorf("the ad says nothing about Dutch: %+v", full.Verdict.Dropped)
	}
	if !strings.Contains(by.prompt, "Fluent German is a must.") || !strings.Contains(by.prompt, "knows: Go\n") {
		t.Errorf("the prompt misses something:\n%s", by.prompt)
	}
	if strings.Contains(by.prompt, "Tunisia") {
		t.Error("the AI doesn't need to know where the user lives")
	}

	again, err := c.Text(Pasted{Text: ad, Company: "Acme", Location: "Berlin, Germany"})
	if err != nil {
		t.Fatal(err)
	}
	if again.New || again.Verdict.Quick || again.Verdict.Verdict != verdict.Cant || len(again.Verdict.Dropped) != 1 {
		t.Errorf("checking the same text again forgot the AI's reading: %+v", again.Verdict)
	}
	changed, err := c.Text(Pasted{Text: strings.Replace(ad, "Fluent German is a must. ", "", 1), Title: "Backend Intern", Company: "Acme", Location: "Berlin, Germany"})
	if err != nil {
		t.Fatal(err)
	}
	if changed.New || !changed.NeedsReading() {
		t.Error("the text changed, so the old reading is no longer true")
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
		if _, err := c.Read(context.Background(), quick.Job.ID, by); err == nil || !strings.Contains(err.Error(), want) {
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
	if _, err := c.Read(context.Background(), 7, &fakeAgent{id: "a"}); err == nil {
		t.Error("read a job that isn't there")
	}
}

func TestChoose(t *testing.T) {
	gone, here := &fakeAgent{id: "gone", missing: true}, &fakeAgent{id: "here"}
	both := []Agent{gone, here}
	for id, want := range map[string]string{"": "", "here": "", "gone": "can't find Fake gone", "other": "use one of: gone, here"} {
		a, err := Choose(both, id)
		if want == "" && (err != nil || a != Agent(here)) {
			t.Errorf("%q: got %v, %v", id, a, err)
		}
		if want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("%q: got %v, want %q", id, err, want)
		}
	}
	if _, err := Choose([]Agent{gone}, ""); err == nil || !strings.Contains(err.Error(), "Install Fake gone") {
		t.Errorf("got %v", err)
	}
	if _, err := Choose(nil, ""); err == nil {
		t.Error("chose from nothing")
	}
}
