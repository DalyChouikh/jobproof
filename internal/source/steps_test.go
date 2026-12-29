package source

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/DalyChouikh/jobproof/internal/posting"
	"github.com/DalyChouikh/jobproof/internal/source/sourcetest"
)

// shown is a browser that shows prepared pages. The key is the end of the address.
type shown map[string]struct{ address, content string }

func (s shown) Open(_ context.Context, link string) (string, string, error) {
	for end, page := range s {
		if strings.HasSuffix(link, end) {
			if page.address == "" {
				page.address = link
			}
			return page.address, page.content, nil
		}
	}
	return "", "", errors.New("Edge took too long to start")
}

type answer = func(http.ResponseWriter, *http.Request)

// company answers with the pages of one invented company, on its own site and at the
// job systems it uses.
func company(t *testing.T, pages map[string]answer) *Reader {
	t.Helper()
	all := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if show, ok := pages[r.URL.Path]; ok {
			show(w, r)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	})
	r := New("test")
	r.Now = func() time.Time { return now }
	r.Client.Transport = sourcetest.Sites{
		"acme.example.com": all, "bit.example": all, "boards-api.greenhouse.io": all, "job-boards.greenhouse.io": all, "boards.greenhouse.io": all,
		"job-boards.eu.greenhouse.io": all, "api.ashbyhq.com": all, "jobs.ashbyhq.com": all,
		"off.example": http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }),
	}
	return r
}

func says(body string) answer {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(body))
	}
}

func answers(status int, body string) answer {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}
}

const shell = `<html><head><title>Careers</title></head><body><div id="root"></div><noscript>Please enable JavaScript.</noscript><script src="/app.js"></script></body></html>`

func jobPage(title string) string {
	return `<html><head><title>` + title + ` | Acme</title></head><body><main><h1>` + title + `</h1><p>` + long + `</p><button>Apply</button></main></body></html>`
}

func read(t *testing.T, r *Reader, link string) *posting.Posting {
	t.Helper()
	p, err := r.Read(context.Background(), link)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestThroughTheBrowser(t *testing.T) {
	menu := `<html><body>` + strings.Repeat("Our products, our stores and our story. ", 20) + `</body></html>`
	r := company(t, map[string]answer{
		"/careers/1":        says(shell),
		"/careers/2":        answers(http.StatusNotFound, shell),
		"/careers/3":        says(menu),
		"/careers/4":        says(shell),
		"/careers/5":        says(shell),
		"/careers/6":        says(shell),
		"/careers/7":        answers(http.StatusNotFound, "<title>404</title>Page not found"),
		"/careers/8":        answers(http.StatusForbidden, "no"),
		"/careers/9":        says("Verify you are human"),
		"/careers/10":       says(shell),
		"/careers/11":       says(menu),
		"/careers/12":       func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/careers", http.StatusFound) },
		"/careers/13":       func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/careers", http.StatusFound) },
		"/careers":          says(menu),
		"/openings/sign-in": says("Please sign in"),
	})
	r.Browser = shown{
		"/careers/1":  {content: jobPage("Intern")},
		"/careers/2":  {content: jobPage("Intern")},
		"/careers/3":  {content: jobPage("Intern")},
		"/careers/4":  {content: shell},
		"/careers/6":  {content: `<main>This position has been filled.</main>`},
		"/careers/7":  {content: jobPage("Not asked")},
		"/careers/8":  {content: jobPage("Not asked")},
		"/careers/9":  {content: jobPage("Not asked")},
		"/careers/10": {content: `<title>Just a moment...</title>Verify you are human`},
		"/careers/12": {content: jobPage("Intern")},
		"/careers/13": {address: "https://acme.example.com/careers", content: menu},
	}
	for _, tt := range []struct {
		name, link, title string
		status            posting.Status
		proof             string
	}{
		{"an empty page shows its job", "/careers/1", "Intern", posting.Open, "way to apply"},
		{"a shell that answers 404 isn't gone", "/careers/2", "Intern", posting.Open, "way to apply"},
		{"a page with only menus is looked at again", "/careers/3", "Intern", posting.Open, "way to apply"},
		{"empty in the browser too", "/careers/4", "", posting.Unknown, "even in a browser"},
		{"the browser fails", "/careers/5", "", posting.Unknown, "it needs a browser, but Edge took too long to start"},
		{"filled, as the browser shows", "/careers/6", "", posting.Closed, "has been filled"},
		{"a real 404 is gone", "/careers/7", "", posting.Closed, "404"},
		{"a refusal is respected", "/careers/8", "", posting.Unknown, "refused"},
		{"a human check is respected", "/careers/9", "", posting.Unknown, "human check"},
		{"a human check inside the browser too", "/careers/10", "", posting.Unknown, "human check"},
		{"menus, and the browser fails", "/careers/11", "", posting.Unknown, "not sure"},
		{"sent away without a browser only", "/careers/12", "Intern", posting.Open, "way to apply"},
		{"sent away in the browser too", "/careers/13", "", posting.Closed, "general page"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := read(t, r, "https://acme.example.com"+tt.link)
			if p.Status != tt.status || !strings.Contains(p.StatusProof, tt.proof) {
				t.Errorf("status %s (%s), want %s (…%s…)", p.Status, p.StatusProof, tt.status, tt.proof)
			}
			if tt.title != "" && p.Title != tt.title {
				t.Errorf("title %q", p.Title)
			}
			if job := strings.Contains(p.Text, "You build and test"); job != (tt.title != "") {
				t.Errorf("text %q", p.Text)
			}
		})
	}
}

func TestAListIsNoJob(t *testing.T) {
	r := company(t, map[string]answer{"/careers": says(jobPage("Work with us")), "/": says(shell), "/jobs": says(`<script type="application/ld+json">{"@type":"JobPosting","title":"Only Intern","description":"` + long + `"}</script>`)})
	for _, link := range []string{"https://acme.example.com/careers/", "https://acme.example.com"} {
		if p, err := r.Read(context.Background(), link); !errors.Is(err, ErrGeneralPage) {
			t.Errorf("%s: %+v %v", link, p, err)
		}
	}
	if p := read(t, r, "https://acme.example.com/jobs"); p.Title != "Only Intern" {
		t.Errorf("%+v", p)
	}
}

const greenhouseAnswer = `{"title":"Go Intern","company_name":"Acme Labs","location":{"name":"Berlin, Germany"},"first_published":"2026-12-11T10:59:32-05:00","application_deadline":null,"pay_input_ranges":[{"min_cents":5000000,"max_cents":5500000,"currency_type":"EUR"}],"content":"&lt;p&gt;Your tasks &amp;amp; ours&lt;/p&gt;"}`

func TestJobsShownFromElsewhere(t *testing.T) {
	r := company(t, map[string]answer{
		"/v1/boards/acmelabs/jobs/12": says(greenhouseAnswer),
		"/posting-api/job-board/acme": says(`{"jobs":[{"id":"77-aa","title":"Ashby Intern","descriptionPlain":"Join us."}]}`),
		"/company/apply":              says(`<div id="grnhse_app"></div><script src="https://boards.greenhouse.io/embed/job_board/js?for=acmelabs"></script>`),
		"/late":                       says(shell),
		"/ashby":                      says(`<script src="https://jobs.ashbyhq.com/acme/embed?version=2"></script>`),
		"/frame":                      says(`<p>Our job</p><iframe src="https://www.youtube.com/embed/1"></iframe><iframe src="/recruiting/9?embed=1"></iframe>`),
		"/recruiting/9":               says(jobPage("Framed Intern")),
		"/circle":                     says(`<iframe src="/jobs/circle2"></iframe>`),
		"/jobs/circle2":               says(`<iframe src="/jobs/circle3"></iframe>`),
		"/jobs/circle3":               says(`<iframe src="/jobs/circle2"></iframe>`),
	})
	r.Browser = shown{
		"/late?gh_jid=12": {content: `<iframe id="grnhse_iframe" src="https://job-boards.greenhouse.io/embed/job_app?validityToken=x&amp;for=acmelabs&amp;token=12"></iframe>`},
	}
	for link, want := range map[string]struct{ title, url string }{
		"https://boards.greenhouse.io/acmelabs/jobs/12":                    {"Go Intern", "https://boards.greenhouse.io/acmelabs/jobs/12"},
		"https://job-boards.eu.greenhouse.io/acmelabs/jobs/12":             {"Go Intern", "https://job-boards.eu.greenhouse.io/acmelabs/jobs/12"},
		"https://boards.greenhouse.io/embed/job_app?for=acmelabs&token=12": {"Go Intern", "https://boards.greenhouse.io/embed/job_app?for=acmelabs&token=12"},
		"https://acme.example.com/company/apply?gh_jid=12":                 {"Go Intern", "https://acme.example.com/company/apply?gh_jid=12"},
		"https://acme.example.com/late?gh_jid=12":                          {"Go Intern", "https://acme.example.com/late?gh_jid=12"},
		"https://acme.example.com/ashby?ashby_jid=77-aa":                   {"Ashby Intern", "https://acme.example.com/ashby?ashby_jid=77-aa"},
		"https://acme.example.com/frame":                                   {"Framed Intern", "https://acme.example.com/frame"},
		"https://acme.example.com/circle":                                  {"", "https://acme.example.com/circle"},
	} {
		p := read(t, r, link)
		if p.Title != want.title || p.URL != want.url {
			t.Errorf("%s: %q at %s (%s)", link, p.Title, p.URL, p.StatusProof)
		}
	}
	p := read(t, r, "https://job-boards.greenhouse.io/acmelabs/jobs/12")
	if p.Company != "Acme Labs" || p.Location != "Berlin, Germany" || p.PostedOn != "2026-12-11" || p.Text != "Your tasks & ours" || p.Status != posting.Open || len(p.Pay) != 1 || p.Pay[0].String() != "€50,000 to €55,000" {
		t.Errorf("%+v", p)
	}
}

func TestAShortLinkBecomesTheRealOne(t *testing.T) {
	r := company(t, map[string]answer{
		"/v1/boards/acmelabs/jobs/12": says(greenhouseAnswer),
		"/x": func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "https://job-boards.greenhouse.io/acmelabs/jobs/12?gh_src=x", http.StatusFound)
		},
		"/acmelabs/jobs/12": says(shell),
	})
	p := read(t, r, "https://bit.example/x")
	if p.Title != "Go Intern" || p.URL != "https://job-boards.greenhouse.io/acmelabs/jobs/12" {
		t.Errorf("%q at %s (%s)", p.Title, p.URL, p.StatusProof)
	}
}

func TestAFeedThatMissesAJobIsNotTheLastWord(t *testing.T) {
	r := company(t, map[string]answer{
		"/posting-api/job-board/acme": says(`{"jobs":[]}`),
		"/acme/unlisted":              says(jobPage("Unlisted Intern")),
		"/acme/closed":                says(shell),
		"/acme/other":                 says(`<p>We couldn't show this job. ` + strings.Repeat("See what else we do. ", 30) + `<a>Apply</a>`),
		"/posting-api/job-board/odd":  says(`<html>maintenance</html>`),
		"/odd/1":                      says(jobPage("Odd Intern")),
	})
	r.Browser = shown{"/acme/closed": {content: jobPage("Not asked")}}
	for link, want := range map[string]struct {
		title  string
		status posting.Status
	}{
		"https://jobs.ashbyhq.com/acme/unlisted": {"Unlisted Intern", posting.Open},
		"https://jobs.ashbyhq.com/acme/closed":   {"", posting.Closed},
		"https://jobs.ashbyhq.com/acme/other":    {"", posting.Closed},
		"https://jobs.ashbyhq.com/acme/gone":     {"", posting.Closed},
		"https://jobs.ashbyhq.com/odd/1":         {"Odd Intern", posting.Open},
	} {
		if p := read(t, r, link); p.Title != want.title || p.Status != want.status || p.Company == "" && want.title != "" {
			t.Errorf("%s: %q %s (%s)", link, p.Title, p.Status, p.StatusProof)
		}
	}
}

func TestSitesThatAreHardToReach(t *testing.T) {
	busy, dropped := 0, 0
	r := company(t, map[string]answer{
		"/busy": func(w http.ResponseWriter, q *http.Request) {
			if busy++; busy == 1 {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			says(jobPage("Busy Intern"))(w, q)
		},
		"/dropped": func(w http.ResponseWriter, q *http.Request) {
			if dropped++; dropped == 1 {
				panic(http.ErrAbortHandler)
			}
			says(jobPage("Dropped Intern"))(w, q)
		},
		"/down": answers(http.StatusInternalServerError, "oops"),
		"/cookie": func(w http.ResponseWriter, q *http.Request) {
			if _, err := q.Cookie("seen"); err != nil {
				http.SetCookie(w, &http.Cookie{Name: "seen", Value: "1"})
				http.Redirect(w, q, "/cookie", http.StatusFound)
				return
			}
			says(jobPage("Cookie Intern"))(w, q)
		},
		"/network": func(w http.ResponseWriter, q *http.Request) {
			http.Redirect(w, q, "https://www.linkedin.com/jobs/view/1", http.StatusFound)
		},
		"/latin": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=iso-8859-1")
			_, _ = w.Write([]byte("<h1>B\xfcrokraft</h1><p>Aufgaben und Kenntnisse f\xfcr uns. " + strings.Repeat("Du hilfst im Team. ", 30)))
		},
	})
	for link, title := range map[string]string{"/busy": "Busy Intern", "/dropped": "Dropped Intern", "/cookie": "Cookie Intern", "/latin": "Bürokraft"} {
		if p := read(t, r, "https://acme.example.com"+link); p.Title != title {
			t.Errorf("%s: %q (%s)", link, p.Title, p.StatusProof)
		}
	}
	if p := read(t, r, "https://acme.example.com/latin"); !strings.Contains(p.Text, "für uns") {
		t.Errorf("%q", p.Text)
	}
	if p := read(t, r, "https://acme.example.com/down"); p.Status != posting.Unknown || !strings.Contains(p.StatusProof, "500") {
		t.Errorf("%s %s", p.Status, p.StatusProof)
	}
	if _, err := r.Read(context.Background(), "https://acme.example.com/network"); !errors.Is(err, ErrNeverOpened) {
		t.Errorf("%v", err)
	}
	if p := read(t, r, "https://off.example/jobs/1"); p.Status != posting.Unknown || !strings.Contains(p.StatusProof, "didn't load") {
		t.Errorf("%s %s", p.Status, p.StatusProof)
	}
}

func TestStoppingIsNotAnAnswer(t *testing.T) {
	r := company(t, map[string]answer{"/careers/1": says(shell)})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if p, err := r.Read(ctx, "https://acme.example.com/careers/1"); !errors.Is(err, context.Canceled) {
		t.Errorf("%+v %v", p, err)
	}
}

func TestAPDFIsRead(t *testing.T) {
	pdf, err := os.ReadFile("../document/testdata/latex.pdf")
	if err != nil {
		t.Fatal(err)
	}
	file := func(kind string, b []byte) answer {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", kind)
			_, _ = w.Write(b)
		}
	}
	r := company(t, map[string]answer{
		"/ad.pdf":    file("application/pdf", pdf),
		"/ad":        file("application/octet-stream", pdf),
		"/ad.zip":    file("application/zip", []byte("PK")),
		"/empty.pdf": file("application/pdf", []byte("%PDF-1.4")),
	})
	for _, link := range []string{"/ad.pdf", "/ad"} {
		if p := read(t, r, "https://acme.example.com"+link); p.Text == "" || p.Title == "" || p.Status != posting.Unknown {
			t.Errorf("%s: %+v", link, p)
		}
	}
	for _, link := range []string{"/ad.zip", "/empty.pdf"} {
		if p := read(t, r, "https://acme.example.com"+link); p.Text != "" || !strings.Contains(p.StatusProof, "file") {
			t.Errorf("%s: %q %s", link, p.Text, p.StatusProof)
		}
	}
}

func TestAPastDateAloneDoesNotCloseAJob(t *testing.T) {
	data := `<script type="application/ld+json">{"@type":"JobPosting","title":"Intern","validThrough":"2026-12-01T00:00:00+01:00","description":"` + long + `"}</script>`
	r := company(t, map[string]answer{"/jobs/1": says(data + `<button>Apply now</button>`), "/jobs/2": says(data)})
	if p := read(t, r, "https://acme.example.com/jobs/1"); p.Status != posting.Unknown || p.Deadline != "" || !strings.Contains(p.StatusProof, "2026-12-01") {
		t.Errorf("%s %s", p.Status, p.StatusProof)
	}
	if p := read(t, r, "https://acme.example.com/jobs/2"); p.Status != posting.Closed {
		t.Errorf("%s %s", p.Status, p.StatusProof)
	}
}

func TestJobDataInAPage(t *testing.T) {
	ld := func(title, more string) string {
		return `{"@type":"JobPosting","title":"` + title + `","description":"` + long + `"` + more + `}`
	}
	script := func(s string) string { return `<script type="application/ld+json">` + s + `</script>` }
	for name, tt := range map[string]struct{ page, title string }{
		"line breaks inside":        {script(strings.Replace(ld("Intern", ""), "You build", "You\n\tbuild", 1)), "Intern"},
		"wrapped in a comment":      {script("//<![CDATA[\n" + ld("Intern", "") + "\n//]]>"), "Intern"},
		"similar jobs, by address":  {script("[" + ld("Other", `,"url":"/jobs/8"`) + "," + ld("Intern", `,"url":"/jobs/7"`) + "]"), "Intern"},
		"similar jobs, by title":    {`<title>Intern at Acme</title>` + script("["+ld("Other", "")+","+ld("Intern", "")+"]"), "Intern"},
		"a list of jobs is no job":  {`<title>Open positions</title>` + script("["+ld("One", "")+","+ld("Two", "")+"]"), "Open positions"},
		"heading, not careers page": {`<title>Careers at Acme</title><main><h1>Intern</h1>` + long + `</main>`, "Intern"},
	} {
		t.Run(name, func(t *testing.T) {
			r := company(t, map[string]answer{"/jobs/7": says(tt.page)})
			if p := read(t, r, "https://acme.example.com/jobs/7"); p.Title != tt.title {
				t.Errorf("%q (%s)", p.Title, p.StatusProof)
			}
		})
	}
}
