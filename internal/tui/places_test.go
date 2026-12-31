package tui

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/DalyChouikh/jobproof/internal/search"
	"github.com/DalyChouikh/jobproof/internal/source"
	"github.com/DalyChouikh/jobproof/internal/source/sourcetest"
)

const board = "https://jobs.example.com"

// newBoard is an invented job board with a few jobs, of one company or of many.
func newBoard(companies ...string) http.Handler {
	pages := http.NewServeMux()
	list := ""
	for i, c := range companies {
		address := fmt.Sprintf("/jobs/%s-backend-intern-%d", strings.ToLower(c), i+1)
		list += `<a href="` + address + `">Backend Intern at ` + c + `</a>`
		pages.Handle(address, sourcetest.Page(strings.ReplaceAll(page, `"name":"Acme"`, `"name":"`+c+`"`)))
	}
	pages.Handle("/jobs", sourcetest.Page(list))
	return pages
}

func withBoard(t *testing.T, companies ...string) *person {
	t.Helper()
	p := boards(t, intern("Acme", ""))
	p.env.Reader.Client.Transport.(sourcetest.Sites)["jobs.example.com"] = newBoard(companies...)
	return p
}

func (p *person) sources() *search.Sources {
	p.t.Helper()
	s, err := search.LoadSources(p.env.Dir)
	if err != nil {
		p.t.Fatal(err)
	}
	return s
}

func TestALinkFromANewSiteCanBecomeAPlaceToLook(t *testing.T) {
	p := withBoard(t, "Contoso", "Fabrikam", "Tailspin")
	p.do("c", board+"/jobs/contoso-backend-intern-1", "enter")
	p.sees("ASK FIRST", "Contoso")
	p.do("esc")
	p.sees("Look for jobs on jobs.example.com too?", "Yes, try it", "Not now", "don't ask again")
	p.do("enter")
	p.sees("It works. 3 jobs are on jobs.example.com now", "Backend Intern · Fabrikam · Berlin", "What is this site?", "▌ A job board", "one company", "Don't add it")
	p.do("enter")
	p.sees("Added. I look for jobs on jobs.example.com from now on", "All 1")
	want := source.Site{Name: "jobs.example.com", Link: board, Kind: source.JobBoard, Way: source.ByPage, At: board + "/jobs", Jobs: "/jobs/*", JobData: true}
	if s := p.sources(); len(s.Sites) != 1 || s.Sites[0] != want {
		t.Errorf("%+v", s.Sites)
	}
	p.do("n")
	p.sees("All 3", "Fabrikam", "Tailspin", "Acme")
	p.misses("Contoso")

	p.do("esc", "c", board+"/jobs/fabrikam-backend-intern-2", "enter", "esc")
	p.sees("All 2")
}

func TestNoToANewSite(t *testing.T) {
	p := withBoard(t, "Contoso", "Fabrikam")
	link := board + "/jobs/contoso-backend-intern-1"
	p.do("c", link, "enter", "esc", "down", "enter")
	p.sees("All 1")
	p.do("c", link, "enter", "esc", "enter")
	p.sees("What is this site?")
	p.do("down", "down", "enter")
	p.sees("All 1")
	p.do("c", link, "enter", "esc", "up", "enter")
	p.sees("I won't ask about jobs.example.com again")
	p.do("c", link, "enter", "esc")
	p.sees("All 1")
	if s := p.sources(); len(s.Sites) != 0 {
		t.Errorf("%+v", s)
	}
}

func TestANewSiteThatCantBeSearched(t *testing.T) {
	p := sitDown(t, true)
	p.do("c", "https://acme.example.com/jobs/1", "enter", "esc", "enter")
	p.sees("! I found no list of its jobs that a program can read", "Try another link", "Leave it")
	p.do("enter")
	p.sees("Which site?")
	p.do("esc")
	p.sees("All 1")
	p.do("c", "https://acme.example.com/jobs/1", "enter", "esc", "enter", "up", "enter")
	p.sees("I won't ask about acme.example.com again")
}

func TestAListOfJobsCanBecomeAPlaceToLook(t *testing.T) {
	p := withBoard(t, "Contoso", "Contoso", "Contoso")
	p.do("c", board+"/jobs", "enter")
	p.sees("general page", "Look for jobs on this site")
	p.do("down", "enter")
	p.sees("It works. 3 jobs", "▌ The website of one company")
	p.do("enter")
	p.sees("Added. I look for jobs on Contoso from now on")
}

func TestPlaces(t *testing.T) {
	p := withBoard(t, "Contoso", "Fabrikam")
	p.do("n")
	p.sees("All 1", "w job sites")
	p.do("w")
	p.sees("Job sites I look in", "Press a to add your own", "▌ [✓] Companies in your list", "[✓] Himalayas", "remote jobs", "a add a site", "space on or off")
	p.misses("x remove")
	p.do("a")
	p.sees("Which site?", "a search you made there")
	p.do("https://acme.example.com/jobs", "enter")
	p.sees("I found no list")
	p.do("enter", board+"/jobs", "enter", "enter")
	p.sees("Added.", "[✓] jobs.example.com", "a job board you added", "x remove")
	p.do("esc")
	p.sees("All 3", "Contoso", "Fabrikam")
	p.do("w", "space")
	p.sees("[ ] jobs.example.com", "I leave out jobs.example.com")
	p.do("esc")
	p.sees("All 1")
	p.do("w", "space", "x")
	p.sees("Removed jobs.example.com")
	p.misses("[✓] jobs.example.com")
	p.do("x", "down")
	if s := p.sources(); len(s.Sites) != 0 || !slices.Equal(s.Off, []string{"EURES"}) {
		t.Errorf("%+v", s)
	}
}

func TestJobSitesFromTheFirstScreen(t *testing.T) {
	p := withBoard(t, "Contoso", "Fabrikam")
	p.sees("No jobs yet", "Press w to see the job sites I look in", "w job sites")
	p.do("w", "a", board+"/jobs", "enter", "enter")
	p.sees("Added.", "[✓] jobs.example.com")
	p.do("esc")
	p.sees("No jobs yet")
	p.do("n")
	p.sees("All 3", "Contoso", "Fabrikam")
}

func TestJobSitesDuringASearch(t *testing.T) {
	p := withBoard(t, "Contoso", "Fabrikam")
	h := newHunt(p.env, p.app.look)
	h.run()
	first := h.running
	if keys := keyLine(h.keys(), 80); keys != "w job sites  ·  esc stop" {
		t.Error(keys)
	}
	if h.press("w") == nil || h.running != first {
		t.Error("looking at the job sites must not stop the search")
	}
	h.update(placesMsg{})
	if h.running != nil || h.start() == nil || h.running == first {
		t.Error("a change of the job sites must start the search again")
	}
	h.stop()
}

func TestEveryPlaceIsOff(t *testing.T) {
	p := boards(t)
	s := p.sources()
	for _, x := range s.Places() {
		if err := s.Switch(x.Name, false); err != nil {
			t.Fatal(err)
		}
	}
	p.do("n")
	p.sees("I have no place to look in", "w job sites")
	p.do("w", "up", "space", "esc")
	p.sees("Nothing new fits you right now")
}
