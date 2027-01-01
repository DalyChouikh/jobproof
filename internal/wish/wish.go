// Package wish tells from a job's title, place and date if it is worth reading for a user.
package wish

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/DalyChouikh/jobproof/internal/facts"
	"github.com/DalyChouikh/jobproof/internal/place"
	"github.com/DalyChouikh/jobproof/internal/posting"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/quote"
	"github.com/DalyChouikh/jobproof/internal/terms"
)

const (
	remote   = "remote"
	anywhere = "anywhere"
	general  = "general"
)

// Wish is the part of a profile that a search needs.
type Wish struct {
	Looking    string   `json:"looking"`
	Areas      []string `json:"areas"`
	Places     []string `json:"places"`
	Home       []string `json:"home"` // where the user lives, or may work without a permit
	Never      []string `json:"never,omitempty"`
	NeverAreas []string `json:"never_areas,omitempty"` // areas that the user never wants
	Since      string   `json:"since"`                 // the oldest day of a job that nobody confirms to be open
}

func Of(u *profile.Profile, now time.Time) Wish {
	w := Wish{Looking: u.Looking, Areas: u.Areas, Places: u.Places, Never: u.Rules.Never, NeverAreas: u.Rules.NeverAreas, Since: u.Rules.Since(now)}
	for _, c := range append([]string{u.Country}, u.WorkIn...) {
		if c != "" && !slices.Contains(w.Home, c) {
			w.Home = append(w.Home, c)
		}
	}
	return w
}

var kinds = map[string]string{profile.Internship: "Internships", profile.FirstJob: "First jobs", profile.Freelance: "Freelance work"}

func (w Wish) String() string { return strings.Join(w.Parts(), " · ") }

// Parts says in a few words what the user looks for.
func (w Wish) Parts() []string {
	parts := []string{cmp.Or(kinds[w.Looking], "Jobs")}
	if !w.any() {
		var areas []string
		for _, a := range w.Areas {
			areas = append(areas, terms.AreaLabel(a))
		}
		parts = append(parts, strings.Join(areas, ", "))
	}
	if !w.Anywhere() {
		var places []string
		for _, c := range w.Places {
			places = append(places, place.Name(c))
		}
		parts = append(parts, strings.Join(places, ", "))
	}
	for _, a := range w.NeverAreas {
		parts = append(parts, "no "+terms.AreaLabel(a))
	}
	return parts
}

// Fits is only about what a user looks for. If they can apply is up to the verdict.
func (w Wish) Fits(p *posting.Posting) bool {
	return w.Title(p.Title, p.Employment) && w.Place(p.Countries, p.Remote) && !w.refuses(p)
}

func (w Wish) refuses(p *posting.Posting) bool {
	return slices.ContainsFunc(w.Never, func(word string) bool { return quote.Names(p.Company+"\n"+p.Title, word) }) ||
		slices.ContainsFunc(w.NeverAreas, func(area string) bool { return terms.About(p.OwnTitle(), area) })
}

// Outdated is true for an old job that no employer confirms to be open.
func (w Wish) Outdated(p *posting.Posting) bool {
	confirmed := p.Status == posting.Open && p.SeenOn != ""
	return p.PostedOn != "" && p.PostedOn < w.Since && !confirmed
}

// Title takes the site's own label for the kind of job too, because titles such as
// "Summer Program" don't name it.
func (w Wish) Title(title, label string) bool { return w.kind(title, label) && w.work(title) }

func (w Wish) kind(title, label string) bool {
	intern := facts.Intern.Says(title) || facts.Intern.Says(label)
	switch w.Looking {
	case profile.Internship:
		return intern
	case profile.FirstJob:
		return !intern && !facts.Senior(title)
	case profile.Freelance:
		return facts.Freelance.Says(title) || facts.Freelance.Says(label)
	}
	return !intern
}

func (w Wish) work(title string) bool {
	role := terms.Role(title)
	switch areas := terms.AreasIn(role); {
	case w.names(title):
		return true
	case !terms.Software(title) || w.OnlyOwnAreas():
		return false
	case w.any():
		return true
	case len(areas) > 0:
		return w.wants(areas)
	case terms.Software(role):
		return true
	}
	areas := terms.AreasIn(title)
	return len(areas) == 0 || w.wants(areas)
}

// names tells whether a title has the user's own words for a kind of work.
func (w Wish) names(title string) bool { return len(terms.OwnAreasIn(title, w.Areas)) > 0 }

// OnlyOwnAreas says that none of the kinds of work is one that jobproof knows by itself.
func (w Wish) OnlyOwnAreas() bool { return len(w.Areas) > 0 && len(w.OwnAreas()) == len(w.Areas) }

// OwnAreas are the kinds of work that the user named in their own words.
func (w Wish) OwnAreas() []string {
	var out []string
	for _, a := range w.Areas {
		if terms.IsOwnArea(a) {
			out = append(out, a)
		}
	}
	return out
}

func (w Wish) any() bool { return len(w.Areas) == 0 || slices.Contains(w.Areas, general) }

func (w Wish) wants(areas []string) bool {
	return slices.ContainsFunc(areas, func(a string) bool { return slices.Contains(w.Areas, a) || terms.CloseArea(a, w.Areas) })
}

// Order is how soon to read a job that is known only by its address.
type Order int

const (
	Skip Order = iota
	Later
	First
)

// Order judges an address such as "northwind-backend-intern". It can't tell the company
// from the title there, so it rules out less than Title does.
func (w Wish) Order(address string) Order {
	words := strings.ReplaceAll(address, "-", " ")
	switch {
	case !w.kind(words, "") || !terms.Technical(words) && !w.names(words):
		return Skip
	case slices.ContainsFunc(w.NeverAreas, func(area string) bool { return terms.About(words, area) }):
		return Later
	case w.names(words) || terms.Software(words) && (w.any() || w.wants(terms.AreasIn(words))):
		return First
	}
	return Later
}

// Place keeps a job that doesn't say where it is. A remote job in a country is for
// people who live there.
func (w Wish) Place(countries []string, isRemote bool) bool {
	if len(countries) == 0 {
		return isRemote || !w.OnlyRemote()
	}
	return slices.ContainsFunc(countries, func(c string) bool { return w.Country(c) || isRemote && w.Remote() && covers(w.Home, c) })
}

// Country tells whether the user wants to work in a country, or in "EU".
func (w Wish) Country(code string) bool {
	return w.Anywhere() || covers(w.Places, code)
}

// Countries names every place to look in, for a site that takes one country at a time.
// Remote work can also be for people who live where the user does.
func (w Wish) Countries() []string {
	var out []string
	for _, c := range append(slices.Clone(w.Places), w.Home...) {
		if c != remote && c != anywhere && w.Place([]string{c}, true) && !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	return out
}

func (w Wish) Anywhere() bool { return len(w.Places) == 0 || slices.Contains(w.Places, anywhere) }

func (w Wish) Remote() bool { return w.Anywhere() || slices.Contains(w.Places, remote) }

func (w Wish) OnlyRemote() bool { return len(w.Places) == 1 && w.Places[0] == remote }

func covers(list []string, code string) bool {
	return place.Covers(list, code) || code == place.EU && slices.ContainsFunc(list, place.InEU)
}
