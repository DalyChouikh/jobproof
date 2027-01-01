package score

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DalyChouikh/jobproof/internal/career"
	"github.com/DalyChouikh/jobproof/internal/facts"
	"github.com/DalyChouikh/jobproof/internal/posting"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/verdict"
)

var now = time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)

func user() *profile.Profile {
	return &profile.Profile{Country: "TN", WorkIn: []string{"TN"}, Languages: []profile.Language{{Name: "English", Level: "B2"}}, Areas: []string{"backend", "ai"}, Places: []string{"DE"}, Skills: []string{"Go", "Docker", "PostgreSQL"},
		Resumes: []profile.Resume{{Name: "Master", Area: "general"}, {Name: "AI", Area: "ai"}, {Name: "Go", Area: "backend"}}, Rules: profile.DefaultRules()}
}

func scoreFor(u *profile.Profile, p *posting.Posting) Score {
	p.Status = posting.Open
	f := facts.Find(p, now)
	return Of(p, f, verdict.Decide(p, f, nil, nil, u, now), u, now)
}

func score(p *posting.Posting) Score { return scoreFor(user(), p) }

func TestOldPostingsLosePoints(t *testing.T) {
	text := "You write Go services with Docker and PostgreSQL. Good English skills."
	fresh := score(&posting.Posting{Title: "Backend Intern", Text: text, Countries: []string{"DE"}, PostedOn: "2026-12-20"})
	old := score(&posting.Posting{Title: "Backend Intern", Text: text, Countries: []string{"DE"}, PostedOn: "2026-03-01"})
	seen := score(&posting.Posting{Title: "Backend Intern", Text: text, Countries: []string{"DE"}, PostedOn: "2026-03-01", SeenOn: "2026-12-27"})
	if fresh.AgeLoss != 0 || old.AgeLoss <= seen.AgeLoss || seen.AgeLoss > 5 {
		t.Errorf("losses %d, %d, %d", fresh.AgeLoss, old.AgeLoss, seen.AgeLoss)
	}
	if fresh.Total <= old.Total || fresh.Total > 100 {
		t.Errorf("totals %d, %d", fresh.Total, old.Total)
	}
}

func TestOnlyWhatIsStatedCounts(t *testing.T) {
	s := score(&posting.Posting{Title: "Backend Engineer", Text: "Go, Kubernetes. Good English skills.", Countries: []string{"DE"}})
	sum, of := 0, 0
	for _, p := range s.Parts {
		if p.Why == "" {
			t.Errorf("%s has no reason", p.Name)
		}
		if p.Unknown {
			if p.Got != 0 || p.Name != "Dates" {
				t.Errorf("%+v", p)
			}
			continue
		}
		sum, of = sum+p.Got, of+p.Of
	}
	if of != 85 || s.Checked != of || s.Total != 76 || sum != 65 {
		t.Errorf("%d of %d: %+v", sum, of, s)
	}
	if len(s.Missing) != 1 || s.Missing[0] != "Kubernetes" {
		t.Errorf("missing: %v", s.Missing)
	}
}

func TestTooLittleToCompare(t *testing.T) {
	s := score(&posting.Posting{Title: "Intern", Text: "You learn a lot.", Countries: []string{"DE"}})
	if s.Checked != 10 || s.Total != 50 || s.Cap != "there is too little to compare" {
		t.Errorf("%+v", s)
	}
	if s := score(&posting.Posting{Title: "Intern", Text: "You learn a lot."}); s.Total != 0 || s.Checked != 0 {
		t.Errorf("points from nothing: %+v", s)
	}
}

func TestAnEmptyProfileGetsNoPointsAndLosesNone(t *testing.T) {
	s := scoreFor(&profile.Profile{Rules: profile.DefaultRules()}, &posting.Posting{Title: "Backend Engineer", Text: "Go and Docker.", Countries: []string{"DE"}})
	if s.Checked != 0 || s.Total != 0 {
		t.Errorf("%+v", s)
	}
}

func TestSkillShare(t *testing.T) {
	skills := func(text string) (Part, Score) {
		s := score(&posting.Posting{Title: "Intern", Text: text, Countries: []string{"DE"}})
		return s.Parts[0], s
	}
	const none = -1
	for text, want := range map[string]int{
		"You use Docker.": 40,
		"You use Docker. Kubernetes, Terraform and Helm are a plus.": 40,
		"You use Docker. PostgreSQL, MySQL or MongoDB.":              40,
		"You use Docker and Kubernetes.":                             20,
		"You use Docker and Kubernetes. PostgreSQL is a plus.":       20,
		"You use Docker, PostgreSQL and Kubernetes.":                 27,
		"You use Kubernetes.":                                        0,
		"Kubernetes is a plus.":                                      none,
		"Docker is a plus.":                                          none,
		"You learn a lot.":                                           none,
	} {
		if p, _ := skills(text); p.Unknown != (want == none) || !p.Unknown && p.Got != want {
			t.Errorf("%s %+v, want %d", text, p, want)
		}
	}
	_, s := skills("Python or Java. Docker. Helm is a plus.")
	if len(s.Unmet) != 2 || len(s.Unmet[1].AnyOf) != 2 || !s.Unmet[0].Plus {
		t.Errorf("unmet: %+v", s.Unmet)
	}
}

func TestSkillsShowTheirProof(t *testing.T) {
	u := user()
	u.Career = []career.Entry{
		{Kind: career.Project, Title: "Queue Watcher | Go, Redis", Lines: []string{"A command-line tool for distributed systems"}},
		{Kind: career.Job, Title: "Backend intern", Lines: []string{"Wrote services in Go"}},
	}
	f := facts.Facts{SkillNeeds: []facts.SkillNeed{{AnyOf: []string{"Go"}}, {AnyOf: []string{"Docker"}}, {AnyOf: []string{"Redis"}}, {AnyOf: []string{"distributed systems"}}, {AnyOf: []string{"formal proofs"}}}}
	s := Of(&posting.Posting{}, f, verdict.Result{}, u, now)
	text := strings.Join(s.Lines(), "\n")
	for _, want := range []string{
		"You can prove: Go (Queue Watcher and 1 more), distributed systems (Queue Watcher)",
		"Only in your skills list, with no job or project that names it: Docker",
		"Needed, and not in your profile: Redis",
		"Also asked, but I can't compare it: formal proofs",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("%q isn't in\n%s", want, text)
		}
	}
	if s.Parts[0].Why != "you have 3 of the 4 it asks for" {
		t.Errorf("%+v", s.Parts[0])
	}
}

func TestArea(t *testing.T) {
	for _, x := range []struct {
		mine []string
		ad   []string
		want share
	}{
		{[]string{"backend"}, []string{"backend"}, known(1, "")},
		{[]string{"backend"}, []string{"data", "backend"}, known(1, "")},
		{[]string{"backend"}, []string{"fullstack"}, known(0.5, "")},
		{[]string{"fullstack"}, []string{"frontend"}, known(0.5, "")},
		{[]string{"backend"}, []string{"mobile"}, known(0, "")},
		{[]string{"backend"}, nil, unknown("")},
		{[]string{"general"}, []string{"mobile"}, known(1, "")},
		{nil, []string{"mobile"}, unknown("")},
	} {
		if got := area(facts.Facts{Areas: x.ad}, &profile.Profile{Areas: x.mine}); got.part != x.want.part || got.known != x.want.known || got.why == "" {
			t.Errorf("%v for %v: %+v", x.ad, x.mine, got)
		}
	}
}

func TestLimits(t *testing.T) {
	for _, x := range []struct {
		title, text string
		most        int
	}{
		{"Backend Engineer", "Go, Docker and PostgreSQL. English. 5 years of experience.", 60},
		{"Backend Engineer", "Go, Docker and PostgreSQL. English. Bachelor's degree required.", 70},
		{"Backend Engineer", "Go, Docker and PostgreSQL. English. Fluent German is a must.", 65},
		{"Backend Engineer", "Go, Docker and PostgreSQL. English.", 100},
	} {
		if s := score(&posting.Posting{Title: x.title, Text: x.text, Countries: []string{"DE"}}); s.Total != x.most {
			t.Errorf("%s: %+v, want %d", x.text, s, x.most)
		}
	}
}

func TestResume(t *testing.T) {
	pick := func(u *profile.Profile, title, text string) (string, string) {
		r, why := Resume(facts.Find(&posting.Posting{Title: title, Text: text}, now), u)
		if r == nil {
			return "", why
		}
		return r.Name, why
	}
	for title, want := range map[string]string{"AI Engineer Intern": "AI", "Backend Engineer Intern": "Go", "Software Engineer Intern": "Master", "Mobile Intern": "Master"} {
		if got, why := pick(user(), title, "You use React, Python and LLMs all day."); got != want || why == "" {
			t.Errorf("%s: %s (%s), want %s", title, got, why, want)
		}
	}
	u := user()
	u.Resumes = []profile.Resume{{Name: "One", Area: "general", Skills: []string{"Python"}}, {Name: "Two", Area: "general", Skills: []string{"Go", "Docker"}}}
	if got, why := pick(u, "Software Engineer", "You use Go, Docker and Redis."); got != "Two" || !strings.Contains(why, "names the most of what it needs (2 of 3)") {
		t.Errorf("%s, because %s", got, why)
	}
	if got, why := pick(u, "Software Engineer", "You learn."); got != "One" || why != "the title is general" {
		t.Errorf("%s, because %s", got, why)
	}
	u.Resumes = u.Resumes[:1]
	if got, why := pick(u, "Mobile Engineer", "Swift"); got != "One" || why != "" {
		t.Errorf("%s, because %s", got, why)
	}
	u.Resumes = nil
	if got, _ := pick(u, "Mobile Engineer", "Swift"); got != "" {
		t.Error(got)
	}
}

func TestTheBestProofComesFirst(t *testing.T) {
	entries := []career.Entry{
		{Kind: career.Project, Title: "Old maps", From: "2024", To: "2024"},
		{Kind: career.Project, Title: "Queue Watcher", From: "2026-01", To: "now"},
		{Kind: career.Job, Title: "Intern, Contoso", From: "2025-06", To: "2025-08"},
		{Kind: career.Project, Title: "Bus times", From: "2025", To: "2025"},
	}
	order := func(met ...Met) string {
		var names []string
		for _, p := range (Score{Met: met}).Proofs(entries) {
			names = append(names, p.Name())
		}
		return strings.Join(names, " > ")
	}
	for name, x := range map[string]struct {
		met  []Met
		want string
	}{
		"nothing named":             {nil, "Intern, Contoso > Queue Watcher > Bus times > Old maps"},
		"a plus counts like a tool": {[]Met{{Skill: "Go", Plus: true, In: []string{"Queue Watcher", "Intern, Contoso"}}, {Skill: "PostgreSQL", Work: true, In: []string{"Bus times"}}}, "Intern, Contoso > Queue Watcher > Bus times > Old maps"},
		"what it asks for wins":     {[]Met{{Skill: "Go", Plus: true, In: []string{"Queue Watcher", "Intern, Contoso"}}, {Skill: "PostgreSQL", In: []string{"Bus times"}}}, "Bus times > Intern, Contoso > Queue Watcher > Old maps"},
	} {
		if got := order(x.met...); got != x.want {
			t.Errorf("%s:\n got %s\nwant %s", name, got, x.want)
		}
	}
}

func TestNamesOnlyThePlacesTheUserPicked(t *testing.T) {
	for want, x := range map[string]struct {
		places    []string
		countries []string
		remote    bool
	}{
		"you picked Germany and Spain": {places: []string{"DE", "ES"}, countries: []string{"AL", "DE", "ES", "UA"}},
		"you picked Austria":           {places: []string{"EU"}, countries: []string{"AL", "AT"}, remote: true},
		"you picked remote work":       {places: []string{"DE", "remote"}, countries: []string{"AL"}, remote: true},
		"you picked any place":         {places: []string{"anywhere"}, countries: []string{"AL"}},
		"you didn't pick Albania":      {places: []string{"DE", "remote"}, countries: []string{"AL"}},
		"you didn't pick remote work":  {places: []string{"DE"}, remote: true},
		"your profile names no places": {countries: []string{"AL"}},
		"the ad names no country":      {places: []string{"DE"}},
	} {
		s := scoreFor(&profile.Profile{Places: x.places, Rules: profile.DefaultRules()}, &posting.Posting{Title: "Intern", Countries: x.countries, Remote: x.remote})
		if i := slices.IndexFunc(s.Parts, func(p Part) bool { return p.Name == "Location" }); s.Parts[i].Why != want {
			t.Errorf("%+v: %q, want %q", x, s.Parts[i].Why, want)
		}
	}
}
