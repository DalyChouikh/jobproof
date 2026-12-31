package source

import (
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/DalyChouikh/jobproof/internal/posting"
)

func adOf(title, company string) answer {
	return says(fmt.Sprintf(`<html><head><title>%s</title><script type="application/ld+json">{"@type":"JobPosting","title":%q,"hiringOrganization":{"name":%q},"employmentType":"INTERN","datePosted":"2026-12-10","jobLocation":{"address":{"addressLocality":"Berlin","addressCountry":"DE"}},"description":%q}</script></head><body><h1>%[1]s</h1><p>%[5]s</p><a href="#">Apply</a></body></html>`, title, title, company, "<p>"+long+"</p>", long))
}

func plainAd(title string) answer {
	return says("<html><head><title>" + title + "</title></head><body><h1>" + title + "</h1><p>Requirements and what you will do. " + long + "</p><a href='#'>Apply now</a></body></html>")
}

func sitemapOf(links ...string) answer {
	return says("<urlset><url><loc>" + strings.Join(links, "</loc></url><url><loc>") + "</loc></url></urlset>")
}

func status(code int) answer {
	return func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code) }
}

const jobs = "https://jobs.example.com"

func board() map[string]answer {
	return map[string]answer{
		"/robots.txt":                       says("User-agent: *\nDisallow: /admin\nSitemap: " + jobs + "/maps.xml"),
		"/maps.xml":                         says("<sitemapindex><sitemap><loc>" + jobs + "/pages.xml</loc></sitemap><sitemap><loc>" + jobs + "/jobs.xml</loc></sitemap></sitemapindex>"),
		"/pages.xml":                        sitemapOf(jobs+"/about", jobs+"/blog/how-to-write"),
		"/jobs.xml":                         sitemapOf(jobs+"/jobs/acme-backend-intern-1", jobs+"/jobs/contoso-backend-intern-2", jobs+"/jobs/acme-sales-intern-3", jobs+"/jobs/fabrikam-backend-engineer-4", jobs+"/jobs/5"),
		"/jobs/acme-backend-intern-1":       adOf("Backend Intern", "Acme"),
		"/jobs/contoso-backend-intern-2":    adOf("Backend Internship", "Contoso"),
		"/jobs/acme-sales-intern-3":         adOf("Sales Intern", "Acme"),
		"/jobs/fabrikam-backend-engineer-4": adOf("Backend Engineer", "Fabrikam"),
		"/jobs/5":                           adOf("Backend Intern in Go", "Tailspin"),
	}
}

func try(pages map[string]answer, link string) (*Trial, error, []string) {
	r, asked := lists(map[string]map[string]answer{"jobs.example.com": pages})
	t, err := r.Try(context.Background(), link)
	return t, err, *asked
}

func TestTryABoard(t *testing.T) {
	for _, link := range []string{jobs, jobs + "/jobs", jobs + "/jobs/acme-backend-intern-1?utm_source=chat"} {
		got, err, _ := try(board(), link)
		if err != nil {
			t.Fatalf("%s: %v", link, err)
		}
		want := Site{Name: "jobs.example.com", Link: jobs, Kind: JobBoard, Way: BySitemap, At: jobs + "/maps.xml", Jobs: "/jobs/*", JobData: true}
		if got.Site != want || got.Jobs != 5 || len(got.Read) != 3 {
			t.Errorf("%s: %+v, %d jobs, %d read", link, got.Site, got.Jobs, len(got.Read))
		}
	}
}

func TestTryOtherWays(t *testing.T) {
	ads := map[string]answer{
		"/open/1/backend-intern": plainAd("Backend Intern"),
		"/open/2/data-intern":    plainAd("Data Intern"),
		"/open/3/cook":           plainAd("Cook"),
	}
	with := func(more map[string]answer) map[string]answer {
		out := map[string]answer{}
		for k, v := range ads {
			out[k] = v
		}
		for k, v := range more {
			out[k] = v
		}
		return out
	}
	zipped := func(w http.ResponseWriter, _ *http.Request) {
		z := gzip.NewWriter(w)
		fmt.Fprintf(z, "<urlset><url><loc>%s/open/1/backend-intern</loc></url><url><loc>%[1]s/open/2/data-intern</loc></url><url><loc>%[1]s/open/3/cook</loc></url></urlset>", jobs)
		_ = z.Close()
	}
	for name, tt := range map[string]struct {
		pages map[string]answer
		link  string
		way   Way
		at    string
	}{
		"rss": {with(map[string]answer{
			"/open": says(`<html><head><meta property="og:site_name" content="Acme"><link rel="alternate" type="application/rss+xml" href="/feed"></head><body>All our jobs</body></html>`),
			"/feed": says("<rss><channel><item><title>Backend Intern</title><link>" + jobs + "/open/1/backend-intern</link></item><item><link>" + jobs + "/open/2/data-intern</link></item></channel></rss>"),
		}), jobs + "/open/1/backend-intern", ByFeed, jobs + "/feed"},
		"atom": {with(map[string]answer{
			"/":     says(`<html><head><link rel="alternate" type="application/atom+xml" href="/feed"></head><body>Hello</body></html>`),
			"/feed": says(`<feed><entry><title>Backend Intern</title><link rel="self" href="https://elsewhere.example/1"/><link href="` + jobs + `/open/1/backend-intern"/></entry><entry><link rel="alternate" href="` + jobs + `/open/2/data-intern"/></entry></feed>`),
		}), jobs + "/open/1/backend-intern", ByFeed, jobs + "/feed"},
		"list pages": {with(map[string]answer{
			"/open":        says(`<a href="/open/1/backend-intern">Backend Intern</a> <a href="/about">About</a> <a rel="next" href="/open?page=2">Next</a>`),
			"/open?page=2": says(`<a href="/open/2/data-intern">Data Intern</a><a href="/open/3/cook">Cook</a>`),
		}), jobs + "/open/1/backend-intern", ByPage, jobs + "/open"},
		"zipped sitemap": {with(map[string]answer{"/sitemap.xml": zipped}), jobs + "/open/1/backend-intern", BySitemap, jobs + "/sitemap.xml"},
	} {
		got, err, _ := try(tt.pages, tt.link)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if got.Site.Way != tt.way || got.Site.At != tt.at || got.Site.Jobs != "/open/*/*" || got.Site.JobData || got.Site.Kind != OneCompany {
			t.Errorf("%s: %+v", name, got.Site)
		}
	}
}

func TestTryKeepsTheUsersOwnSearch(t *testing.T) {
	pages := board()
	pages["/jobs?q=backend"] = says(`<a href="/jobs/acme-backend-intern-1">Backend Intern</a><a href="/jobs/contoso-backend-intern-2">Backend Internship</a>`)
	got, err, _ := try(pages, jobs+"/jobs?q=backend")
	if err != nil || got.Site.Way != ByPage || got.Site.At != jobs+"/jobs?q=backend" || got.Jobs != 2 {
		t.Errorf("%+v %v", got, err)
	}
}

// numberedBoard is a big board that names no job in its addresses.
func numberedBoard(day string) map[string]answer {
	var all strings.Builder
	for i := range mostOfASite + 10 {
		fmt.Fprintf(&all, "<url><loc>%s/job/%08x</loc>%s</url>", jobs, 500+i, day)
	}
	return map[string]answer{
		"/sitemap.xml":   says("<urlset><url><loc>" + jobs + "/jobs/java</loc></url><url><loc>" + jobs + "/jobs/vienna-7</loc></url>" + all.String() + "</urlset>"),
		"/":              says(`<a href="/jobs">Jobs</a>`),
		"/jobs":          says(`<a href="/jobs/java">Java</a><a href="/jobs/vienna-7">Vienna</a><a href="/job/000001f4">Backend Internship at Acme</a><a href="/job/000001f5">Data Engineer at Contoso</a>`),
		"/jobs/java":     says(`<h1>Java Jobs in Vienna</h1><p>We offer the best. Requirements: Java. ` + long + `</p><button>Apply</button><a href="/jobs/vienna-7">Vienna</a><a href="/job/000001f4">Backend Internship at Acme</a><a href="/job/000001f6">Java Developer at Fabrikam</a>`),
		"/job/000001f4":  adOf("Backend Internship", "Acme"),
		"/job/000001f5":  adOf("Data Engineer", "Contoso"),
		"/job/000001f6":  adOf("Java Developer", "Fabrikam"),
		"/jobs/vienna-7": says("<p>Jobs in Vienna</p>"),
		"/job/00000200":  adOf("Cook", "Tailspin"),
	}
}

func TestTryASiteThatOnlyNumbersItsJobs(t *testing.T) {
	for _, page := range []string{"/jobs", "/jobs/java"} {
		got, err, _ := try(numberedBoard(""), jobs+page)
		if err != nil || got.Site.Way != ByPage || got.Site.At != jobs+page || got.Site.Jobs != "/job/*" || got.Jobs != 2 {
			t.Errorf("%s: %+v %v", page, got, err)
		}
	}
	for _, page := range []string{"/", "/job/000001f4"} {
		if _, err, _ := try(numberedBoard(""), jobs+page); !errors.Is(err, errOnlyNumbers) {
			t.Errorf("%s: %v", page, err)
		}
	}
	if got, err, _ := try(numberedBoard("<lastmod>2026-12-20</lastmod>"), jobs+"/job/000001f4"); errors.Is(err, errOnlyNumbers) {
		t.Errorf("the newest can be read first: %+v %v", got, err)
	}
}

func TestABoardIsNotCalledAfterOneCompany(t *testing.T) {
	tried := Site{Name: "Acme", Link: jobs, Kind: OneCompany}
	if got := tried.As(JobBoard); got.Name != "jobs.example.com" || got.Kind != JobBoard {
		t.Errorf("%+v", got)
	}
	if got := tried.As(OneCompany); got != tried {
		t.Errorf("%+v", got)
	}
}

func TestTryAJobSystem(t *testing.T) {
	r, _ := lists(map[string]map[string]answer{
		"jobs.example.com": {"/robots.txt": status(404), "/": says(`<iframe src="https://jobs.lever.co/acme"></iframe><p>Jobs</p>`)},
		"api.lever.co":     {"/v0/postings/acme": says(`[{"text":"Backend Intern","hostedUrl":"https://jobs.lever.co/acme/1","descriptionPlain":"` + long + `","categories":{"location":"Berlin"}}]`)},
	})
	got, err := r.Try(context.Background(), jobs)
	if err != nil {
		t.Fatal(err)
	}
	if want := (Site{Name: "Acme", Link: "https://jobs.lever.co/acme", Kind: OneCompany, Way: BySystem, At: "https://jobs.lever.co/acme"}); got.Site != want || got.Jobs != 1 {
		t.Errorf("%+v", got)
	}
	if h := r.searchSite(context.Background(), wanted, got.Site, nil); titles(h) != "Backend Intern" || h.Problem != "" {
		t.Errorf("%+v", h)
	}
}

func TestTrySaysWhyNot(t *testing.T) {
	change := func(address string, a answer) map[string]answer {
		pages := board()
		pages[address] = a
		return pages
	}
	empty := says(`<html><body><div id="app"></div><script src="/app.js"></script></body></html>`)
	blank := board()
	for address := range blank {
		if strings.HasPrefix(address, "/jobs/") {
			blank[address] = empty
		}
	}
	guarded := board()
	for address := range guarded {
		if strings.HasPrefix(address, "/jobs/") {
			guarded[address] = status(http.StatusForbidden)
		}
	}
	for _, tt := range []struct {
		name  string
		pages map[string]answer
		link  string
		want  error
		most  int // requests, or 0 for any number
	}{
		{"its rules say no", change("/robots.txt", says("User-agent: *\nDisallow: /jobs")), jobs + "/jobs/5", ErrKeepsAway, 1},
		{"its rules say no to the jobs only", change("/robots.txt", says("User-agent: *\nDisallow: /jobs/\nSitemap: "+jobs+"/maps.xml")), jobs, ErrKeepsAway, 5},
		{"its rules can't be read", change("/robots.txt", status(500)), jobs, errNoAnswer, 2},
		{"never opened", nil, "https://www.linkedin.com/jobs/view/1", ErrNeverOpened, 1},
		{"job pages need a browser", blank, jobs, errEmptyPages, 0},
		{"job pages turn programs away", guarded, jobs, errTurnsAway, 6},
		{"no jobs at all", map[string]answer{"/": says("<p>" + long + "</p>")}, jobs, errNoList, 0},
		{"no page looks like a job", map[string]answer{"/": says("<p>" + long + "</p><a href='/x/a'>A</a><a href='/x/b'>B</a>")}, jobs, ErrShowAJob, 0},
	} {
		got, err, asked := try(tt.pages, tt.link)
		if !errors.Is(err, tt.want) || tt.most > 0 && len(asked) > tt.most {
			t.Errorf("%s: %+v, %v after %d requests: %v", tt.name, got, err, len(asked), asked)
		}
	}
	if _, err, _ := try(nil, "https://nowhere.example.com/jobs/1"); err == nil || !strings.Contains(err.Error(), "can't find this site") {
		t.Error(err)
	}
	if _, err, _ := try(nil, "https://jobicy.com/jobs/1"); err == nil || !strings.Contains(err.Error(), "Jobicy already") {
		t.Error(err)
	}
}

func TestSiteSearch(t *testing.T) {
	pages := board()
	pages["/jobs.xml"] = sitemapOf(jobs+"/jobs/acme-backend-intern-1", jobs+"/jobs/contoso-backend-intern-2", jobs+"/jobs/acme-sales-intern-3", jobs+"/jobs/fabrikam-backend-engineer-4", jobs+"/jobs/5",
		jobs+"/jobs/backend-internships-in-berlin", jobs+"/jobs/old-backend-intern-6", "https://elsewhere.example/jobs/backend-intern-7")
	pages["/jobs/backend-internships-in-berlin"] = plainAd("Backend Internships in Berlin")
	pages["/jobs/old-backend-intern-6"] = says(strings.ReplaceAll(`<script type="application/ld+json">{"@type":"JobPosting","title":"Backend Intern","hiringOrganization":{"name":"Northwind"},"datePosted":"2026-01-10","description":"LONG"}</script><h1>Backend Intern</h1><p>LONG</p><a>Apply</a>`, "LONG", long))
	r, asked := lists(map[string]map[string]answer{"jobs.example.com": pages})
	site := Site{Name: "Example Jobs", Link: jobs, Kind: JobBoard, Way: BySitemap, At: jobs + "/maps.xml", Jobs: "/jobs/*", JobData: true}
	h := r.searchSite(context.Background(), wanted, site, []string{jobs + "/jobs/contoso-backend-intern-2"})
	if titles(h) != "Backend Intern, Backend Intern in Go" || h.Problem != "" || h.Unread != 0 {
		t.Errorf("%s, %+v", titles(h), h)
	}
	for _, not := range []string{"fabrikam", "contoso", "elsewhere"} {
		if strings.Contains(strings.Join(*asked, " "), not) {
			t.Errorf("read %s: %v", not, *asked)
		}
	}
	if p := h.Jobs[0]; p.Source != "Example Jobs" || p.Company != "Acme" || p.SeenOn != "" || p.StatusProof != "Example Jobs lists it as open today" {
		t.Errorf("%+v", p)
	}

	site.Kind, site.Name = OneCompany, "Example"
	pages["/jobs/5"] = plainAd("Backend Intern in Go")
	site.JobData = false
	h = r.searchSite(context.Background(), wanted, site, nil)
	last := h.Jobs[len(h.Jobs)-1]
	if last.Title != "Backend Intern in Go" || last.Company != "Example" || last.SeenOn != "2026-12-28" || last.Status != posting.Open {
		t.Errorf("%+v", last)
	}
}

func TestSiteSearchIsPolite(t *testing.T) {
	site := Site{Name: "Example", Link: jobs, Kind: JobBoard, Way: BySitemap, At: jobs + "/maps.xml", Jobs: "/jobs/*", JobData: true}
	var many []string
	pages := board()
	for i := range 100 {
		address := fmt.Sprintf("/jobs/backend-intern-%d", i)
		many = append(many, jobs+address)
		pages[address] = adOf(fmt.Sprintf("Backend Intern %d", i), "Acme")
	}
	pages["/jobs.xml"] = sitemapOf(many...)
	r, asked := lists(map[string]map[string]answer{"jobs.example.com": pages})
	if h := r.searchSite(context.Background(), wanted, site, nil); len(h.Jobs) != mostOfASite || h.Unread != 40 {
		t.Errorf("%d jobs, %d unread, %s", len(h.Jobs), h.Unread, h.Problem)
	}

	for address := range pages {
		if strings.HasPrefix(address, "/jobs/") {
			pages[address] = status(http.StatusForbidden)
		}
	}
	*asked = nil
	if h := r.searchSite(context.Background(), wanted, site, nil); h.Problem != errTurnsAway.Error() || len(*asked) > 4+2*gentlyAtOnce {
		t.Errorf("%+v after %d requests", h, len(*asked))
	}

	for i := range 30 {
		address := fmt.Sprintf("/jobs/backend-intern-%d", i)
		pages[address] = adOf(fmt.Sprintf("Backend Intern %d", i), "Acme")
	}
	h := r.searchSite(context.Background(), wanted, site, nil)
	read, waiting := len(h.Jobs), gentlyAtOnce-1
	if read > 30 || read < 30-waiting || h.Problem != fmt.Sprintf("it let me read only %d of 60 job pages", read) {
		t.Errorf("%d jobs, %q", read, h.Problem)
	}

	pages["/robots.txt"] = says("User-agent: *\nDisallow: /jobs/")
	*asked = nil
	if h := r.searchSite(context.Background(), wanted, site, nil); len(h.Jobs) != 0 || strings.Contains(strings.Join(*asked, " "), "/jobs/") {
		t.Errorf("%+v: %v", h, *asked)
	}
}

func TestTryACompanyWithoutAJobOrWithMany(t *testing.T) {
	var ids []string
	pages := map[string]answer{}
	for i := range 20 {
		ids = append(ids, fmt.Sprintf(`{"id":"%d","jobOpeningName":"Backend Intern %[1]d"}`, i))
		pages[fmt.Sprintf("/careers/%d/detail", i)] = says(fmt.Sprintf(`{"result":{"jobOpening":{"jobOpeningName":"Backend Intern %d","jobOpeningStatus":"Open","description":"%s"}}}`, i, long))
	}
	pages["/careers/list"] = says(`{"result":[` + strings.Join(ids, ",") + `]}`)
	r, asked := lists(map[string]map[string]answer{"acme.bamboohr.com": pages, "api.lever.co": {"/v0/postings/contoso": says("[]")}})
	got, err := r.Try(context.Background(), "https://acme.bamboohr.com/careers/3")
	if err != nil || got.String() != "It works. 20 jobs are on Acme now. I opened these to be sure:" || len(got.Read) != 3 || len(*asked) != 4 {
		t.Errorf("%v %v after %d requests", got, err, len(*asked))
	}
	got, err = r.Try(context.Background(), "https://jobs.lever.co/contoso")
	if err != nil || got.String() != "It works, but Contoso has no open job right now." {
		t.Errorf("%v %v", got, err)
	}
}

func TestKnownAs(t *testing.T) {
	for link, want := range map[string]string{
		"https://www.arbeitnow.com/jobs/companies/a/b": "Arbeitnow",
		"https://spain-devjobs.com/jobs/1":             "Spain Dev Jobs",
		"https://jobs.lever.co/acme/1":                 KnownCompanies,
		"https://jobs.example.com/jobs/1":              "",
		"https://arbeitnow.example.com/jobs/1":         "",
		"https://acme.bamboohr.com/careers/12":         KnownCompanies,
		"https://apply.workable.com/j/AAA111":          "",
	} {
		if got := KnownAs(link); got != want {
			t.Errorf("%s: %q", link, got)
		}
	}
}
