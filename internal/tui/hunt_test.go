package tui

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/DalyChouikh/jobproof/internal/search"
	"github.com/DalyChouikh/jobproof/internal/source"
	"github.com/DalyChouikh/jobproof/internal/source/sourcetest"
	"github.com/DalyChouikh/jobproof/internal/wish"
)

func intern(company, more string) string {
	return fmt.Sprintf(`{"title":"Backend Intern","companyName":%q,"employmentType":"Intern","description":"<p>You write services in Go with Docker. Good English skills. %s</p>","pubDate":1798300000,"applicationLink":"https://himalayas.app/companies/%s/jobs/backend-intern?utm_source=api"}`, company, more, strings.ToLower(company))
}

// boards makes an app whose job sites know these jobs.
func boards(t *testing.T, jobs ...string) *person {
	t.Helper()
	p := sitDown(t, true)
	sites := p.env.Reader.Client.Transport.(sourcetest.Sites)
	sites["himalayas.app"] = http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		list := ""
		if q.URL.Query().Get("page") == "1" {
			list = strings.Join(jobs, ",")
		}
		_, _ = w.Write([]byte(`{"jobs":[` + list + `]}`))
	})
	sites["jobicy.com"] = sourcetest.Page(`{"jobs":[]}`)
	sites["germanydevjobs.com"] = sourcetest.Page(`<urlset></urlset>`)
	sites["www.arbeitnow.com"] = sourcetest.Page(`{"data":[]}`)
	places, err := search.LoadSources(p.env.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := places.Switch("EURES", false); err != nil { // it waits ten seconds between two questions
		t.Fatal(err)
	}
	return p
}

func TestFindAndKeepAJob(t *testing.T) {
	p := boards(t, intern("Acme", "Duration: 6 months."), intern("Contoso", "Fluent German is a must."), intern("Fabrikam", "Duration: 12 months."))
	p.sees("n find new jobs", "Press n and I look for jobs")
	p.do("n")
	p.sees("All 3", "Can apply 1", "Ask first 1", "Can't apply 1", "Internships · Backend · Germany", "Acme · Remote, worldwide · 2 days old", "Himalayas")
	p.do("enter")
	p.sees("CAN APPLY", "Himalayas lists it as open today", "add to my jobs")
	p.misses("History")
	p.do("enter")
	p.sees("Added to your jobs", "full check with AI")
	if jobs := p.jobs(); len(jobs) != 1 || jobs[0].Company != "Acme" || jobs[0].Status != "To apply" {
		t.Fatalf("%+v", jobs)
	}
	p.do("esc")
	p.sees("All 2", "Contoso")
	p.misses("Acme")
	p.do("esc")
	p.sees("All 1", "Acme")
}

func TestSortJobs(t *testing.T) {
	const day, monthAgo = "1798300000", "1795500000"
	p := boards(t, strings.Replace(intern("Acme", "Duration: 6 months."), day, monthAgo, 1), intern("Contoso", "Fluent German is a must."), intern("Fabrikam", "Duration: 12 months."))
	inOrder := func(names ...string) {
		t.Helper()
		at := 0
		for _, n := range names {
			i := strings.Index(p.screen(), n)
			if i < at {
				t.Fatalf("%s isn't in its place:\n%s", n, p.screen())
			}
			at = i
		}
	}
	p.do("n")
	p.sees("Best match first, old jobs last", "b sort by", "▌ ✓")
	inOrder("Acme", "Contoso", "Fabrikam")
	p.do("b")
	p.sees("How do you want to sort jobs?", "Best match first, old jobs last", "Newest first", "Highest score first", "esc back")
	p.do("down", "enter")
	p.sees("Newest first", "▌ ?")
	inOrder("Contoso", "Acme", "Fabrikam")
	if got := p.profile().Rules.Order; got != "newest" {
		t.Errorf("remembers %q", got)
	}
	p.do("enter", "enter", "esc", "enter", "enter", "esc", "esc")
	p.sees("All 2", "Newest first", "Contoso · Remote, worldwide · 2 days old")
	inOrder("Contoso", "Acme")
	p.do("b", "up", "enter")
	p.misses("Newest first")
	inOrder("Acme", "Contoso")
	p.do("b", "esc")
	inOrder("Acme", "Contoso")
}

func TestLeaveOutAKindOfWork(t *testing.T) {
	p := boards(t, intern("Acme", ""), strings.Replace(intern("Contoso", ""), "Backend Intern", "Backend Security Intern", 1))
	p.do("n")
	p.sees("All 2", "Backend Security Intern")
	p.do("esc", "p", "up", "up", "up", "up", "up", "enter")
	p.sees("Is there anything you never want?", "[✓] Unpaid jobs", "[ ] Security jobs")
	p.do("cyber security", "space", "enter", "enter", "enter")
	if r := p.profile().Rules; len(r.NeverAreas) != 1 || r.NeverAreas[0] != "security" || !r.NeverUnpaid || len(r.Never) != 0 {
		t.Fatalf("%+v\n%s", r, p.screen())
	}
	p.do("esc", "n")
	p.sees("All 1", "Internships · Backend · Germany · no Security")
	p.misses("Backend Security Intern")
}

func TestListSaysWhatTheUserDoesNotWant(t *testing.T) {
	p := boards(t, intern("Acme", "Duration: 6 months. This internship is unpaid."), intern("Contoso", "Duration: 6 months."))
	p.do("n")
	p.sees("All 2", "Acme · It's unpaid, and you don't want unpaid jobs · Remote", "Contoso · Remote, worldwide")
}

func TestHideAJob(t *testing.T) {
	p := boards(t, intern("Acme", ""), intern("Contoso", ""), intern("Fabrikam", ""))
	p.do("n", "down", "x")
	p.sees("All 2", "Hidden from now on", "▌ ✓", "Acme", "Fabrikam")
	p.misses("Contoso")
	p.do("enter", "x")
	p.sees("All 1", "Hidden from now on", "Acme")
	for _, j := range p.jobs() {
		if j.Status != "Skipped" {
			t.Errorf("%s is %s", j.Company, j.Status)
		}
	}
	p.do("esc", "n")
	p.sees("All 1", "2 already in your jobs")
}

func TestNothingFits(t *testing.T) {
	p := boards(t)
	delete(p.env.Reader.Client.Transport.(sourcetest.Sites), "jobicy.com")
	p.do("n")
	p.sees("Nothing new fits you right now", "Jobicy", "I can't find this site")
	p.do("x", "enter", "o", "esc")
	p.sees("No jobs yet")
}

func TestASearchThatIsNotComplete(t *testing.T) {
	p := boards(t, intern("Acme", ""))
	delete(p.env.Reader.Client.Transport.(sourcetest.Sites), "jobicy.com")
	p.do("n")
	p.sees("All 1", "Not complete. Jobicy: I can't find this site")
	p.do("tab", "tab")
	p.sees("None with this verdict")
}

func TestOpenThePageOfAJob(t *testing.T) {
	p := boards(t, intern("Acme", ""))
	var shown []string
	p.env.Show = func(link string) error {
		shown = append(shown, link)
		return errors.New("no browser")
	}
	p.open()
	p.do("n", "o")
	p.sees("I couldn't start your browser")
	p.do("enter", "o", "enter", "o")
	if len(shown) != 3 || shown[0] != "https://himalayas.app/companies/acme/jobs/backend-intern?utm_source=api" {
		t.Errorf("%v", shown)
	}
}

func TestFindNeedsAProfile(t *testing.T) {
	p := sitDown(t, false)
	p.do("esc", "n")
	p.sees("I need these answers before I can look for jobs")
}

func TestASlowSiteSaysWhy(t *testing.T) {
	h := &hunt{look: newLook(true)}
	slow := 0
	for _, b := range source.New("test").Boards(wish.Wish{}, nil, nil) {
		h.reports = []search.Report{{Name: b.Name, Slow: b.Slow}}
		if got := ansi.Strip(h.sites(80 - 2*margin)); !strings.Contains(got, b.Slow) {
			t.Errorf("cut off: %q", got)
		}
		slow += min(len(b.Slow), 1)
	}
	if slow == 0 {
		t.Error("no site is slow")
	}
}
