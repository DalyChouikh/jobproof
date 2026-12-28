package setup

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/DalyChouikh/jobproof/internal/place"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/terms"
	"github.com/DalyChouikh/jobproof/internal/when"
)

const (
	startMonthsOffered = 24
	longestLength      = 24
	studyYearsOffered  = 8
	monthsPerYear      = 12
	oneResume          = "one"
	manyResumes        = "several"
	generalArea        = "general"
	unpaidJobs         = "unpaid"
)

// Field is one thing to pick or to type. A question has one or more of them.
type Field struct {
	Ask      string
	Hint     string
	Options  []Option // none: the answer is typed
	Many     bool
	Optional bool
	Add      bool     // values outside Options are welcome
	Picked   []string // the answer so far
	Example  string

	alias func(string) string
}

func (f *Field) Typed() bool { return len(f.Options) == 0 }

// Matching puts an option known by another name first ("USA", "k8s"), then the
// labels that start with the query, then those that contain it.
func (f *Field) Matching(query string) []Option {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return f.Options
	}
	alias := ""
	if f.alias != nil {
		alias = f.alias(query)
	}
	var named, starts, contains []Option
	for _, o := range f.Options {
		label := strings.ToLower(o.Label)
		switch {
		case o.Value == alias || label == query:
			named = append(named, o)
		case strings.HasPrefix(label, query):
			starts = append(starts, o)
		case strings.Contains(label, query):
			contains = append(contains, o)
		}
	}
	return slices.Concat(named, starts, contains)
}

// Knows reports whether the text is one of the options, under any of its names.
func (f *Field) Knows(text string) bool {
	text = strings.TrimSpace(text)
	return slices.ContainsFunc(f.Options, func(o Option) bool {
		return strings.EqualFold(o.Label, text) || (f.alias != nil && f.alias(text) == o.Value)
	})
}

// Check says what is missing before the values can be taken.
func (f *Field) Check(values []string) error {
	if f.Optional || (len(values) > 0 && strings.TrimSpace(values[0]) != "") {
		return nil
	}
	if f.Typed() {
		return errors.New("type an answer first")
	}
	return errors.New("pick at least one")
}

// plan turns a question into fields. Both functions get the values taken so far,
// one list for each field.
type plan struct {
	field  func(got [][]string) *Field // nil after the last one
	answer func(got [][]string) answer
}

// Guide walks through the fields of one question. Nothing is saved until Save.
type Guide struct {
	question *Question
	plan     plan
	got      [][]string
	earlier  [][]string // what was picked before going back
}

// Guide starts a question, answered already or not, with the saved answer picked.
func (s *Session) Guide(id string) (*Guide, error) {
	q, err := s.question(id)
	if err != nil {
		return nil, err
	}
	return &Guide{question: q, plan: planOf(q, s.p, s.now)}, nil
}

func (g *Guide) Question() *Question { return g.question }

// Field returns nil when every field has its values.
func (g *Guide) Field() *Field {
	f := g.plan.field(g.got)
	if f == nil {
		return nil
	}
	if len(g.got) < len(g.earlier) {
		f.Picked = g.earlier[len(g.got)]
	}
	if f.Add {
		f.Options = withPicked(f.Options, f.Picked)
	}
	return f
}

func withPicked(options []Option, picked []string) []Option {
	var others []Option
	for _, v := range picked {
		if !slices.ContainsFunc(options, func(o Option) bool { return o.Value == v }) {
			others = append(others, Option{v, v})
		}
	}
	return slices.Concat(others, options)
}

func (g *Guide) Take(values []string) {
	i := len(g.got)
	if i < len(g.earlier) && !slices.Equal(g.earlier[i], values) {
		g.earlier = g.earlier[:i]
	}
	g.got = append(g.got, values)
	if i == len(g.earlier) {
		g.earlier = append(g.earlier, values)
	}
}

// Back reopens the field before this one. It returns false at the first field.
func (g *Guide) Back() bool {
	if len(g.got) == 0 {
		return false
	}
	g.got = g.got[:len(g.got)-1]
	return true
}

// NeedsYes is false when picking the option is the yes.
func (g *Guide) NeedsYes() bool { return g.question.Kind == Text }

// Sentence is what Save would keep.
func (g *Guide) Sentence() (string, error) {
	a, err := g.answer()
	if err != nil {
		return "", err
	}
	return a.sentence(), nil
}

func (g *Guide) answer() (answer, error) {
	a := g.plan.answer(g.got)
	return a, a.check()
}

// Save keeps the guide's answer. The caller has shown Sentence and got a yes.
func (s *Session) Save(g *Guide) error {
	a, err := g.answer()
	if err != nil {
		return err
	}
	return s.keep(g.question, a)
}

func planOf(q *Question, p *profile.Profile, now time.Time) plan {
	switch q.ID {
	case "home":
		return homePlan(p)
	case "study":
		return studyPlan(p, now)
	case "timing":
		return timingPlan(p, now)
	case "languages":
		return languagesPlan(p)
	case "places":
		return placesPlan(p)
	case "skills":
		return skillsPlan(p)
	case "resumes":
		return resumesPlan(p)
	case "never":
		return neverPlan(p)
	}
	return choicePlan(q, p)
}

func only(f *Field) func([][]string) *Field {
	return inOrder(func([][]string) *Field { return f })
}

func inOrder(fields ...func(got [][]string) *Field) func([][]string) *Field {
	return func(got [][]string) *Field {
		if len(got) >= len(fields) {
			return nil
		}
		return fields[len(got)](got)
	}
}

func filled(values ...string) []string {
	return slices.DeleteFunc(values, func(v string) bool { return v == "" })
}

func choicePlan(q *Question, p *profile.Profile) plan {
	saved := map[string][]string{"looking": filled(p.Looking), "mandatory": filled(p.Mandatory), "areas": p.Areas}
	return plan{
		field: only(&Field{Ask: q.Ask, Options: q.Options, Many: q.Kind == Multi, Picked: saved[q.ID]}),
		answer: func(got [][]string) answer {
			if q.Kind == Multi {
				return &choice{q: q, Choices: got[0]}
			}
			return &choice{q: q, Choice: got[0][0]}
		},
	}
}

func countries(first ...Option) []Option {
	out := first
	for _, code := range place.Countries() {
		out = append(out, Option{code, place.Name(code)})
	}
	return out
}

func homePlan(p *profile.Profile) plan {
	return plan{
		field: inOrder(
			func([][]string) *Field {
				return &Field{Ask: "Where do you live?", Options: countries(), Picked: filled(p.Country), alias: place.Code}
			},
			func(got [][]string) *Field {
				f := &Field{
					Ask: "Where can you already work without a permit?", Hint: "Pick every country. Most people have only their own.",
					Options: countries(Option{place.EU, "Any EU country, as an EU citizen"}), Many: true, Picked: got[0], alias: place.Code,
				}
				if got[0][0] == p.Country && len(p.WorkIn) > 0 {
					f.Picked = p.WorkIn
				}
				return f
			}),
		answer: func(got [][]string) answer { return &home{Country: got[0][0], WorkIn: got[1]} },
	}
}

func studyPlan(p *profile.Profile, now time.Time) plan {
	saved := profile.Study{Country: p.Country}
	if p.Study != nil {
		saved = *p.Study
	}
	var years []Option
	for y := now.Year(); y <= now.Year()+studyYearsOffered; y++ {
		years = append(years, Option{strconv.Itoa(y), strconv.Itoa(y)})
	}
	return plan{
		field: inOrder(
			func([][]string) *Field {
				return &Field{Ask: "What is the name of your school?", Example: "ISSAT Sousse", Picked: filled(saved.School)}
			},
			func([][]string) *Field {
				return &Field{Ask: "In which country is it?", Options: countries(), Picked: filled(saved.Country), alias: place.Code}
			},
			func([][]string) *Field {
				return &Field{Ask: "In which year do you finish?", Options: years, Picked: filled(saved.Until)}
			}),
		answer: func(got [][]string) answer {
			return &study{School: got[0][0], Country: got[1][0], Until: got[2][0]}
		},
	}
}

func monthsFrom(first when.Month) []Option {
	var out []Option
	for i := range startMonthsOffered + 1 {
		m := when.Of((first.Index()+i)/monthsPerYear, (first.Index()+i)%monthsPerYear+1)
		out = append(out, Option{string(m), m.String()})
	}
	return out
}

func lengthsFrom(first int) []Option {
	var out []Option
	for n := first; n <= longestLength; n++ {
		out = append(out, Option{strconv.Itoa(n), monthCount(n)})
	}
	return out
}

func timingPlan(p *profile.Profile, now time.Time) plan {
	length := func(n int) []string {
		if n == 0 {
			return nil
		}
		return []string{strconv.Itoa(n)}
	}
	fields := []func([][]string) *Field{
		func([][]string) *Field {
			return &Field{Ask: "What is the first month you can start?", Options: monthsFrom(when.Of(now.Year(), int(now.Month()))), Picked: filled(string(p.Start.From))}
		},
		func(got [][]string) *Field {
			return &Field{Ask: "And the last month you could start?", Hint: "Pick the same month if only that one works.", Options: monthsFrom(when.Month(got[0][0])), Picked: filled(string(p.Start.To))}
		},
	}
	if internship(p) {
		fields = append(fields,
			func([][]string) *Field {
				return &Field{Ask: "What is the shortest it can last?", Options: lengthsFrom(1), Picked: length(p.Length.Min)}
			},
			func(got [][]string) *Field {
				shortest, _ := strconv.Atoi(got[2][0])
				return &Field{Ask: "And the longest?", Options: lengthsFrom(shortest), Picked: length(p.Length.Max)}
			})
	}
	return plan{
		field: inOrder(fields...),
		answer: func(got [][]string) answer {
			a := &timing{From: when.Month(got[0][0]), To: when.Month(got[1][0]), needLength: internship(p)}
			if a.needLength {
				a.MinMonths, _ = strconv.Atoi(got[2][0])
				a.MaxMonths, _ = strconv.Atoi(got[3][0])
			}
			return a
		},
	}
}

var levels = []Option{
	{"A1", "A1  A few words"}, {"A2", "A2  Simple sentences"}, {"B1", "B1  Everyday conversations"}, {"B2", "B2  Work and meetings"},
	{"C1", "C1  Fluent"}, {"C2", "C2  Nearly native"}, {"native", "Native"},
}

func languagesPlan(p *profile.Profile) plan {
	var names []string
	level := map[string]string{}
	for _, l := range p.Languages {
		names = append(names, l.Name)
		level[l.Name] = l.Level
	}
	return plan{
		field: func(got [][]string) *Field {
			if len(got) == 0 {
				return &Field{Ask: "Which languages do you speak?", Hint: "I ask your level for each one next.", Options: named(terms.Languages()), Many: true, Add: true, Picked: names, alias: terms.Language}
			}
			if i := len(got) - 1; i < len(got[0]) {
				name := got[0][i]
				return &Field{Ask: "How well do you speak " + name + "?", Options: levels, Picked: filled(level[name])}
			}
			return nil
		},
		answer: func(got [][]string) answer {
			var a tongues
			for i, name := range got[0] {
				a.Languages = append(a.Languages, profile.Language{Name: name, Level: got[i+1][0]})
			}
			return &a
		},
	}
}

func named(values []string) []Option {
	out := make([]Option, len(values))
	for i, v := range values {
		out[i] = Option{v, v}
	}
	return out
}

func placesPlan(p *profile.Profile) plan {
	return plan{
		field: only(&Field{
			Ask: "Where do you want to work?", Hint: "Pick as many as you like.", Many: true, Picked: p.Places, alias: place.Code,
			Options: countries(Option{"remote", "Remote"}, Option{"anywhere", "Any country"}, Option{place.EU, "Any EU country"}),
		}),
		answer: func(got [][]string) answer { return &places{got[0]} },
	}
}

func skillsPlan(p *profile.Profile) plan {
	return plan{
		field: only(&Field{
			Ask: "Which skills could you talk about in an interview?", Hint: "Only those you can answer questions about.",
			Options: named(terms.Skills()), Many: true, Add: true, Picked: p.Skills, alias: terms.Skill,
		}),
		answer: func(got [][]string) answer { return &skills{slices.Clone(got[0])} },
	}
}

func resumesPlan(p *profile.Profile) plan {
	names := map[string]string{}
	var special []string
	for _, r := range p.Resumes {
		if names[r.Area] != "" {
			continue
		}
		names[r.Area] = r.Name
		if r.Area != generalArea {
			special = append(special, r.Area)
		}
	}
	var amount []string
	if len(p.Resumes) > 0 {
		amount = []string{oneResume}
	}
	if len(special) > 0 {
		amount = []string{manyResumes}
	}
	var areas []Option
	for _, a := range terms.Areas {
		if a.ID != generalArea {
			areas = append(areas, Option{a.ID, a.Label})
		}
	}
	nameFor := func(ask, area, usual string) *Field {
		name := names[area]
		if name == "" {
			name = usual
		}
		return &Field{Ask: ask, Hint: "I use this name when I tell you which one to send.", Picked: []string{name}}
	}
	return plan{
		field: func(got [][]string) *Field {
			switch {
			case len(got) == 0:
				return &Field{Ask: "How many resumes do you have?", Options: []Option{{oneResume, "One, for every job"}, {manyResumes, "Several, for different kinds of work"}}, Picked: amount}
			case got[0][0] == oneResume:
				return nil
			case len(got) == 1:
				return &Field{Ask: "Which kinds of work have their own resume?", Hint: "Besides your general one.", Options: areas, Many: true, Picked: special}
			case len(got) == 2:
				return nameFor("What do you call your general resume?", generalArea, "General")
			}
			if i := len(got) - 3; i < len(got[1]) {
				label := terms.AreaLabel(got[1][i])
				usual, _, _ := strings.Cut(label, " and ")
				return nameFor(fmt.Sprintf("What do you call the one for %s?", label), got[1][i], usual)
			}
			return nil
		},
		answer: func(got [][]string) answer {
			if got[0][0] == oneResume {
				return &resumes{[]profile.Resume{{Name: "My resume", Area: generalArea}}}
			}
			a := &resumes{[]profile.Resume{{Name: got[2][0], Area: generalArea}}}
			for i, area := range got[1] {
				a.Resumes = append(a.Resumes, profile.Resume{Name: got[i+3][0], Area: area})
			}
			return a
		},
	}
}

func neverPlan(p *profile.Profile) plan {
	saved := slices.Clone(p.Rules.Never)
	if p.Rules.NeverUnpaid {
		saved = slices.Insert(saved, 0, unpaidJobs)
	}
	return plan{
		field: only(&Field{
			Ask: "Is there anything you never want?", Hint: "Type a company or a word to add it. Pick nothing if everything is fine.",
			Options: []Option{{unpaidJobs, "Unpaid jobs"}}, Many: true, Optional: true, Add: true, Picked: saved,
		}),
		answer: func(got [][]string) answer {
			a := &never{}
			for _, v := range got[0] {
				if v == unpaidJobs {
					a.Unpaid = true
					continue
				}
				a.Words = append(a.Words, v)
			}
			return a
		},
	}
}
