package tui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/DalyChouikh/jobproof/internal/application"
	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/setup"
	"github.com/DalyChouikh/jobproof/internal/source"
	"github.com/DalyChouikh/jobproof/internal/source/sourcetest"
	"github.com/DalyChouikh/jobproof/internal/store"
)

const page = `<html><head><script type="application/ld+json">{"@type":"JobPosting","title":"Backend Intern","hiringOrganization":{"name":"Acme"},"jobLocation":{"address":{"addressLocality":"Berlin","addressCountry":"DE"}},"description":"<p>You write services in Go with Docker.</p><p>Fluent German is a must.</p><p>Good English skills.</p><p>Duration: 6 months. Start: March 2027.</p><p>We have a nice office in the middle of the city, and a small team that likes to share what it knows.</p>"}</script></head><body></body></html>`

const ad = "Data Intern\nYou clean data with SQL and Python, and you make dashboards with us.\nYou are a student. English is required. Duration: 5 months."

func now() time.Time { return time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC) }

// person uses the app as somebody at an 80 by 24 terminal does.
type person struct {
	t   *testing.T
	env Env
	app *app
}

func sitDown(t *testing.T, finished bool) *person {
	t.Helper()
	r := source.New("test")
	r.Now, r.Client.Transport = now, sourcetest.Sites{"acme.example.com": sourcetest.Page(page), "empty.example.com": sourcetest.Page(`<html><body><div id="root"></div></body></html>`)}
	dir := t.TempDir()
	p := &person{t: t, env: Env{Dir: dir, Now: now, Reader: r, Desk: &application.Desk{Dir: dir, Files: filepath.Join(dir, "files"), Now: now}}}
	if finished {
		finishSetup(t, p.env)
	}
	p.open()
	return p
}

func finishSetup(t *testing.T, env Env) {
	t.Helper()
	s, err := env.setup()
	if err != nil {
		t.Fatal(err)
	}
	for id, text := range map[string]string{
		"files": "none", "degree": "bachelor", "career": "none", "links": "none", "looking": "1", "home": "I live in Tunisia and can work only there", "study": "ISSAT Sousse in Tunisia, until 2027", "mandatory": "1",
		"timing": "February to April 2027, for 4 to 6 months", "languages": "English B2, French B1", "areas": "1", "places": "Germany", "office": "3", "pay": "any",
		"skills": "Go, Docker", "never": "unpaid jobs",
	} {
		if s.Profile().Looking == "" {
			if _, err := s.AnswerText("looking", "1"); err != nil {
				t.Fatal(err)
			}
		}
		u, err := s.AnswerText(id, text)
		if err == nil && !u.Saved {
			_, err = s.Confirm(id)
		}
		if err != nil {
			t.Fatal(id, err)
		}
	}
}

func (p *person) open() {
	p.t.Helper()
	a, err := newApp(p.env)
	if err != nil {
		p.t.Fatal(err)
	}
	p.app = a
	p.send(tea.WindowSizeMsg{Width: 80, Height: 24})
	p.run(a.top().start())
}

func (p *person) send(msg tea.Msg) {
	p.t.Helper()
	_, cmd := p.app.Update(msg)
	p.run(cmd)
	p.fits()
}

// run does what Bubble Tea does with a command, one after the other.
func (p *person) run(cmd tea.Cmd) {
	p.t.Helper()
	if cmd == nil {
		return
	}
	switch msg := cmd().(type) {
	case nil, spinner.TickMsg:
	case tea.BatchMsg:
		for _, c := range msg {
			p.run(c)
		}
	default:
		if cmds, ok := sequence(msg); ok {
			for _, c := range cmds {
				p.run(c)
			}
			return
		}
		p.send(msg)
	}
}

func (p *person) fits() {
	p.t.Helper()
	lines := strings.Split(p.app.draw(), "\n")
	if len(lines) > p.app.height {
		p.t.Errorf("%d lines on a screen of %d:\n%s", len(lines), p.app.height, p.screen())
	}
	for _, l := range lines {
		if w := lipgloss.Width(l); w > p.app.width {
			p.t.Errorf("%d columns on a screen of %d: %q", w, p.app.width, ansi.Strip(l))
		}
	}
}

func (p *person) screen() string { return ansi.Strip(p.app.draw()) }

var named = map[string]tea.KeyPressMsg{
	"enter": {Code: tea.KeyEnter}, "esc": {Code: tea.KeyEscape}, "up": {Code: tea.KeyUp}, "down": {Code: tea.KeyDown}, "tab": {Code: tea.KeyTab},
	"space": {Code: tea.KeySpace, Text: " "}, "backspace": {Code: tea.KeyBackspace}, "end": {Code: tea.KeyEnd}, "pgdown": {Code: tea.KeyPgDown},
}

// do presses the named keys, and types everything else.
func (p *person) do(actions ...string) {
	p.t.Helper()
	for _, a := range actions {
		if k, ok := named[a]; ok {
			p.send(k)
			continue
		}
		for _, r := range a {
			if r == ' ' {
				p.send(named["space"])
				continue
			}
			p.send(tea.KeyPressMsg{Code: r, Text: string(r)})
		}
	}
}

func (p *person) sees(wanted ...string) {
	p.t.Helper()
	s := p.screen()
	for _, w := range wanted {
		if !strings.Contains(s, w) {
			p.t.Errorf("%q isn't on the screen:\n%s", w, s)
		}
	}
}

func (p *person) misses(unwanted string) {
	p.t.Helper()
	if s := p.screen(); strings.Contains(s, unwanted) {
		p.t.Errorf("%q is on the screen:\n%s", unwanted, s)
	}
}

func (p *person) profile() *profile.Profile {
	p.t.Helper()
	u, err := profile.Load(p.env.Dir)
	if err != nil {
		p.t.Fatal(err)
	}
	return u
}

func (p *person) jobs() []*store.Job {
	p.t.Helper()
	st, err := p.env.tracker()
	if err != nil {
		p.t.Fatal(err)
	}
	defer st.Close()
	list, err := st.List(store.Filter{})
	if err != nil {
		p.t.Fatal(err)
	}
	return list
}

func (p *person) track(jobs ...check.Pasted) {
	p.t.Helper()
	c, err := check.New(p.env.Dir, p.env.Reader, now)
	if err != nil {
		p.t.Fatal(err)
	}
	for _, j := range jobs {
		if _, err := c.Text(j); err != nil {
			p.t.Fatal(err)
		}
	}
	p.open()
}

func TestFirstVisitIsTheSetup(t *testing.T) {
	p := sitDown(t, false)
	p.sees("Hello!", "1 of 17", "Where is your resume?")
	p.do("down", "down", "enter")
	p.sees("2 of 17", "What are you looking for?")
	p.do("enter")
	p.sees("Where do you live?")
	p.do("tunis", "enter", "enter")
	p.sees("I understood:", "You live in Tunisia. You can work without a permit in Tunisia.")
	if p.profile().Country != "" {
		t.Error("saved before the yes")
	}
	p.do("enter", "ISSAT Sousse", "enter", "enter", "2027", "down", "enter")
	p.sees("You study at ISSAT Sousse in Tunisia, until 2027.")
	p.do("enter")
	p.do("enter")
	p.sees("What is the first month you can start?")
	p.do("february", "enter", "april", "enter", "down", "down", "down", "enter", "down", "down", "enter")
	p.sees("You can start from February to April 2027, for 4 to 6 months.")
	p.do("enter", "eng", "enter", "french", "enter", "enter")
	p.sees("How well do you speak English?")
	p.do("down", "down", "down", "enter", "down", "down", "enter")
	p.sees("You speak English (B2) and French (B1).")
	p.do("enter")
	p.sees("What is your highest degree?")
	p.do("down", "down", "enter", "space", "enter")
	p.sees("Where do you want to work?")
	p.do("space", "deutschland", "enter", "enter", "enter")
	p.sees("How many days a week could you work in the office?")
	p.do("up", "up", "enter")
	p.sees("Is there a least pay that you would accept?")
	p.do("down", "enter")
	p.sees("In which currency?")
	p.do("enter")
	p.sees("How much per month, before tax?")
	p.do("a lot", "enter")
	p.sees("Type the amount as a number", "How much per month, before tax?")
	p.do("backspace", "backspace", "backspace", "backspace", "backspace", "1200", "enter")
	p.sees("You want at least €1,200 a month, before tax.")
	p.do("enter")
	p.sees("Which skills")
	p.do("golang", "enter", "k8s", "enter", "design thinking", "enter")
	p.sees("✓ Go, Kubernetes, design thinking")
	p.do("enter", "enter")
	p.sees("Which jobs, projects and studies can you show?")
	p.do("Backend intern, Northwind Labs", "enter", "enter")
	p.sees("What is “Backend intern, Northwind Labs”?")
	p.do("enter", "june 2026", "enter")
	p.sees("And when did it end?")
	p.do("down", "down", "down", "down", "down", "enter", "golang", "enter", "enter")
	p.sees("Jobs: Backend intern, Northwind Labs (June 2026 to August 2026).")
	p.do("enter")
	p.sees("Which links do you show employers?")
	p.do("github.com/sami-exemple", "enter", "enter", "enter")
	p.sees("Is there anything you never want?")
	p.do("space", "Acme", "enter", "enter")
	p.sees("I'll warn you about unpaid jobs. When I search, I leave out jobs that name")
	p.do("enter")
	p.sees("All set.", "No jobs yet")

	u := p.profile()
	if u.Looking != profile.Internship || u.Length != (profile.Length{Min: 4, Max: 6}) || len(u.Languages) != 2 || strings.Join(u.Places, " ") != "remote DE" || strings.Join(u.Skills, ",") != "Go,Kubernetes,design thinking" || !u.Rules.NeverUnpaid ||
		u.Degree != "bachelor" || *u.Office != 3 || u.Pay.String() != "€1,200 a month" || len(u.Career) != 1 || strings.Join(u.Career[0].Skills(), " ") != "Go" || len(u.Links) != 1 {
		t.Errorf("%+v", u)
	}
	p.open()
	p.sees("No jobs yet")
}

func TestSetupContinuesAndGoesBack(t *testing.T) {
	p := sitDown(t, false)
	p.do("down", "down", "enter", "enter")
	p.open()
	p.sees("Welcome back", "3 of 16", "Where do you live?")
	p.do("xyz")
	p.sees("Nothing matches")
	p.do("esc")
	p.sees("Afghanistan")
	p.do("esc")
	p.sees("What are you looking for?")
	p.do("esc")
	p.sees("Where is your resume?")
	p.do("esc")
	p.sees("Your setup isn't finished")
	p.do("c")
	p.sees("Where do you live?", "I need these answers")
}

func TestCheckALink(t *testing.T) {
	p := sitDown(t, true)
	p.do("c", "https://acme.example.com/jobs/1", "enter")
	p.sees("Backend Intern", "Acme · Berlin, Germany", "? ASK FIRST", "“Fluent German is a must.”", "check again")
	p.do("s", "down", "enter", "sent the PDF", "enter")
	p.sees("is now applied")
	p.do("r")
	p.sees("Checked again")
	p.do("end")
	p.sees("https://acme.example.com/jobs/1", "sent the PDF", "To apply → Applied", "Applied   28 Dec 2026")
	p.misses("2026-12-28")
	p.do("esc", "esc")
	p.sees("All 1", "Ask first 1", "Applied")
	if j := p.jobs(); len(j) != 1 || j[0].Status != "Applied" || j[0].AppliedOn != "2026-12-28" {
		t.Errorf("%+v", j)
	}
}

func TestAPageThatStaysEmptyCanBeShownInTheBrowser(t *testing.T) {
	p := sitDown(t, true)
	var shown string
	p.env.Show = func(link string) error { shown = link; return nil }
	p.open()
	p.do("c", "https://empty.example.com/careers/1?utm_source=x", "enter")
	p.sees("! I couldn't read this page", "The job may", "Open it in my browser", "Try the same link again")
	p.do("enter")
	p.sees("The page opens in your browser")
	if shown != "https://empty.example.com/careers/1?utm_source=x" {
		t.Errorf("showed %q", shown)
	}
	p.send(tea.PasteMsg{Content: ad})
	p.do("tab")
	p.sees("What is the job title?")
}

func TestAListAsksForTheJobsOwnLink(t *testing.T) {
	p := sitDown(t, true)
	p.env.Show = func(string) error { t.Error("opened a page that has no job"); return nil }
	p.open()
	p.do("c", "https://empty.example.com/careers", "enter")
	p.sees("general page", "copy its own link")
	p.misses("Open it in my browser")
	p.misses("may still be open")
	p.do("enter")
	p.sees("Which job?")
}

func TestTheSameLinkAgain(t *testing.T) {
	p := sitDown(t, true)
	p.do("c", "https://empty.example.com/careers/1", "enter", "down", "enter")
	p.sees("I couldn't read this page", "Try the same link again")
}

func TestALinkThatCantBeReadLeadsToTheText(t *testing.T) {
	for _, link := range []string{"https://empty.example.com/careers/1", "https://www.linkedin.com/jobs/view/1"} {
		p := sitDown(t, true)
		p.do("c", link, "enter")
		p.sees("Paste the text of the job", "Try another link")
		p.misses("--text")
		p.do("enter")
		p.send(tea.PasteMsg{Content: ad})
		p.do("tab")
		p.sees("What is the job title?", "Data Intern")
		p.do("enter", "enter")
		p.sees("Type an answer first")
		p.do("Tailspin", "enter", "enter")
		p.sees("Does it still take applications?")
		p.do("esc", "esc")
		p.sees("Which company is it?", "Tailspin")
		p.do("enter", "enter", "enter")
		p.sees("Data Intern", "Tailspin", "Seen open on its page today")
		if j := p.jobs(); len(j) != 1 || j[0].URL != link {
			t.Errorf("%+v", j)
		}
	}
}

func TestPastingAnAdInTheListChecksIt(t *testing.T) {
	p := sitDown(t, true)
	p.send(tea.PasteMsg{Content: ad})
	p.sees("What does the job say?", "You clean data")
	p.do("esc")
	p.sees("Which job?")
	p.send(tea.PasteMsg{Content: "nonsense\n"})
	p.do("enter")
	p.sees(`isn't a link`, "Which job?")
}

func TestListFilters(t *testing.T) {
	p := sitDown(t, true)
	p.track(
		check.Pasted{Text: ad, Company: "Tailspin", Location: "Berlin, Germany", SeenOpen: true},
		check.Pasted{Text: strings.Replace(ad, "Data", "Backend", 1) + " Start: October 2027.", Company: "Contoso", Location: "Lyon", SeenOpen: true},
	)
	p.sees("All 2")
	p.do("tab", "tab", "tab")
	p.sees("Contoso")
	p.misses("Tailspin")
	p.do("esc", "/", "tails")
	p.sees("Tailspin", "All 1")
	p.misses("Contoso")
	p.do("esc", "f")
	p.sees("Country: France (1)", "Country: Germany (1)")
	p.misses("Status: To apply") // both have it
	p.do("down", "space", "enter")
	p.sees("Germany", "Tailspin", "All 1")
	p.misses("Contoso")
	p.do("tab", "tab", "tab")
	p.sees("No job fits")
	p.do("esc")
	p.sees("All 2")
}

func TestLongListScrolls(t *testing.T) {
	p := sitDown(t, true)
	var many []check.Pasted
	for _, c := range "ABCDEFGHIJKLMNOPQRSTUVWXYZ" {
		many = append(many, check.Pasted{Text: ad, Company: "Company " + string(c), Title: strings.Repeat("A very long title ", 9), Location: "Llanfairpwllgwyngyll"})
	}
	p.track(many...)
	p.sees("Company Z", "more")
	p.do("end")
	p.sees("Company A ")
	p.misses("more")
}

func TestChangeOneAnswer(t *testing.T) {
	p := sitDown(t, true)
	p.do("p")
	p.sees("What you told me", "You live in Tunisia")
	p.do("down", "down", "enter")
	p.sees("Where do you live?", "▌ Tunisia")
	p.do("france", "enter")
	p.sees("[✓] France")
	p.misses("[✓] Tunisia")
	p.do("enter", "down", "enter")
	p.sees("Where do you live?")
	if c := p.profile().Country; c != "TN" {
		t.Error("changed after a no:", c)
	}
	p.do("enter", "enter", "enter")
	p.sees("Saved.", "You live in France")
}

func TestGoodToKnowIsOnTheJob(t *testing.T) {
	p := sitDown(t, true)
	p.track(check.Pasted{Text: ad + "\nYou take part in the on-call rotation.\nWillingness to travel up to 25% of the time.\nNo cover letter needed.", Title: "Data Intern", Company: "Contoso"})
	p.do("enter")
	for range 30 {
		p.do("down")
		if strings.Contains(p.screen(), "Cover letter     Not needed") {
			break
		}
	}
	p.sees("Good to know", "On call          On-call duty comes with the job", "│ “You take part in the on-call rotation.”", "Travel           Up to 25% of the time", "Cover letter     Not needed")
}

func TestPostingCantControlTheTerminal(t *testing.T) {
	p := sitDown(t, true)
	p.track(check.Pasted{Text: ad + "\nFluent German\x1b[2J\x1b]0;owned\x07 is a must.", Title: "Intern\x1b[2J\u202e", Company: "Acme\x07"})
	list := p.app.draw()
	p.do("enter")
	for _, s := range []string{list, p.app.draw()} {
		if strings.Contains(s, "\x1b[2J") || strings.Contains(s, "\x07") || strings.Contains(s, "\u202e") {
			t.Errorf("%q", s)
		}
	}
}

func TestSmallWindow(t *testing.T) {
	p := sitDown(t, true)
	p.track(check.Pasted{Text: ad, Company: "Tailspin"})
	p.send(tea.WindowSizeMsg{Width: 30, Height: 8})
	p.do("enter", "esc", "p", "down", "down", "enter", "esc", "esc", "c", "tab", "esc", "esc", "f", "esc", "s")
}

func TestPromptAddsOnlyWhatIsNew(t *testing.T) {
	s, err := setup.Open(t.TempDir(), now())
	if err != nil {
		t.Fatal(err)
	}
	g, err := s.Guide("skills")
	if err != nil {
		t.Fatal(err)
	}
	p := newPrompt(newLook(true), g.Field())
	p.edit(tea.PasteMsg{Content: "golang"})
	if p.adds() || p.rows[0].Value != "Go" {
		t.Errorf("golang: %v", p.rows)
	}
	p.escape()
	p.edit(tea.PasteMsg{Content: "Fortran"})
	if !p.adds() {
		t.Error("Fortran can't be added")
	}
}
