package check

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DalyChouikh/jobproof/internal/posting"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/reading"
	"github.com/DalyChouikh/jobproof/internal/source"
	"github.com/DalyChouikh/jobproof/internal/store"
	"github.com/DalyChouikh/jobproof/internal/verdict"
)

const ad = `Backend Intern
You write services in Go with Docker, in a small team that shares what it knows.
Fluent German is a must. Good English skills.
Duration: 6 months. Start: March 2027.`

func now() time.Time { return time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC) }

func checker(t *testing.T) (*Checker, string) {
	t.Helper()
	dir := t.TempDir()
	p := &profile.Profile{
		Looking: profile.Internship, Country: "TN", WorkIn: []string{"TN"}, Places: []string{"DE"}, Areas: []string{"backend"},
		Languages: []profile.Language{{Name: "English", Level: "B2"}}, Skills: []string{"Go"}, Rules: profile.DefaultRules(),
	}
	if err := p.Save(dir); err != nil {
		t.Fatal(err)
	}
	empty := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<html><body><div id="root"></div></body></html>`))
	}))
	t.Cleanup(empty.Close)
	r := source.New("test")
	r.Now, r.Base = now, map[string]string{"empty.example.com": empty.URL}
	c, err := New(dir, r, now)
	if err != nil {
		t.Fatal(err)
	}
	return c, dir
}

func TestNewNeedsASetup(t *testing.T) {
	if _, err := New(t.TempDir(), source.New("test"), now); !errors.Is(err, profile.ErrNone) {
		t.Fatalf("got %v, want profile.ErrNone", err)
	}
}

func TestLinkSaysWhyAPageCantBeRead(t *testing.T) {
	c, _ := checker(t)
	_, err := c.Link(context.Background(), "https://empty.example.com/careers/1")
	var unreadable *UnreadableError
	if !errors.As(err, &unreadable) {
		t.Fatalf("got %v, want an UnreadableError", err)
	}
	if unreadable.URL != "https://empty.example.com/careers/1" || unreadable.Reason == "" {
		t.Errorf("got %+v", unreadable)
	}
}

func TestTextRefusesWhatIsNoAd(t *testing.T) {
	c, _ := checker(t)
	if _, err := c.Text(Pasted{Text: "Backend Intern"}); err == nil {
		t.Error("a title alone was accepted as a job ad")
	}
	if _, err := c.Text(Pasted{Text: ad, Link: "ftp://acme.example.com/1"}); err == nil {
		t.Error("a link that isn't a web link was accepted")
	}
}

func TestCheckThenJudge(t *testing.T) {
	c, dir := checker(t)
	quick, err := c.Text(Pasted{Text: ad, Company: "Acme", Location: "Berlin, Germany", SeenOpen: true})
	if err != nil {
		t.Fatal(err)
	}
	if !quick.New || !quick.Verdict.Quick || quick.Posting.Title != "Backend Intern" || quick.Posting.Status != posting.Open {
		t.Errorf("quick check: %+v", quick.Assessment)
	}
	if quick.Verdict.Verdict == verdict.Cant {
		t.Error("a quick check said no because of a language")
	}

	full, err := c.Judge(quick.Job.ID, &reading.Reading{
		Languages: []reading.Language{{Name: "German", Level: "C1", Need: "required", Quote: "Fluent German is a must."}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if full.New || full.Job.ID != quick.Job.ID || full.Verdict.Quick || full.Verdict.Verdict != verdict.Cant {
		t.Errorf("judged: new %v, job %d, verdict %+v", full.New, full.Job.ID, full.Verdict)
	}

	st, err := store.Open(dir, now)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	j, err := st.Get(full.Job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(j.Result), "small team") {
		t.Error("the ad's text is stored twice")
	}
	a, ok := Stored(j)
	if !ok || a.Verdict.Verdict != verdict.Cant || !strings.Contains(a.Posting.Text, "small team") {
		t.Errorf("stored: %v %+v", ok, a)
	}
}

func TestJudgeNeedsACheckedJob(t *testing.T) {
	c, dir := checker(t)
	st, err := store.Open(dir, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.Import([]byte(`{"jobs":[{"id":"a","company":"Acme","role":"Intern","status":"Applied"}]}`), source.Clean); err != nil {
		t.Fatal(err)
	}
	st.Close()
	if _, err := c.Judge(1, &reading.Reading{}); err == nil {
		t.Error("a job without a text was judged")
	}
}
