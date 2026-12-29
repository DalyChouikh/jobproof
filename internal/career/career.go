// Package career holds what the user has done: jobs, projects, studies and
// certificates, each in the words of the file it comes from.
package career

import (
	"slices"
	"strings"
	"time"

	"github.com/DalyChouikh/jobproof/internal/quote"
	"github.com/DalyChouikh/jobproof/internal/terms"
)

type Kind string

const (
	Job         Kind = "job"
	Project     Kind = "project"
	Education   Kind = "education"
	Certificate Kind = "certificate"
	Other       Kind = "other" // volunteering, awards, clubs
)

var Kinds = []Kind{Job, Project, Education, Certificate, Other}

type Entry struct {
	Kind  Kind     `yaml:"kind" json:"kind"`
	Title string   `yaml:"title" json:"title"`
	From  Date     `yaml:"from,omitempty" json:"from,omitempty"`
	To    Date     `yaml:"to,omitempty" json:"to,omitempty"`
	Lines []string `yaml:"lines,omitempty" json:"lines,omitempty"`
	File  string   `yaml:"file,omitempty" json:"file,omitempty"`
}

// Skills are the ones this entry proves, because it names them.
func (e Entry) Skills() []string {
	return terms.FindSkills(e.Title + "\n" + strings.Join(e.Lines, "\n"))
}

// Name is the title without the list of tools that often follows it.
func (e Entry) Name() string {
	name, _, _ := strings.Cut(e.Title, " | ")
	return name
}

// Names tells whether this entry says these words.
func (e Entry) Names(words string) bool {
	return quote.Names(e.Title+"\n"+strings.Join(e.Lines, "\n"), words)
}

func (e Entry) Same(o Entry) bool {
	return e.Kind == o.Kind && strings.EqualFold(e.Title, o.Title) && e.From == o.From && e.To == o.To
}

// Merge adds the entries that aren't there yet. The same job is often in several
// resumes, so the longer description stays.
func Merge(have, more []Entry) []Entry {
	out := slices.Clone(have)
	for _, e := range more {
		i := slices.IndexFunc(out, e.Same)
		switch {
		case i < 0:
			out = append(out, e)
		case len(strings.Join(e.Lines, "")) > len(strings.Join(out[i].Lines, "")):
			out[i] = e
		}
	}
	return out
}

// Months is how long the dated jobs last together. Two jobs at the same time count
// once. Years without months leave a range: 2023 to 2024 is 1 to 24 months.
func Months(entries []Entry, now time.Time) (least, most int) {
	surely, maybe := map[int]bool{}, map[int]bool{}
	mark := func(months map[int]bool, from, to int) {
		for m := from; m <= min(to, Now.month(now)); m++ {
			months[m] = true
		}
	}
	for _, e := range entries {
		if e.Kind != Job || e.From == "" {
			continue
		}
		to := e.To
		if to == "" {
			to = e.From
		}
		mark(surely, e.From.last(now), to.first(now))
		mark(maybe, e.From.first(now), to.last(now))
	}
	return len(surely), len(maybe)
}

// Last is when this ended, for sorting: "now" comes after every date.
func (e Entry) Last() Date {
	if e.To == "" {
		return e.From
	}
	return e.To
}
