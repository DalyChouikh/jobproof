// Package score sorts jobs from 0 to 100, and never changes a verdict. Only what
// the ad states and the profile answers counts.
package score

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/DalyChouikh/jobproof/internal/career"
	"github.com/DalyChouikh/jobproof/internal/facts"
	"github.com/DalyChouikh/jobproof/internal/place"
	"github.com/DalyChouikh/jobproof/internal/posting"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/terms"
	"github.com/DalyChouikh/jobproof/internal/verdict"
)

// Part is one line of the score. An unknown part counts neither for nor against.
type Part struct {
	Name    string `json:"name"`
	Got     int    `json:"got"`
	Of      int    `json:"of"`
	Unknown bool   `json:"unknown,omitempty"`
	Why     string `json:"why,omitempty"`
}

// Met is a skill the job asks for and the user has. In names the jobs and projects
// that prove it; without any, the user only listed it.
type Met struct {
	Skill string   `json:"skill"`
	Plus  bool     `json:"plus,omitempty"`
	Work  bool     `json:"in_work,omitempty"`
	In    []string `json:"in,omitempty"`
}

type Score struct {
	Total      int               `json:"total"`
	Checked    int               `json:"checked"` // points that the ad and the profile let me check
	Parts      []Part            `json:"parts"`
	AgeLoss    int               `json:"age_loss,omitempty"`
	Cap        string            `json:"cap,omitempty"`
	Met        []Met             `json:"met_needs,omitempty"`
	Unmet      []facts.SkillNeed `json:"unmet_needs,omitempty"`
	Missing    []string          `json:"missing_skills,omitempty"`
	NotCounted []string          `json:"not_counted,omitempty"` // asked for, but outside every list I know
}

// Lines explain the skills and the total in plain words, for a person.
func (s Score) Lines() []string {
	var out []string
	if s.Cap != "" {
		out = append(out, fmt.Sprintf("It can't go over %d, because %s.", s.Total+s.AgeLoss, s.Cap))
	}
	if s.AgeLoss > 0 {
		out = append(out, fmt.Sprintf("It loses %d because the ad isn't new.", s.AgeLoss))
	}
	var proven, listed []string
	for _, m := range s.Met {
		if len(m.In) == 0 {
			listed = append(listed, m.Skill)
			continue
		}
		where := m.In[0]
		if len(m.In) > 1 {
			where += fmt.Sprintf(" and %d more", len(m.In)-1)
		}
		proven = append(proven, m.Skill+" ("+where+")")
	}
	var needed, pluses []string
	for _, n := range s.Unmet {
		if skills := strings.Join(n.AnyOf, " or "); n.Plus {
			pluses = append(pluses, skills)
		} else {
			needed = append(needed, skills)
		}
	}
	for _, x := range []struct {
		say    string
		skills []string
	}{
		{"You can prove", proven},
		{"Only in your skills list, with no job or project that names it", listed},
		{"Needed, and not in your profile", needed},
		{"Only a plus, so it costs nothing", pluses},
		{"Also asked, but I can't compare it", s.NotCounted},
	} {
		if len(x.skills) > 0 {
			out = append(out, x.say+": "+strings.Join(x.skills, ", "))
		}
	}
	return out
}

const (
	full        = 100
	half        = 0.5
	fewestToSum = 50 // fewer checked points than this say too little about a job
)

// Of scores the facts that the verdict was decided on.
func Of(p *posting.Posting, f facts.Facts, r verdict.Result, u *profile.Profile, now time.Time) Score {
	var s Score
	pt := u.Rules.Points
	got := 0
	add := func(name string, of int, x share) {
		part := Part{Name: name, Of: of, Unknown: !x.known, Why: x.why}
		if x.known {
			part.Got = int(math.Round(x.part * float64(of)))
			got += part.Got
			s.Checked += of
		}
		s.Parts = append(s.Parts, part)
	}
	add("Skills", pt.Skills, s.skills(f, u))
	add("Area", pt.Track, area(f, u))
	add("Dates", pt.Start, rows(r, "the ad gives no dates", "your dates fit", "Start", "Length"))
	add("Language", pt.Language, rows(r, "I found no language that it asks for", "you speak what it asks for", "Language"))
	add("Location", pt.Location, location(p, r, u))

	if s.Checked > 0 {
		s.Total = int(math.Round(float64(full*got) / float64(s.Checked)))
	}
	if limit, why := highest(r, s.Checked); limit < s.Total {
		s.Total, s.Cap = limit, why
	}
	s.AgeLoss = min(s.Total, age(p, now))
	s.Total -= s.AgeLoss
	return s
}

// share is what one part gets, or that it can't be known.
type share struct {
	part  float64
	known bool
	why   string
}

func unknown(why string) share { return share{why: why} }

func known(part float64, format string, args ...any) share {
	return share{part, true, fmt.Sprintf(format, args...)}
}

// skills compares what the job needs with what the user knows. A plus that the user
// lacks costs nothing, and one they have earns nothing.
func (s *Score) skills(f facts.Facts, u *profile.Profile) share {
	needed, met, asked := 0, 0, true
	for _, n := range f.SkillNeeds {
		var mine []Met
		listed := false
		for _, name := range n.AnyOf {
			listed = listed || slices.Contains(terms.Skills(), name)
			if in := provenIn(name, u.Career); has(u.Skills, name) || len(in) > 0 && !slices.Contains(terms.Skills(), name) {
				mine = append(mine, Met{name, n.Plus, n.Work, in})
			} else if !slices.Contains(s.Missing, name) {
				s.Missing = append(s.Missing, name)
			}
		}
		s.Met = append(s.Met, mine...)
		switch {
		case len(mine) == 0 && !listed:
			s.NotCounted = append(s.NotCounted, strings.Join(n.AnyOf, " or "))
			continue
		case len(mine) == 0:
			s.Unmet = append(s.Unmet, n)
		}
		if n.Plus {
			continue
		}
		needed++
		asked = asked && !n.Work
		if len(mine) > 0 {
			met++
		}
	}
	switch {
	case needed == 0:
		return unknown("the ad names no skill that you need")
	case len(u.Skills) == 0:
		return unknown("your profile has no skills yet")
	case !asked:
		return known(float64(met)/float64(needed), "it asks for none; you have %d of the %d it works with", met, needed)
	}
	return known(float64(met)/float64(needed), "you have %d of the %d it asks for", met, needed)
}

func has(list []string, name string) bool {
	return slices.ContainsFunc(list, func(s string) bool { return strings.EqualFold(s, name) })
}

func provenIn(skill string, entries []career.Entry) []string {
	var out []string
	for _, e := range entries {
		if slices.Contains(e.Skills(), skill) || !slices.Contains(terms.Skills(), skill) && e.Names(skill) {
			out = append(out, e.Name())
		}
	}
	return out
}

func area(f facts.Facts, u *profile.Profile) share {
	switch {
	case len(u.Areas) == 0:
		return unknown("your profile names no kind of work")
	case slices.Contains(u.Areas, "general"):
		return known(1, "you take any kind of software work")
	case len(f.Areas) == 0:
		return unknown("the ad doesn't name the kind of work")
	}
	var close string
	for _, a := range f.Areas {
		if slices.Contains(u.Areas, a) {
			return known(1, "%s is what you look for", terms.AreaLabel(a))
		}
		if terms.CloseArea(a, u.Areas) {
			close = a
		}
	}
	if close != "" {
		return known(half, "%s is close to what you look for", terms.AreaLabel(close))
	}
	return known(0, "%s isn't what you look for", terms.AreaLabel(f.Areas[0]))
}

var worth = map[verdict.Level]float64{verdict.Can: 1, verdict.Ask: half, verdict.Cant: 0}

// rows takes the worst of the verdict's answers to these checks.
func rows(r verdict.Result, silent, fits string, checks ...string) share {
	worst := unknown(silent)
	for _, x := range r.Rows {
		if !slices.Contains(checks, x.Check) || worst.known && worth[x.Level] >= worst.part {
			continue
		}
		worst = known(worth[x.Level], "%s", fits)
		if x.Level != verdict.Can {
			worst.why = strings.ToLower(x.Why[:1]) + x.Why[1:]
		}
	}
	return worst
}

func location(p *posting.Posting, r verdict.Result, u *profile.Profile) share {
	switch {
	case len(u.Places) == 0:
		return unknown("your profile names no places")
	case len(p.Countries) == 0 && !p.Remote:
		return unknown("the ad names no country")
	}
	picked := slices.DeleteFunc(slices.Clone(p.Countries), func(c string) bool { return !place.Covers(u.Places, c) })
	where := place.Names(picked)
	switch {
	case len(picked) > 0:
	case p.Remote && slices.Contains(u.Places, "remote"):
		where = "remote work"
	case slices.Contains(u.Places, "anywhere"):
		where = "any place"
	case len(p.Countries) == 0:
		return known(0, "you didn't pick remote work")
	default:
		return known(0, "you didn't pick %s", place.Names(p.Countries))
	}
	if permit := rows(r, "", "", "Right to work"); permit.known && permit.part < 1 {
		return known(permit.part, "you picked %s, but the right to work isn't settled", where)
	}
	if office := rows(r, "", "", "Office"); office.known && office.part < 1 {
		return known(office.part, "you picked %s, but the days in the office aren't settled", where)
	}
	return known(1, "you picked %s", where)
}

type limit struct {
	total int
	why   string
}

var limits = map[string]map[verdict.Level]limit{
	"Language":    {verdict.Cant: {50, "a required language is missing"}, verdict.Ask: {65, "the language isn't settled"}},
	"Kind of job": {verdict.Cant: {50, "it isn't the kind of job you look for"}, verdict.Ask: {65, "it may not be the kind of job you look for"}},
	"Experience":  {verdict.Ask: {60, "your profile doesn't show the experience it asks for"}},
	"Degree":      {verdict.Ask: {70, "your profile doesn't show the degree it asks for"}},
}

func highest(r verdict.Result, checked int) (int, string) {
	lowest := limit{total: full}
	if checked < fewestToSum {
		lowest = limit{fewestToSum, "there is too little to compare"}
	}
	for _, x := range r.Rows {
		if l, ok := limits[x.Check][x.Level]; ok && l.total < lowest.total {
			lowest = l
		}
	}
	return lowest.total, lowest.why
}

func age(p *posting.Posting, now time.Time) int {
	d, err := time.Parse(time.DateOnly, p.PostedOn)
	if err != nil {
		return 0
	}
	days := int(now.Sub(d).Hours() / 24)
	loss := 15
	for _, x := range []struct{ upTo, loss int }{{14, 0}, {30, 3}, {60, 7}, {90, 10}, {180, 13}} {
		if days <= x.upTo {
			loss = x.loss
			break
		}
	}
	if s, err := time.Parse(time.DateOnly, p.SeenOn); err == nil && now.Sub(s).Hours()/24 <= 10 {
		loss = min(loss, 5)
	}
	return loss
}

// Proof is something the user did, with the skills this job asks for that it shows.
type Proof struct {
	career.Entry
	Skills []string
}

// Proofs puts what shows most of what the job needs first, then jobs, then the newest.
func (s Score) Proofs(entries []career.Entry) []Proof {
	out := make([]Proof, len(entries))
	worth := make(map[string]int, len(s.Met))
	for i, e := range entries {
		out[i].Entry = e
		for _, m := range s.Met {
			if slices.Contains(m.In, e.Name()) && !slices.Contains(out[i].Skills, m.Skill) {
				out[i].Skills = append(out[i].Skills, m.Skill)
				worth[m.Skill] = 2
				if m.Plus || m.Work {
					worth[m.Skill] = 1
				}
			}
		}
	}
	sum := func(p Proof) (n int) {
		for _, skill := range p.Skills {
			n += worth[skill]
		}
		return n
	}
	isJob := func(p Proof) int {
		if p.Kind == career.Job {
			return 1
		}
		return 0
	}
	slices.SortStableFunc(out, func(a, b Proof) int {
		return cmp.Or(sum(b)-sum(a), isJob(b)-isJob(a), strings.Compare(string(b.Last()), string(a.Last())))
	})
	return out
}
