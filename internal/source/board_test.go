package source

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DalyChouikh/jobproof/internal/posting"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/source/sourcetest"
	"github.com/DalyChouikh/jobproof/internal/wish"
)

var wanted = wish.Wish{Looking: profile.Internship, Areas: []string{"backend"}, Places: []string{"DE", "remote"}, Home: []string{"TN"}, Since: "2026-10-01"}

// lists answers a search. The part of an address after "?" chooses the page.
func lists(sites map[string]map[string]answer) (*Reader, *[]string) {
	var asked []string
	var one sync.Mutex
	all := sourcetest.Sites{}
	for host, pages := range sites {
		all[host] = http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
			one.Lock()
			asked = append(asked, q.URL.String())
			one.Unlock()
			for _, address := range []string{q.URL.RequestURI(), q.URL.Path} {
				if a, ok := pages[address]; ok {
					a(w, q)
					return
				}
			}
			w.WriteHeader(http.StatusNotFound)
		})
	}
	r := New("test")
	r.Now, r.Client.Transport, r.pause, r.longPause = func() time.Time { return now }, all, 0, 0
	return r, &asked
}

func search(t *testing.T, r *Reader, name string, w wish.Wish, links ...string) Haul {
	t.Helper()
	for _, b := range r.Boards(w, links, nil) {
		if b.Name == name {
			return b.Find(context.Background())
		}
	}
	t.Fatalf("%s isn't asked", name)
	return Haul{}
}

func titles(h Haul) string {
	var out []string
	for _, p := range h.Jobs {
		out = append(out, p.Title)
	}
	return strings.Join(out, ", ")
}

func TestDevJobsSearch(t *testing.T) {
	page := func(title, place, seen string) answer {
		return says("# " + title + " at Acme\n\n> Open job at Acme in " + place + ".\n\nPosted 1 December 2026. Last checked on the employer's career site: " + seen + ".\n\n## Facts\n\n- Company: Acme\n- Location: " + place + "\n- Employment type: Internship\n\n## Job description\n\n" + long)
	}
	var list strings.Builder
	for _, slug := range []string{"acme-backend-intern-1", "acme-engineering-intern-2", "acme-backend-engineer-3", "acme-sales-intern-4", "acme-backend-intern-5", "acme-backend-intern-6"} {
		fmt.Fprintf(&list, "<url><loc>https://germanydevjobs.com/jobs/%s</loc></url>", slug)
	}
	r, asked := lists(map[string]map[string]answer{"germanydevjobs.com": {
		"/sitemaps/jobs.xml":                 says("<urlset>" + list.String() + "</urlset>"),
		"/jobs/acme-backend-intern-1.md":     page("Backend Intern", "Berlin, Germany", "27 December 2026"),
		"/jobs/acme-engineering-intern-2.md": page("Mechanical Engineering Intern", "Berlin, Germany", "27 December 2026"),
		"/jobs/acme-backend-intern-5.md":     page("Backend Intern", "Vienna, Austria", "27 December 2026"),
	}})
	h := search(t, r, "Germany Dev Jobs", wanted, "https://germanydevjobs.com/jobs/acme-backend-intern-6")
	if titles(h) != "Backend Intern" || h.Problem != "" {
		t.Fatalf("%s %+v", titles(h), h)
	}
	if p := h.Jobs[0]; p.Company != "Acme" || p.Status != posting.Open || p.URL != "https://germanydevjobs.com/jobs/acme-backend-intern-1" {
		t.Errorf("%+v", p)
	}
	for _, no := range []string{"engineer-3", "sales", "intern-6"} {
		if strings.Contains(strings.Join(*asked, " "), no) {
			t.Errorf("read a page that can't fit or is known: %s", no)
		}
	}
}

func TestTooManyJobsToRead(t *testing.T) {
	var list strings.Builder
	for i := range mostRead + 7 {
		fmt.Fprintf(&list, "<url><loc>https://germanydevjobs.com/jobs/acme-backend-intern-%d</loc></url>", i)
	}
	r, asked := lists(map[string]map[string]answer{"germanydevjobs.com": {"/sitemaps/jobs.xml": says("<urlset>" + list.String() + "</urlset>")}})
	if h := search(t, r, "Germany Dev Jobs", wanted); h.Unread != 7 || len(*asked) != mostRead+1 {
		t.Errorf("%d unread after %d questions", h.Unread, len(*asked))
	}
}

func TestArbeitnowSearch(t *testing.T) {
	job := func(title, place string, day int64) string {
		return fmt.Sprintf(`{"company_name":"Acme","title":%q,"description":"<p>%s</p>","remote":false,"url":"https://www.arbeitnow.com/jobs/companies/acme/%d","job_types":["Internship"],"location":%q,"created_at":%d}`, title, long, day, place, day)
	}
	r, _ := lists(map[string]map[string]answer{"www.arbeitnow.com": {
		"/api/job-board-api":        says(`{"data":[` + job("Backend Intern", "Berlin, Germany", 1798300000) + "," + job("Marketing Intern", "Berlin, Germany", 1798300001) + "," + job("Backend Intern", "Paris, France", 1798300002) + `],"links":{"next":"https://www.arbeitnow.com/api/job-board-api?page=2"}}`),
		"/api/job-board-api?page=2": says(`{"data":[` + job("Go Backend Intern", "", 1798200000) + `],"links":{"next":null}}`),
	}})
	h := search(t, r, "Arbeitnow", wanted)
	if titles(h) != "Backend Intern, Go Backend Intern" || h.Problem != "" {
		t.Fatalf("%s %+v", titles(h), h)
	}
	if p := h.Jobs[0]; p.PostedOn != "2026-12-26" || p.Status != posting.Open || p.SeenOn != "" || !strings.HasPrefix(p.Text, "Your tasks") {
		t.Errorf("%+v", p)
	}
}

const himalayasIntern = `{"title":"Backend Intern","companyName":"Acme","employmentType":"Intern","minSalary":1500,"maxSalary":1500,"salaryPeriod":"monthly","currency":"EUR","locationRestrictions":["Germany"],"description":"<p>You write Go.</p>","pubDate":1798300000,"expiryDate":1803000000,"applicationLink":"https://himalayas.app/companies/acme/jobs/backend-intern?utm_source=api"}`

func TestHimalayas(t *testing.T) {
	r, asked := lists(map[string]map[string]answer{"himalayas.app": {
		"/jobs/api/search": func(w http.ResponseWriter, q *http.Request) {
			if q.URL.Query().Get("page") == "1" && q.URL.Query().Get("country") == "DE" {
				says(`{"jobs":[`+himalayasIntern+`]}`)(w, q)
				return
			}
			says(`{"jobs":[]}`)(w, q)
		},
		"/jobs/api/companies/acme/jobs/backend-intern": says(`{"job":` + himalayasIntern + `}`),
		"/jobs/api/companies/acme/jobs/gone":           answers(http.StatusGone, `{}`),
	}})
	h := search(t, r, "Himalayas", wanted)
	if titles(h) != "Backend Intern" || len(*asked) != 6 {
		t.Fatalf("%s after %d questions: %+v", titles(h), len(*asked), h)
	}
	found, opened := h.Jobs[0], read(t, r, "https://himalayas.app/companies/acme/jobs/backend-intern")
	if found.URL != opened.URL || opened.Title != "Backend Intern" || opened.Text != "You write Go." || !opened.OnlyFrom || len(opened.Pay) != 1 || opened.Status != posting.Open {
		t.Errorf("the search and the link differ:\n%+v\n%+v", found, opened)
	}
	if p := read(t, r, "https://himalayas.app/companies/acme/jobs/gone"); p.Status != posting.Closed {
		t.Errorf("a removed job is %s", p.Status)
	}
}

func TestJobicy(t *testing.T) {
	job := func(geo, end string) string {
		return `{"id":12,"url":"https://jobicy.com/jobs/12-backend-intern","jobTitle":"Backend Intern","companyName":"Acme","jobGeo":"` + geo + `","jobType":["Internship"],"jobDescription":"<p>You write Go.</p>","pubDate":"2026-12-20T08:00:00+00:00","expiryDate":"` + end + `"}`
	}
	pages := map[string]answer{
		"/api/jobs?count=100&type=internship": says(`{"jobs":[` + job("USA", "") + "," + job("Anywhere", "") + "," + job("Germany", "2026-12-01") + `]}`),
		"/api/jobs?jobId=12":                  says(`{"jobs":[` + job("Germany,  Austria", "2027-02-01") + `]}`),
		"/api/jobs?jobId=13":                  answers(http.StatusNotFound, `{"success":false}`),
	}
	r, _ := lists(map[string]map[string]answer{"jobicy.com": pages})
	h := search(t, r, "Jobicy", wanted)
	if len(h.Jobs) != 1 || h.Jobs[0].Location != "Remote, Anywhere" || h.Jobs[0].OnlyFrom {
		t.Errorf("%+v", h)
	}
	if p := read(t, r, "https://jobicy.com/jobs/12-backend-intern"); p.Company != "Acme" || strings.Join(p.Countries, " ") != "DE AT" || !p.OnlyFrom || p.Status != posting.Open {
		t.Errorf("%+v", p)
	}
	if p := read(t, r, "https://jobicy.com/jobs/13-old-intern"); p.Status != posting.Closed {
		t.Errorf("a removed job is %s", p.Status)
	}
}

func TestCompaniesInTheList(t *testing.T) {
	r, asked := lists(map[string]map[string]answer{
		"api.ashbyhq.com":           {"/posting-api/job-board/acme": says(`{"jobs":[{"id":"a1","title":"Backend Intern","location":"Berlin, Germany","employmentType":"Intern","isListed":true,"descriptionPlain":"You write Go."},{"id":"a2","title":"Data Backend Intern","location":"Berlin, Germany","isListed":false,"descriptionPlain":"Secret."},{"id":"a3","title":"Chef","location":"Berlin, Germany","isListed":true,"descriptionPlain":"Cook."}]}`)},
		"api.lever.co":              {"/v0/postings/contoso": says(`[{"id":"l1","text":"Software Engineer Intern","country":"DE","categories":{"commitment":"Internship","location":"Munich"},"descriptionPlain":"You write Go."}]`)},
		"boards-api.greenhouse.io":  {"/v1/boards/fabrikam/jobs": says(`{"jobs":[{"id":77,"title":"Backend Intern","location":{"name":"Hamburg, Germany"},"content":"&lt;p&gt;You write Go.&lt;/p&gt;"}]}`)},
		"tailspin.jobs.personio.de": {"/xml": says(`<workzag-jobs><position><id>42</id><office>Berlin</office><name>Praktikum Backend</name><employmentType>intern</employmentType><jobDescriptions><jobDescription><name>Tasks</name><value>You write Go.</value></jobDescription></jobDescriptions></position></workzag-jobs>`)},
	})
	r2, asked2 := lists(map[string]map[string]answer{
		"litware.bamboohr.com": {
			"/careers/list":     says(`{"result":[{"id":"7","jobOpeningName":"Backend Intern"},{"id":"8","jobOpeningName":"Chef"}]}`),
			"/careers/7/detail": says(`{"result":{"jobOpening":{"jobOpeningName":"Backend Intern","jobOpeningStatus":"Open","description":"You write Go.","location":{"city":"Berlin","addressCountry":"Germany"}}}}`),
		},
		"apply.workable.com": {
			"/api/v1/widget/accounts/wingtip":      says(`{"name":"Wingtip Toys","jobs":[{"title":"Backend Trainee","shortcode":"AAA111","employment_type":"Internship"},{"title":"Backend Intern","shortcode":"BBB222"},{"title":"Chef","shortcode":"CCC333"}]}`),
			"/api/v2/accounts/wingtip/jobs/AAA111": says(`{"title":"Backend Trainee","state":"published","type":"intern","description":"You write Go.","location":{"city":"Berlin","country":"Germany"}}`),
			"/api/v2/accounts/wingtip/jobs/BBB222": says(`{"title":"Backend Intern","state":"published","description":"You write Go.","location":{"city":"Berlin","country":"Germany"}}`),
		},
	})
	two := search(t, r2, KnownCompanies, wanted, "https://litware.bamboohr.com/careers/1", "https://apply.workable.com/wingtip/j/OLD000", "https://apply.workable.com/j/XYZ999")
	if got := titles(two); got != "Backend Intern, Backend Trainee, Backend Intern" || two.Problem != "" || two.Jobs[1].Company != "Wingtip Toys" || two.Jobs[1].URL != "https://apply.workable.com/wingtip/j/AAA111" || len(*asked2) != 5 {
		t.Errorf("%s, %q, %v", got, two.Problem, *asked2)
	}

	links := []string{"https://jobs.ashbyhq.com/acme/old", "https://jobs.ashbyhq.com/ACME/older", "https://jobs.lever.co/contoso/x", "https://job-boards.greenhouse.io/fabrikam/jobs/1", "https://tailspin.jobs.personio.de/job/1", "https://jobs.lever.co/northwind/x", "https://northwind.example.com/jobs/1"}
	h := search(t, r, "Companies in your list", wanted, links...)
	want := map[string]string{
		"https://jobs.ashbyhq.com/acme/a1":                  "Acme",
		"https://jobs.lever.co/contoso/l1":                  "Contoso",
		"https://job-boards.greenhouse.io/fabrikam/jobs/77": "Fabrikam",
		"https://tailspin.jobs.personio.de/job/42":          "Tailspin",
	}
	for _, p := range h.Jobs {
		if want[p.URL] != p.Company || p.Status != posting.Open || p.SeenOn != "2026-12-28" || !strings.Contains(p.Text, "You write Go.") {
			t.Errorf("%+v", p)
		}
		delete(want, p.URL)
	}
	if len(want) > 0 || h.Problem != "1 of 5 companies didn't show me their list" || len(*asked) != 5 {
		t.Errorf("missing %v, problem %q, %d questions", want, h.Problem, len(*asked))
	}
}

func challenge(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Cf-Mitigated", "challenge")
	w.WriteHeader(http.StatusForbidden)
}

func TestASiteThatRefuses(t *testing.T) {
	for name, tt := range map[string]struct {
		says answer
		want string
	}{
		"too often":     {answers(http.StatusTooManyRequests, "slow down"), "asked too often"},
		"a human check": {challenge, "human check"},
		"a fault":       {answers(http.StatusBadRequest, "no"), "error (400)"},
		"not a list":    {says("<html>Welcome</html>"), "couldn't be read"},
	} {
		r, _ := lists(map[string]map[string]answer{"himalayas.app": {"/jobs/api/search": tt.says}})
		if h := search(t, r, "Himalayas", wanted); !strings.Contains(h.Problem, tt.want) {
			t.Errorf("%s: %q", name, h.Problem)
		}
	}
}

func TestBoardsForAWish(t *testing.T) {
	for _, tt := range []struct {
		places []string
		want   string
	}{
		{[]string{"FR"}, "France Dev Jobs, Arbeitnow, EURES, Himalayas, Jobicy"},
		{[]string{"JP"}, "Himalayas, Jobicy"},
		{[]string{"anywhere"}, "Germany Dev Jobs, France Dev Jobs, Spain Dev Jobs, Poland Dev Jobs, Arbeitnow, EURES, Himalayas, Jobicy"},
	} {
		var names []string
		for _, b := range New("test").Boards(wish.Wish{Looking: profile.Internship, Places: tt.places, Home: []string{"TN"}}, nil, nil) {
			names = append(names, b.Name)
		}
		if got := strings.Join(names, ", "); got != tt.want {
			t.Errorf("%v: %s", tt.places, got)
		}
	}
}

func TestAsksForTheKindsOfWorkInTheUsersOwnWords(t *testing.T) {
	both, own := wish.Wish{Looking: profile.Job, Areas: []string{"backend", "Game design"}}, wish.Wish{Looking: profile.Job, Areas: []string{"Robotics", "Game design"}}
	for _, x := range []struct {
		w    wish.Wish
		want string
	}{{both, `industry=engineering tag=%22Game+design%22`}, {own, `tag=%22Robotics%22%2C%22Game+design%22`}} {
		if got := strings.Join(jobicyFilters(x.w), " "); got != x.want {
			t.Errorf("%v: %s", x.w.Areas, got)
		}
	}
	words := func(w wish.Wish) string {
		var out []string
		for _, q := range himalayasQuestions(w) {
			out = append(out, q.Get("q"))
		}
		return strings.Join(out, ", ")
	}
	if got := words(both); got != "Game design, software, backend" {
		t.Error(got)
	}
	if got := words(own); got != "Robotics, Game design" {
		t.Error(got)
	}
}
