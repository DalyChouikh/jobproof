package search

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/order"
	"github.com/DalyChouikh/jobproof/internal/posting"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/score"
	"github.com/DalyChouikh/jobproof/internal/source"
	"github.com/DalyChouikh/jobproof/internal/source/sourcetest"
	"github.com/DalyChouikh/jobproof/internal/store"
	"github.com/DalyChouikh/jobproof/internal/verdict"
)

const text = "You write services in Go with Docker, and you test them with the team. You document what you build and show it to others. "

// desk is a user with a profile and two invented job sites that count their visitors.
type desk struct {
	*testing.T
	dir    string
	clock  time.Time
	reader *source.Reader
	asked  map[string]*atomic.Int32
	lists  map[string]string // by host
}

func sitDown(t *testing.T) *desk {
	t.Helper()
	d := &desk{t, t.TempDir(), time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC), source.New("test"), map[string]*atomic.Int32{}, map[string]string{"himalayas.app": `{"jobs":[]}`, "jobicy.com": `{"jobs":[]}`}}
	u := &profile.Profile{
		Looking: profile.Internship, Country: "TN", WorkIn: []string{"TN"}, Places: []string{"remote"}, Areas: []string{"backend"}, Degree: "bachelor",
		Length: profile.Length{Min: 4, Max: 6}, Languages: []profile.Language{{Name: "English", Level: "B2"}}, Skills: []string{"Go", "Docker"}, Rules: profile.DefaultRules(),
	}
	if err := u.Save(d.dir); err != nil {
		t.Fatal(err)
	}
	sites := sourcetest.Sites{}
	for host := range d.lists {
		d.asked[host] = new(atomic.Int32)
		sites[host] = http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
			d.asked[host].Add(1)
			if d.lists[host] == "" {
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}
			if q.URL.Query().Get("page") > "1" {
				_, _ = w.Write([]byte(`{"jobs":[]}`))
				return
			}
			_, _ = w.Write([]byte(d.lists[host]))
		})
	}
	d.reader.Now, d.reader.Client.Transport = d.now, sites
	return d
}

func (d *desk) now() time.Time { return d.clock }

func (d *desk) search() *Result {
	d.Helper()
	s, err := New(d.dir, d.reader, d.now)
	if err != nil {
		d.Fatal(err)
	}
	r, err := s.Run(context.Background(), func([]Report) {})
	if err != nil {
		d.Fatal(err)
	}
	return r
}

func himalayas(jobs ...string) string { return `{"jobs":[` + strings.Join(jobs, ",") + `]}` }

func job(company, title, more string) string {
	slug := strings.ToLower(strings.ReplaceAll(company+"/jobs/"+title, " ", "-"))
	return fmt.Sprintf(`{"title":%q,"companyName":%q,"employmentType":"Intern","description":"<p>%s</p>","pubDate":1798300000,"applicationLink":"https://himalayas.app/companies/%s?utm_source=api"}`, title, company, text+more, slug)
}

func names(jobs []check.Assessment) string {
	var out []string
	for _, a := range jobs {
		out = append(out, a.Posting.Company+" "+string(a.Verdict.Verdict))
	}
	return strings.Join(out, ", ")
}

func TestTheBestComeFirst(t *testing.T) {
	d := sitDown(t)
	d.lists["himalayas.app"] = himalayas(
		job("Acme", "Backend Intern", "Duration: 12 months."),
		job("Contoso", "Backend Intern", "Fluent German is a must."),
		job("Fabrikam", "Backend Intern", "Duration: 6 months."),
	)
	r := d.search()
	if got, want := names(r.Jobs), "Fabrikam can_apply, Contoso ask_first, Acme cant_apply"; got != want {
		t.Errorf("%s, want %s", got, want)
	}
	if len(r.Reports) != 2 || !r.Reports[0].Done || r.Reports[0].Jobs != 3 {
		t.Errorf("%+v", r.Reports)
	}
}

func TestOldJobsComeLast(t *testing.T) {
	job := func(company, posted string, points int) check.Assessment {
		return check.Assessment{Posting: &posting.Posting{Company: company, PostedOn: posted}, Verdict: verdict.Result{Verdict: verdict.Can}, Score: score.Score{Total: points}}
	}
	r := &Result{Since: "2026-09-29", Jobs: []check.Assessment{job("Acme", "2026-02-01", 95), job("Contoso", "2026-12-20", 60), job("Fabrikam", "2026-11-20", 70)}}
	for by, want := range map[order.By]string{order.Best: "Fabrikam Contoso Acme", order.Newest: "Contoso Fabrikam Acme", order.Score: "Acme Fabrikam Contoso"} {
		r.Sort(by)
		if got := strings.ReplaceAll(strings.ReplaceAll(names(r.Jobs), " can_apply", ""), ",", ""); got != want || r.Order != by {
			t.Errorf("%s: %s, want %s", by, got, want)
		}
	}
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	for posted, want := range map[string]string{"2026-02-01": "11 months old, still open", "2026-12-20": "8 days old", "": ""} {
		if got := r.Age(&posting.Posting{PostedOn: posted}, now); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

func TestKnownAndClosedJobsAreLeftOut(t *testing.T) {
	d := sitDown(t)
	d.lists["himalayas.app"] = himalayas(job("Acme", "Backend Intern", ""), job("Contoso", "Backend Intern", ""), job("Fabrikam", "Backend Intern", "Apply by 1 December 2026."), job("Tailspin", "Backend Intern", ""))
	first := d.search()
	c, err := check.New(d.dir, d.reader, d.now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Keep(first.Jobs[0].Posting); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Take(first.Jobs[1].Posting, store.Skipped, ""); err != nil {
		t.Fatal(err)
	}
	if r := d.search(); len(r.Jobs) != 1 || r.Known != 2 || r.Closed != 1 {
		t.Errorf("%d jobs, %d known, %d closed", len(r.Jobs), r.Known, r.Closed)
	}
}

func TestASiteIsAskedOnceAnHour(t *testing.T) {
	d := sitDown(t)
	d.lists["himalayas.app"], d.lists["jobicy.com"] = himalayas(job("Acme", "Backend Intern", "")), ""
	first := d.search()
	if first.Reports[1].Problem == "" {
		t.Fatal("the refusal isn't told")
	}
	asked := d.asked["himalayas.app"].Load()
	d.clock = d.clock.Add(50 * time.Minute)
	again := d.search()
	if len(again.Jobs) != 1 || d.asked["himalayas.app"].Load() != asked || !again.At.Equal(first.At) {
		t.Errorf("%d jobs, %d questions after %d, from %s", len(again.Jobs), d.asked["himalayas.app"].Load(), asked, again.At)
	}
	if d.asked["jobicy.com"].Load() != 2 {
		t.Error("the site that refused isn't asked again")
	}
	d.clock = d.clock.Add(11 * time.Minute)
	if d.search(); d.asked["himalayas.app"].Load() == asked {
		t.Error("an old answer is used")
	}
}

func TestLast(t *testing.T) {
	d := sitDown(t)
	last := func() *Result {
		s, err := New(d.dir, d.reader, d.now)
		if err != nil {
			t.Fatal(err)
		}
		r, err := s.Last()
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if r := last(); r != nil {
		t.Fatalf("nothing was searched yet: %+v", r)
	}
	d.lists["himalayas.app"] = himalayas(job("Acme", "Backend Intern", ""), job("Contoso", "Backend Intern", ""))
	found := d.search()
	asked := d.asked["himalayas.app"].Load()
	d.clock = d.clock.Add(5 * time.Hour)
	r := last()
	if r == nil || len(r.Jobs) != len(found.Jobs) || len(r.Jobs) == 0 || d.now().Sub(r.At) != 5*time.Hour || len(r.Reports) != len(found.Reports) {
		t.Fatalf("%+v", r)
	}
	if d.asked["himalayas.app"].Load() != asked {
		t.Error("it must not ask a site")
	}
}

func TestANewWishIsANewSearch(t *testing.T) {
	d := sitDown(t)
	d.search()
	asked := d.asked["himalayas.app"].Load()
	u, err := profile.Load(d.dir)
	if err != nil {
		t.Fatal(err)
	}
	u.Areas = []string{"frontend"}
	if err := u.Save(d.dir); err != nil {
		t.Fatal(err)
	}
	if d.search(); d.asked["himalayas.app"].Load() == asked {
		t.Error("the answer to another wish is used")
	}
}

func TestWithoutDoubles(t *testing.T) {
	p := func(link, source, at string, status posting.Status) *posting.Posting {
		return &posting.Posting{URL: link, Source: source, Company: "Acme", Title: "Backend Intern", Location: at, Status: status}
	}
	for name, tt := range map[string]struct {
		in   []*posting.Posting
		want string
	}{
		"two sites":              {[]*posting.Posting{p("a", "A", "Berlin", posting.Open), p("b", "B", "Berlin", posting.Open)}, "a"},
		"the second is sure":     {[]*posting.Posting{p("a", "A", "Berlin", posting.Unknown), p("b", "B", "Berlin", posting.Open)}, "b"},
		"two cities":             {[]*posting.Posting{p("a", "A", "Berlin", posting.Open), p("b", "B", "Munich", posting.Open)}, "a b"},
		"two jobs of one site":   {[]*posting.Posting{p("a", "A", "Berlin", posting.Open), p("b", "A", "Berlin", posting.Open)}, "a b"},
		"the same address twice": {[]*posting.Posting{p("a", "A", "Berlin", posting.Open), p("a", "A", "Berlin", posting.Open)}, "a"},
	} {
		var got []string
		for _, x := range withoutDoubles(tt.in) {
			got = append(got, x.URL)
		}
		if strings.Join(got, " ") != tt.want {
			t.Errorf("%s: %v, want %s", name, got, tt.want)
		}
	}
}

func TestStopping(t *testing.T) {
	d := sitDown(t)
	s, err := New(d.dir, d.reader, d.now)
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	stop()
	if _, err := s.Run(ctx, func([]Report) {}); !errors.Is(err, context.Canceled) {
		t.Errorf("%v", err)
	}
	if _, err := New(t.TempDir(), d.reader, d.now); !errors.Is(err, profile.ErrNone) {
		t.Errorf("without a profile: %v", err)
	}
}

func TestARemoteJobForPeopleElsewhere(t *testing.T) {
	d := sitDown(t)
	u, err := profile.Load(d.dir)
	if err != nil {
		t.Fatal(err)
	}
	u.Places = []string{"DE", "remote"}
	if err := u.Save(d.dir); err != nil {
		t.Fatal(err)
	}
	d.lists["himalayas.app"] = himalayas(strings.Replace(job("Acme", "Backend Intern", ""), `{"title"`, `{"locationRestrictions":["Germany"],"title"`, 1))
	r := d.search()
	if len(r.Jobs) != 1 || r.Jobs[0].Verdict.Verdict != verdict.Ask {
		t.Fatalf("%s", names(r.Jobs))
	}
	for _, row := range r.Jobs[0].Verdict.Rows {
		if row.Check == "Right to work" && row.Why != "Himalayas lists it only for people in Germany" {
			t.Errorf("%+v", row)
		}
	}
}
