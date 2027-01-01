package wish

import (
	"testing"
	"time"

	"github.com/DalyChouikh/jobproof/internal/posting"
	"github.com/DalyChouikh/jobproof/internal/profile"
)

var backendIntern = Wish{Looking: profile.Internship, Areas: []string{"backend", "ai"}, Places: []string{"DE", "remote"}, Home: []string{"TN"}, Since: "2026-10-01"}

func TestTitle(t *testing.T) {
	for _, tt := range []struct {
		title, label string
		want         bool
	}{
		{"Backend Intern", "", true},
		{"Praktikum Softwareentwicklung (m/w/d)", "", true},
		{"Stage - Développeur Python", "", true},
		{"Software Engineer Intern", "", true},
		{"Machine Learning Engineer", "Internship", true},
		{"Forward Deployed Engineer (Intern)", "", true},
		{"Working Student Software Engineering", "", true},
		{"Backend Engineer", "Full-time", false},
		{"Marketing Intern", "", false},
		{"Founder Associate Intern (AI Startup)", "", false},
		{"Mechanical Engineering Intern", "", false},
		{"International Sales Manager", "", false},
	} {
		if got := backendIntern.Title(tt.title, tt.label); got != tt.want {
			t.Errorf("%q (%s): %v, want %v", tt.title, tt.label, got, tt.want)
		}
	}
	job := Wish{Looking: profile.FirstJob, Areas: []string{"backend"}}
	for title, want := range map[string]bool{"Junior Backend Engineer": true, "Backend Engineer": true, "Senior Backend Engineer": false, "Backend Intern": false, "Android Developer": false} {
		if got := job.Title(title, ""); got != want {
			t.Errorf("first job, %q: %v, want %v", title, got, want)
		}
	}
}

func TestOrder(t *testing.T) {
	for address, want := range map[string]Order{
		"northwind-backend-intern-x1y2z3":                First,
		"northwind-technology-consulting-ai-internship-": First,
		"northwind-graduate-engineering-internship-a1b2": Later,
		"northwind-backend-engineer-x1y2z3":              Skip,
		"northwind-marketing-intern-x1y2z3":              Skip,
		"northwind-security-backend-intern-x1y2z3":       First,
	} {
		if got := backendIntern.Order(address); got != want {
			t.Errorf("%s: %d, want %d", address, got, want)
		}
	}
}

func TestAKindOfWorkInTheUsersOwnWords(t *testing.T) {
	w := Wish{Looking: profile.Job, Areas: []string{"Game design"}}
	for title, want := range map[string]bool{"Senior Game Designer": false, "Game Design Lead": true, "Lead, game design (m/f/d)": true, "Backend Engineer": false} {
		if got := w.Title(title, ""); got != want {
			t.Errorf("%q: %v, want %v", title, got, want)
		}
	}
	if got := w.Order("contoso-game-design-lead-x1y2z3"); got != First {
		t.Errorf("%d, want %d", got, First)
	}
	if w.Areas = append(w.Areas, "backend"); !w.Title("Backend Engineer", "") || !w.Title("Game Design Lead", "") || w.Title("Android Developer", "") {
		t.Error("an own kind of work changes what the others find")
	}
}

func TestAnAddressCanHoldTheNameOfACompany(t *testing.T) {
	w := backendIntern
	w.NeverAreas = []string{"security"}
	if got := w.Order("contoso-security-backend-intern-x1y2z3"); got != Later {
		t.Errorf("%d, want %d", got, Later)
	}
	if !w.Fits(&posting.Posting{Title: "Backend Intern - Contoso Security", Company: "Contoso Security", Countries: []string{"DE"}}) {
		t.Error("the company's name counts as the work")
	}
}

func TestPlace(t *testing.T) {
	for _, tt := range []struct {
		name      string
		places    []string
		countries []string
		remote    bool
		want      bool
	}{
		{"the wanted country", []string{"DE"}, []string{"DE"}, false, true},
		{"another country", []string{"DE"}, []string{"FR"}, false, false},
		{"one of several", []string{"DE"}, []string{"FR", "DE"}, false, true},
		{"no place given", []string{"DE"}, nil, false, true},
		{"no place given, but only remote is wanted", []string{"remote"}, nil, false, false},
		{"remote for everybody", []string{"remote"}, nil, true, true},
		{"remote for people at home", []string{"DE", "remote"}, []string{"TN"}, true, true},
		{"remote for people elsewhere", []string{"DE", "remote"}, []string{"US"}, true, false},
		{"on site at home", []string{"DE", "remote"}, []string{"TN"}, false, false},
		{"a country of the EU", []string{"EU"}, []string{"PL"}, false, true},
		{"remote in the EU, for one of its countries", []string{"DE"}, []string{"EU"}, true, true},
		{"anywhere", []string{"anywhere"}, []string{"JP"}, false, true},
	} {
		w := Wish{Places: tt.places, Home: []string{"TN"}}
		if got := w.Place(tt.countries, tt.remote); got != tt.want {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestFits(t *testing.T) {
	w := backendIntern
	w.Never, w.NeverAreas = []string{"Contoso", "PHP"}, []string{"security"}
	for name, p := range map[string]posting.Posting{
		"a company never wanted": {Title: "Backend Intern", Company: "Contoso GmbH", Countries: []string{"DE"}},
		"a word never wanted":    {Title: "PHP Backend Intern", Company: "Acme", Countries: []string{"DE"}},
		"work never wanted":      {Title: "Backend Security Intern", Company: "Acme", Countries: []string{"DE"}},
		"another country":        {Title: "Backend Intern", Company: "Acme", Countries: []string{"FR"}},
	} {
		if w.Fits(&p) {
			t.Errorf("%s fits", name)
		}
	}
	if !w.Fits(&posting.Posting{Title: "Backend Intern", Company: "Acme", Countries: []string{"DE"}}) {
		t.Error("a good job doesn't fit")
	}
}

func TestOutdated(t *testing.T) {
	for _, tt := range []struct {
		posted, seen string
		status       posting.Status
		want         bool
	}{{"2026-09-30", "", posting.Open, true}, {"2026-09-30", "2026-12-28", posting.Open, false}, {"2026-09-30", "2026-11-02", posting.Unknown, true}, {"2026-10-01", "", posting.Unknown, false}, {"", "", posting.Unknown, false}} {
		if got := backendIntern.Outdated(&posting.Posting{PostedOn: tt.posted, SeenOn: tt.seen, Status: tt.status}); got != tt.want {
			t.Errorf("posted %q, seen %q: %v", tt.posted, tt.seen, got)
		}
	}
}

func TestOf(t *testing.T) {
	u := &profile.Profile{Looking: profile.Internship, Country: "TN", WorkIn: []string{"TN", "FR"}, Areas: []string{"backend"}, Places: []string{"DE", "remote"}, Rules: profile.DefaultRules()}
	w := Of(u, time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC))
	if len(w.Home) != 2 || w.Since == "" || w.Since >= "2026-12-28" {
		t.Errorf("%+v", w)
	}
	if got, want := w.String(), "Internships · Backend · Germany, remote"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
	if got := w.Countries(); len(got) != 3 || got[0] != "DE" || got[1] != "TN" {
		t.Errorf("asks for jobs in %v", got)
	}
}
