package setup

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/DalyChouikh/jobproof/internal/ask"
	"github.com/DalyChouikh/jobproof/internal/career"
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
	noDegree           = "none"
	generalArea        = "general"
	unpaidJobs         = "unpaid"
	areaPrefix         = "area:"
)

// plan turns a question into fields. Both functions get the values taken so far,
// one list for each field.
type plan struct {
	field  func(got [][]string) *ask.Field // nil after the last one
	answer func(got [][]string) answer
	stays  func(got [][]string) bool // the question comes again with what was saved
}

// Guide walks through the fields of one question. Nothing is saved until Save.
type Guide struct {
	question *Question
	plan     plan
	got      [][]string
	earlier  [][]string // what was picked before going back
	read     bool       // the answer was read from files
	same     bool       // the answer changed nothing
}

// Guide starts a question, answered already or not, with the saved answer picked.
func (s *Session) Guide(id string) (*Guide, error) {
	q, err := s.question(id)
	if err != nil {
		return nil, err
	}
	return &Guide{question: q, plan: planOf(q, s.draft(), s.now)}, nil
}

func (g *Guide) Question() *Question { return g.question }

// Field returns nil when every field has its values.
func (g *Guide) Field() *ask.Field {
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

func withPicked(options []ask.Option, picked []string) []ask.Option {
	var others []ask.Option
	for _, v := range picked {
		if !slices.ContainsFunc(options, func(o ask.Option) bool { return o.Value == v }) {
			others = append(others, ask.Option{Value: v, Label: v})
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

func (g *Guide) answer() (answer, error) {
	a := g.plan.answer(g.got)
	return a, a.check()
}

// Save keeps the guide's answer. The user picked or typed each part of it, so there is
// nothing that they would have to confirm.
func (s *Session) Save(g *Guide) error {
	a, err := g.answer()
	if err != nil {
		return err
	}
	if err := s.read(); err != nil {
		return err
	}
	_, g.read = a.(*files)
	_, g.same = a.(*sameFiles)
	return s.keep(g.question, a)
}

// Stays says that the user isn't done with the question once its answer is saved.
func (g *Guide) Stays() bool { return g.plan.stays != nil && g.plan.stays(g.got) }

func planOf(q *Question, p *profile.Profile, now time.Time) plan {
	switch q.ID {
	case "files":
		return filesPlan(p)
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
	case "pay":
		return payPlan(p)
	case "skills":
		return skillsPlan(p)
	case "career":
		return historyPlan(p, now)
	case "links":
		return linksPlan(p)
	case eachResume:
		return shelfPlan(p, false)
	case "areas":
		return areasPlan(q, p)
	case "never":
		return neverPlan(p)
	}
	return choicePlan(q, p)
}

func only(f *ask.Field) func([][]string) *ask.Field {
	return inOrder(func([][]string) *ask.Field { return f })
}

func inOrder(fields ...func(got [][]string) *ask.Field) func([][]string) *ask.Field {
	return func(got [][]string) *ask.Field {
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
	saved := map[string][]string{"looking": filled(p.Looking), "mandatory": filled(p.Mandatory), "degree": filled(p.Degree), "office": {strconv.Itoa(profile.AnyOfficeDays)}}
	if p.Office != nil {
		saved["office"] = []string{strconv.Itoa(*p.Office)}
	}
	return plan{
		field:  only(&ask.Field{Ask: q.Ask, Options: q.Options, Picked: saved[q.ID]}),
		answer: func(got [][]string) answer { return &choice{q: q, Choice: got[0][0]} },
	}
}

// areasPlan puts the kinds of work first that the user has shown already.
func areasPlan(q *Question, p *profile.Profile) plan {
	shown := shownAreas(p)
	var first, others []ask.Option
	for _, o := range q.Options {
		if slices.Contains(shown, o.Value) {
			o.Label += "  In your resume"
			first = append(first, o)
		} else {
			others = append(others, o)
		}
	}
	return plan{
		field: only(&ask.Field{
			Ask: q.Ask, Hint: "For your own, use the words of a job title.",
			Options: slices.Concat(first, others), Many: true, Add: true, Picked: p.Areas, Alias: terms.AreaNamed,
		}),
		answer: func(got [][]string) answer { return &choice{q: q, Choices: slices.Clone(got[0])} },
	}
}

// shownAreas are the kinds of work that the titles of the user's jobs and projects name,
// or that they have a resume for.
func shownAreas(p *profile.Profile) []string {
	var out []string
	for _, r := range p.Resumes {
		out = union(out, []string{r.Area})
	}
	for _, e := range p.Career {
		if e.Kind == career.Job || e.Kind == career.Project {
			out = union(out, terms.AreasIn(e.Title))
		}
	}
	return without(out, []string{generalArea})
}

func countries(first ...ask.Option) []ask.Option {
	out := first
	for _, code := range place.Countries() {
		out = append(out, ask.Option{Value: code, Label: place.Name(code)})
	}
	return out
}

func homePlan(p *profile.Profile) plan {
	return plan{
		field: inOrder(
			func([][]string) *ask.Field {
				return &ask.Field{Ask: "Where do you live?", Options: countries(), Picked: filled(p.Country), Alias: place.Code}
			},
			func(got [][]string) *ask.Field {
				f := &ask.Field{
					Ask: "Where can you already work without a permit?", Hint: "For most people, it's only their own country.",
					Options: countries(ask.Option{Value: place.EU, Label: "Any EU country, as an EU citizen"}), Many: true, Picked: got[0], Alias: place.Code,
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
	var years []ask.Option
	for y := now.Year(); y <= now.Year()+studyYearsOffered; y++ {
		years = append(years, ask.Option{Value: strconv.Itoa(y), Label: strconv.Itoa(y)})
	}
	return plan{
		field: inOrder(
			func([][]string) *ask.Field {
				return &ask.Field{Ask: "What is the name of your school?", Example: "ISSAT Sousse", Picked: filled(saved.School)}
			},
			func([][]string) *ask.Field {
				return &ask.Field{Ask: "In which country is it?", Options: countries(), Picked: filled(saved.Country), Alias: place.Code}
			},
			func([][]string) *ask.Field {
				return &ask.Field{Ask: "In which year do you finish?", Options: years, Picked: filled(saved.Until)}
			}),
		answer: func(got [][]string) answer {
			return &study{School: got[0][0], Country: got[1][0], Until: got[2][0]}
		},
	}
}

func monthsFrom(first when.Month) []ask.Option {
	var out []ask.Option
	for i := range startMonthsOffered + 1 {
		m := when.Of((first.Index()+i)/monthsPerYear, (first.Index()+i)%monthsPerYear+1)
		out = append(out, ask.Option{Value: string(m), Label: m.String()})
	}
	return out
}

func lengthsFrom(first int) []ask.Option {
	var out []ask.Option
	for n := first; n <= longestLength; n++ {
		out = append(out, ask.Option{Value: strconv.Itoa(n), Label: monthCount(n)})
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
	fields := []func([][]string) *ask.Field{
		func([][]string) *ask.Field {
			return &ask.Field{Ask: "What is the first month you can start?", Options: monthsFrom(when.Of(now.Year(), int(now.Month()))), Picked: filled(string(p.Start.From))}
		},
		func(got [][]string) *ask.Field {
			return &ask.Field{Ask: "And the last month you could start?", Options: monthsFrom(when.Month(got[0][0])), Picked: filled(string(p.Start.To))}
		},
	}
	if internship(p) {
		fields = append(fields,
			func([][]string) *ask.Field {
				return &ask.Field{Ask: "What is the shortest it can last?", Options: lengthsFrom(1), Picked: length(p.Length.Min)}
			},
			func(got [][]string) *ask.Field {
				shortest, _ := strconv.Atoi(got[2][0])
				return &ask.Field{Ask: "And the longest?", Options: lengthsFrom(shortest), Picked: length(p.Length.Max)}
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

var levels = []ask.Option{
	{Value: "A1", Label: "A1  A few words"}, {Value: "A2", Label: "A2  Simple sentences"}, {Value: "B1", Label: "B1  Everyday conversations"}, {Value: "B2", Label: "B2  Work and meetings"},
	{Value: "C1", Label: "C1  Fluent"}, {Value: "C2", Label: "C2  Nearly native"}, {Value: "native", Label: "Native"},
}

func languagesPlan(p *profile.Profile) plan {
	var names []string
	level := map[string]string{}
	for _, l := range p.Languages {
		names = append(names, l.Name)
		level[l.Name] = l.Level
	}
	return plan{
		field: func(got [][]string) *ask.Field {
			if len(got) == 0 {
				return &ask.Field{Ask: "Which languages do you speak?", Options: named(terms.Languages()), Many: true, Add: true, Picked: names, Alias: terms.Language}
			}
			if i := len(got) - 1; i < len(got[0]) {
				name := got[0][i]
				return &ask.Field{Ask: "How well do you speak " + name + "?", Options: levels, Picked: filled(level[name])}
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

func named(values []string) []ask.Option {
	out := make([]ask.Option, len(values))
	for i, v := range values {
		out[i] = ask.Option{Value: v, Label: v}
	}
	return out
}

func placesPlan(p *profile.Profile) plan {
	return plan{
		field: only(&ask.Field{
			Ask: "Where do you want to work?", Many: true, Picked: p.Places, Alias: place.Code,
			Options: countries(ask.Option{Value: "remote", Label: "Remote"}, ask.Option{Value: "anywhere", Label: "Any country"}, ask.Option{Value: place.EU, Label: "Any EU country"}),
		}),
		answer: func(got [][]string) answer { return &places{got[0]} },
	}
}

func skillsPlan(p *profile.Profile) plan {
	return plan{
		field: only(&ask.Field{
			Ask:     "Which skills could you talk about in an interview?",
			Options: named(terms.Skills()), Many: true, Add: true, Picked: p.Skills, Alias: terms.Skill,
		}),
		answer: func(got [][]string) answer { return &skills{slices.Clone(got[0])} },
	}
}

func neverPlan(p *profile.Profile) plan {
	options := []ask.Option{{Value: unpaidJobs, Label: "Unpaid jobs"}}
	for _, a := range terms.Areas {
		if a.ID != generalArea && !slices.Contains(p.Areas, a.ID) {
			options = append(options, ask.Option{Value: areaPrefix + a.ID, Label: a.Label + " jobs"})
		}
	}
	var saved []string
	if p.Rules.NeverUnpaid {
		saved = append(saved, unpaidJobs)
	}
	for _, a := range p.Rules.NeverAreas {
		saved = append(saved, areaPrefix+a)
	}
	saved = append(saved, p.Rules.Never...)
	return plan{
		field: only(&ask.Field{
			Ask: "Is there anything you never want?", Hint: "You can also type a company or a word.",
			Options: options, Many: true, Optional: true, Add: true, Picked: saved,
			Alias: func(typed string) string { return areaPrefix + terms.AreaNamed(typed) },
		}),
		answer: func(got [][]string) answer {
			a := &never{wanted: p.Areas}
			for _, v := range got[0] {
				area, isArea := strings.CutPrefix(v, areaPrefix)
				if !isArea {
					area = terms.AreaNamed(v)
				}
				switch {
				case v == unpaidJobs:
					a.Unpaid = true
				case isArea || slices.Contains(p.Areas, area):
					a.Areas = append(a.Areas, area)
				default:
					a.Words = append(a.Words, v)
				}
			}
			return a
		},
	}
}
