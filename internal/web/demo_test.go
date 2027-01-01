package web

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DalyChouikh/jobproof/internal/application"
	"github.com/DalyChouikh/jobproof/internal/career"
	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/setup"
	"github.com/DalyChouikh/jobproof/internal/source"
	"github.com/DalyChouikh/jobproof/internal/source/sourcetest"
	"github.com/DalyChouikh/jobproof/internal/writing"
)

var (
	demo    = flag.Duration("demo", 0, "serve the page with invented jobs for this long, to look at it")
	demoNew = flag.Bool("newcomer", false, "the demo begins without a profile")
)

func today() time.Time { return time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC) }

// opening is one invented ad. What it leaves empty is what the user wants to hear.
type opening struct {
	title, company, place, host, posted     string
	start, degree, skills, language, permit string
	more, pay, team                         string
}

var openings = []opening{
	{title: "Backend Engineering Intern", company: "Contoso", place: "Barcelona, Spain", host: "spain-devjobs.com", posted: "26 December 2026", pay: "You get 1,400 euros a month before tax.", team: "payments"},
	{title: "Platform Engineering Intern", company: "Fabrikam", place: "Berlin, Germany", host: "germanydevjobs.com", posted: "24 December 2026", permit: "You need the right to work in Germany when you start.", team: "platform"},
	{title: "Full-Stack Developer Intern", company: "Northwind Labs", place: "Lyon, France", host: "francedevjobs.com", posted: "27 December 2026", language: "We speak English every day, and good French helps with our customers.", team: "orders"},
	{title: "Cloud Infrastructure Intern", company: "Tailspin", place: "Munich, Germany", host: "germanydevjobs.com", posted: "22 December 2026", skills: "You know Docker and Linux, and you have used Kubernetes, Terraform or AWS.", team: "hosting"},
	{title: "Data Engineering Intern", company: "Litware", place: "Vienna, Austria", host: "germanydevjobs.com", posted: "21 December 2026", language: "German (B1), useful for calls with the people on site.", team: "reports"},
	{title: "Go Developer Intern", company: "Wingtip", place: "Paris, France", host: "francedevjobs.com", posted: "20 December 2026", team: "routing"},
	{title: "Software Engineering Intern", company: "Acme", place: "Madrid, Spain", host: "spain-devjobs.com", posted: "14 December 2026", more: "You are part of the on-call rotation for one week in your last two months.", team: "search"},
	{title: "DevOps Intern", company: "Contoso", place: "Hamburg, Germany", host: "germanydevjobs.com", posted: "13 December 2026", permit: "Please tell us if you already hold a German work permit.", team: "release"},
	{title: "Machine Learning Engineering Intern", company: "Fabrikam", place: "Munich, Germany", host: "germanydevjobs.com", posted: "7 December 2026", skills: "You know Python and SQL, and you have trained a model with PyTorch.", team: "ranking"},
	{title: "Frontend Developer Intern", company: "Northwind Labs", place: "Toulouse, France", host: "francedevjobs.com", posted: "28 November 2026", skills: "You know TypeScript and React, and you care about how a page feels.", team: "checkout"},
	{title: "Backend Developer Intern (m/f/d) for the Integration of Partner Systems", company: "Tailspin", place: "Cologne, Germany", host: "germanydevjobs.com", posted: "2 August 2026", team: "partner"},
	{title: "Support Engineering Intern", company: "Litware", place: "Hamburg, Germany", host: "germanydevjobs.com", posted: "25 December 2026", language: "You speak fluent German, because our customers do.", team: "support"},
	{title: "Software Developer Intern", company: "Wingtip", place: "Frankfurt, Germany", host: "germanydevjobs.com", posted: "23 December 2026", start: "The internship starts in January 2027 and lasts twelve months.", team: "booking"},
	{title: "Embedded Software Intern", company: "Acme", place: "Stuttgart, Germany", host: "germanydevjobs.com", posted: "18 December 2026", degree: "You are enrolled at a German university for the whole internship.", team: "sensor"},
}

func (o opening) slug() string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' {
			return r
		}
		return '-'
	}, strings.ToLower(o.company+" "+o.title))
}

func (o opening) page() string {
	text := strings.Join([]string{
		o.company + " builds software that teams use every day. You join the " + o.team + " team, a small group of engineers, and work on real features from the first week.",
		"You plan your work with your mentor, write code that others review, and see it go live. Once a month you show the whole company what you built.",
		"### What you bring",
		"- " + cmp.Or(o.degree, "You are in the last year of a Master's or engineering degree."),
		"- " + cmp.Or(o.skills, "You know Go or Java, SQL and Docker, and you have used Kubernetes or AWS."),
		"- " + cmp.Or(o.language, "You write and speak English with ease, at B2 or better."),
		"- A side project or a contribution to open source is a plus.",
		"### What you get",
		cmp.Or(o.start, "The internship starts in March 2027 and lasts six months."),
		"A mentor, a laptop, and two days a week from home. Many of our interns stay with us after their degree.",
		o.pay, cmp.Or(o.permit, "We sponsor visas for interns from outside the EU."), o.more,
		"Send your resume and a few lines about a project that you are proud of. We answer every application within two weeks.",
	}, "\n\n")
	return fmt.Sprintf("# %s at %s\n\n> Open job at %s in %s.\n\nPosted %s. Last checked on the employer's career site: 27 December 2026.\n\n## Facts\n\n- Company: %s\n- Location: %s\n- Employment type: Internship\n\n## Job description\n\n%s", o.title, o.company, o.company, o.place, o.posted, o.company, o.place, text)
}

const (
	newHost  = "jobs.example.com"
	newJob   = "https://" + newHost + "/jobs/wingtip-go-intern-1"
	emptyJob = "https://" + newHost + "/jobs/without-words"
	slowJob  = "https://" + newHost + "/jobs/without-end"
)

var marks = strings.NewReplacer("### What you bring\n\n", "<h3>What you bring</h3>", "### What you get\n\n", "<h3>What you get</h3>", "\n\n", "</p><p>")

// htmlPage is the same ad on a site that jobproof doesn't know yet.
func (o opening) htmlPage() string {
	_, text, _ := strings.Cut(o.page(), "## Job description\n\n")
	data, err := json.Marshal(map[string]any{
		"@type": "JobPosting", "title": o.title, "hiringOrganization": map[string]string{"name": o.company}, "employmentType": "INTERN", "datePosted": "2026-12-27",
		"jobLocation": map[string]any{"address": map[string]string{"addressLocality": "Berlin", "addressCountry": "DE"}}, "description": "<p>" + marks.Replace(text) + "</p>",
	})
	if err != nil {
		panic(err)
	}
	return `<html><head><title>` + o.title + `</title><script type="application/ld+json">` + string(data) + `</script></head><body><h1>` + o.title + `</h1><a href="#">Apply</a></body></html>`
}

// sites stands in for the internet. Each answer takes as long as the wait.
func sites(wait time.Duration) sourcetest.Sites {
	pages := map[string]string{newHost + "/jobs/without-words": "<html><body><div id=app></div></body></html>"}
	lists := map[string]string{newHost: ""}
	for i, company := range []string{"Wingtip", "Contoso", "Litware"} {
		at := fmt.Sprintf("/jobs/%s-go-intern-%d", strings.ToLower(company), i+1)
		pages[newHost+at] = opening{title: "Go Intern", company: company, team: "tools"}.htmlPage()
		pages[newHost+"/jobs"] += `<a href="` + at + `">Go Intern at ` + company + `</a>`
	}
	for _, o := range openings {
		at := "https://" + o.host + "/jobs/" + o.slug()
		pages[o.host+"/jobs/"+o.slug()+".md"] = o.page()
		lists[o.host] += "<url><loc>" + at + "</loc></url>"
	}
	all := sourcetest.Sites{}
	for host, list := range lists {
		pages[host+"/sitemaps/jobs.xml"] = "<urlset>" + list + "</urlset>"
		all[host] = http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
			wait := wait
			if strings.HasSuffix(slowJob, host+q.URL.Path) {
				wait = time.Hour
			}
			select {
			case <-time.After(wait):
			case <-q.Context().Done():
			}
			if page, ok := pages[host+q.URL.Path]; ok {
				_, _ = w.Write([]byte(page))
			} else {
				w.WriteHeader(http.StatusNotFound)
			}
		})
	}
	return all
}

// standIn is an AI that answers after the wait.
type standIn struct {
	check.Agent
	wait  time.Duration
	err   error
	works atomic.Int32
}

func (*standIn) ID() string      { return "stand-in" }
func (*standIn) Name() string    { return "Invented AI" }
func (*standIn) Installed() bool { return true }
func (*standIn) Caution() string { return "It uses your own account." }
func (*standIn) Models() []check.Model {
	models := []check.Model{{ID: "big-2", Name: "Big 2", About: "For hard questions", Usual: true}}
	for _, id := range strings.Fields("big-1.9 big-1.8 small-1 small-0.9 small-0.8 tiny-3 tiny-2 tiny-1") {
		models = append(models, check.Model{ID: id, Name: check.NameOf(id), About: "For quick answers"})
	}
	return models
}
func (*standIn) Setup() check.Setup { return signedOut{}.Setup() }
func (a *standIn) Look(ctx context.Context) check.Readiness {
	select {
	case <-time.After(a.wait / 2):
	case <-ctx.Done():
	}
	return check.Ready
}

type signedOut struct{ check.Agent }

func (signedOut) ID() string                           { return "signed-out" }
func (signedOut) Name() string                         { return "Second AI" }
func (signedOut) Installed() bool                      { return true }
func (signedOut) Caution() string                      { return "" }
func (signedOut) Look(context.Context) check.Readiness { return check.SignedOut }
func (signedOut) Models() []check.Model {
	return []check.Model{{ID: check.OwnChoice, Name: "The one that it suggests", Usual: true}}
}
func (signedOut) Setup() check.Setup {
	return check.Setup{Needs: "An account", Page: "https://ai.example.com", Open: "Open a terminal.", Install: "curl -fsSL https://ai.example.com/install.sh | sh", SignIn: "second login"}
}

type notHere struct{ signedOut }

func (notHere) ID() string      { return "not-here" }
func (notHere) Name() string    { return "Third AI" }
func (notHere) Installed() bool { return false }

const boast = "I know Terraform well."

var factLine = regexp.MustCompile(`(?m)^(F\d+|W1)(?: \(.*?\))?: (.+)$`)

// draft says what the facts say, and boasts once.
func draft(prompt string) string {
	ids := map[string]string{}
	for _, fact := range factLine.FindAllStringSubmatch(prompt, -1) {
		ids[fact[2]] = fact[1]
	}
	var d writing.Draft
	say := func(paragraph int, text, from string) {
		d.Sentences = append(d.Sentences, writing.Sentence{Text: text, Paragraph: paragraph, From: []string{from}})
	}
	for text, id := range ids {
		if id == "W1" {
			say(1, text, id)
		}
	}
	built := ids["Built an API in Go for 12 warehouses"]
	if strings.Contains(prompt, "the headline and the summary") {
		say(1, "Software engineering student, Go and Docker", built)
		say(2, "Built an API in Go for 12 warehouses at Northwind Traders.", built)
	} else {
		say(2, "Last summer I worked at Northwind Traders, where I built an API in Go for 12 warehouses.", built)
		say(2, boast, built)
	}
	b, err := json.Marshal(d)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func (a *standIn) Ask(ctx context.Context, _, prompt, _ string) (*check.Answer, error) {
	if a.works.Add(1) > 1 {
		panic("two AIs work at the same time")
	}
	defer a.works.Add(-1)
	answer := `{"works":true,"languages":[{"name":"English","need":"required","quote":"You write and speak English with ease"}]}`
	if strings.HasPrefix(prompt, "Write a first draft") {
		answer = draft(prompt)
	}
	select {
	case <-time.After(a.wait):
		return &check.Answer{Text: []byte(answer)}, a.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// newcomer starts jobproof for the first time.
func newcomer(t *testing.T, wait time.Duration) Env {
	t.Helper()
	dir := t.TempDir()
	r := source.New("test")
	r.Now, r.Client.Transport = today, sites(wait)
	desk := &application.Desk{Dir: dir, Files: filepath.Join(dir, "files"), Now: today, Agents: []check.Agent{&standIn{wait: 10 * wait}, signedOut{}, notHere{}}}
	return Env{Dir: dir, Version: "1.2.3", Now: today, Reader: r, Desk: desk, Show: func(link string) error {
		t.Log("opens " + link)
		return nil
	}}
}

// invented has answered every question, apart from the open ones.
func invented(t *testing.T, wait time.Duration, open ...string) Env {
	t.Helper()
	env := newcomer(t, wait)
	dir := env.Dir
	u := &profile.Profile{
		Looking: profile.Internship, Country: "TN", WorkIn: []string{"TN"}, Places: []string{"DE", "FR", "ES"}, Areas: []string{"backend", "cloud", "fullstack"}, Degree: "master",
		Study: &profile.Study{School: "Tailspin University", Country: "TN", Until: "2027"}, Start: profile.Start{From: "2027-03", To: "2027-03"}, Length: profile.Length{Min: 4, Max: 6},
		Languages: []profile.Language{{Name: "English", Level: "C1"}, {Name: "French", Level: "C1"}},
		Skills:    []string{"Go", "Java", "SQL", "Docker", "Kubernetes", "Linux", "TypeScript"}, Rules: profile.DefaultRules(),
		Resumes: []profile.Resume{
			{Name: "CV Backend.pdf", Area: "backend", Skills: []string{"Go", "Docker"}},
			{Name: "Sami Ben Ali, resume for cloud and platform jobs, 2027.pdf", Area: "cloud", Skills: []string{"Kubernetes"}},
			{Name: "CV.pdf", Area: "general", Skills: []string{"Go"}},
		},
		Contact: profile.Contact{Name: "Sami Ben Ali", Reach: "sami@example.com"},
		Career: []career.Entry{
			{Kind: career.Job, Title: "Backend intern, Northwind Traders", From: "2026-06", To: "2026-08", Lines: []string{"Built an API in Go for 12 warehouses", "Packed it with Docker, and wrote the tests that run before each release"}},
			{Kind: career.Project, Title: "Next bus", From: "2025-10", To: "2026-02", Lines: []string{"Wrote a page in TypeScript that shows when the next bus leaves", "Counted how late 40 buses were with SQL"}},
			{Kind: career.Education, Title: "Software engineering, Tailspin University", From: "2022-09", To: "2027-09"},
		},
	}
	if err := u.Save(dir); err != nil {
		t.Fatal(err)
	}
	var done []string
	for _, q := range setup.Questions() {
		if !slices.Contains(open, q.ID) {
			done = append(done, q.ID)
		}
	}
	b, err := json.Marshal(map[string]any{"done": done})
	if err == nil {
		err = os.WriteFile(filepath.Join(dir, "setup.json"), b, 0o600)
	}
	if err != nil {
		t.Fatal(err)
	}
	return env
}

func TestDemo(t *testing.T) {
	if *demo == 0 {
		t.Skip("only with -demo 30m")
	}
	ctx, stop := signal.NotifyContext(t.Context(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, *demo)
	defer cancel()
	const wait = 300 * time.Millisecond
	env := invented(t, wait)
	if *demoNew {
		env = newcomer(t, wait)
	}
	if err := Run(ctx, env, func(link string) { fmt.Println(link, env.Dir) }); err != nil {
		t.Fatal(err)
	}
}
