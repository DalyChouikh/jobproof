// Package sift narrows a list of jobs down to the ones the user wants to see now.
package sift

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/DalyChouikh/jobproof/internal/place"
	"github.com/DalyChouikh/jobproof/internal/sentence"
)

// Group holds the tags of one kind. A job fits a group when it has any of the picked ones.
type Group string

const (
	Status  Group = "status"
	Country Group = "country"
	Work    Group = "work"
	Posted  Group = "posted"
	Score   Group = "score"
	Site    Group = "site"
	Wanted  Group = "wanted"
)

// Groups is in the order that the user sees.
var Groups = []Group{Status, Country, Work, Posted, Score, Site, Wanted}

var titles = map[Group]string{Status: "Status", Country: "Country", Work: "Work", Posted: "Posted", Score: "Score", Site: "Job site", Wanted: "Wishes"}

func (g Group) Title() string { return titles[g] }

// Tag is one thing that is true of a job, such as "country:DE".
type Tag string

func (g Group) tag(value string) Tag { return Tag(string(g) + ":" + value) }

func (t Tag) split() (Group, string) {
	g, value, _ := strings.Cut(string(t), ":")
	return Group(g), value
}

func (t Tag) Group() Group {
	g, _ := t.split()
	return g
}

const (
	many      = "many"
	unsaid    = "unsaid"
	mostNamed = 3 // a job that is open in more countries isn't a job in one of them
)

var (
	ages   = []int{7, 30, 90} // days
	scores = []int{80, 70, 60, 50}
	words  = map[Tag]string{
		Country.tag(many): "Many countries", Country.tag(unsaid): "Not named",
		Work.tag("remote"): "Remote", Work.tag("hybrid"): "Hybrid", Work.tag("onsite"): "On site", Work.tag(unsaid): "Not said",
		Wanted.tag("yes"): "Meets all your wishes",
	}
)

func (t Tag) Label() string {
	if s := words[t]; s != "" {
		return s
	}
	switch g, value := t.split(); g {
	case Country:
		return sentence.Capital(place.Name(value))
	case Posted:
		return "Last " + value + " days"
	case Score:
		return value + " or more"
	default:
		return value
	}
}

// step puts the narrowest of the tags first that hold each other, as a month holds a week.
func (t Tag) step() int {
	g, value := t.split()
	number, _ := strconv.Atoi(value)
	switch g {
	case Posted:
		return slices.Index(ages, number)
	case Score:
		return slices.Index(scores, number)
	}
	return 0
}

// vague is 1 for a tag that names nothing.
func vague(t Tag) int {
	if _, value := t.split(); value == many || value == unsaid {
		return 1
	}
	return 0
}

// Job is what the tags of a job come from.
type Job struct {
	Countries []string
	Workplace string
	PostedOn  string
	Source    string
	Status    string
	Checked   bool
	Score     int
	Catch     bool // the user said that they don't want something about it
}

func (j Job) Tags(now time.Time) []Tag {
	var out []Tag
	switch {
	case len(j.Countries) == 0:
		out = append(out, Country.tag(unsaid))
	case len(j.Countries) > mostNamed:
		out = append(out, Country.tag(many))
	default:
		for _, code := range j.Countries {
			out = append(out, Country.tag(code))
		}
	}
	out = append(out, Work.tag(cmp.Or(j.Workplace, unsaid)))
	if day, err := time.Parse(time.DateOnly, j.PostedOn); err == nil {
		for _, days := range ages {
			if day.After(now.AddDate(0, 0, -days-1)) {
				out = append(out, Posted.tag(strconv.Itoa(days)))
			}
		}
	}
	if j.Checked {
		for _, least := range scores {
			if j.Score >= least {
				out = append(out, Score.tag(strconv.Itoa(least)))
			}
		}
		if !j.Catch {
			out = append(out, Wanted.tag("yes"))
		}
	}
	if j.Source != "" {
		out = append(out, Site.tag(j.Source))
	}
	if j.Status != "" {
		out = append(out, Status.tag(j.Status))
	}
	return out
}

// Facet is a tag that the user can pick.
type Facet struct {
	Tag   Tag    `json:"tag"`
	Group Group  `json:"group"`
	Label string `json:"label"`
	Jobs  int    `json:"jobs"`
}

func (f Facet) String() string { return fmt.Sprintf("%s: %s (%d)", f.Group.Title(), f.Label, f.Jobs) }

// Facets leaves out the tags that every job has, because they narrow nothing down.
func Facets(jobs [][]Tag) []Facet {
	count := map[Tag]int{}
	for _, tags := range jobs {
		for _, t := range tags {
			count[t]++
		}
	}
	var out []Facet
	for t, n := range count {
		if n < len(jobs) {
			out = append(out, Facet{t, t.Group(), t.Label(), n})
		}
	}
	slices.SortFunc(out, func(a, b Facet) int {
		return cmp.Or(
			cmp.Compare(slices.Index(Groups, a.Group), slices.Index(Groups, b.Group)),
			cmp.Compare(a.Tag.step(), b.Tag.step()),
			cmp.Compare(vague(a.Tag), vague(b.Tag)),
			cmp.Compare(b.Jobs, a.Jobs),
			cmp.Compare(a.Label, b.Label),
		)
	})
	return out
}

// Fits is true when a job has one of the picked tags in each of their groups.
func Fits(tags, picked []Tag) bool {
	has := func(t Tag) bool { return slices.Contains(tags, t) }
	return !slices.ContainsFunc(picked, func(p Tag) bool {
		return !slices.ContainsFunc(picked, func(other Tag) bool { return other.Group() == p.Group() && has(other) })
	})
}
