package resume

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/DalyChouikh/jobproof/internal/career"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/quote"
	"github.com/DalyChouikh/jobproof/internal/score"
	"github.com/DalyChouikh/jobproof/internal/terms"
)

const (
	fewestProjects = 3
	mostProjects   = 4
	mostUngrouped  = 24 // skills in one line, when no resume shows how to group them
	MostPages      = 2
)

// Plan is what a new resume starts from: the user's closest one, and the job.
type Plan struct {
	Profile *profile.Profile
	File    string       // the closest one, or nothing
	Sheet   career.Sheet // how it is built
	Others  []career.Sheet
	Score   score.Score
	Title   string // of the job
	Ad      string
	Now     time.Time
}

// Choice is what the user wants in it. An empty headline or summary stays out.
type Choice struct {
	Entries   []string `json:"entries"`
	Skills    []string `json:"skills"`
	Headline  string   `json:"headline,omitempty"`
	Summary   string   `json:"summary,omitempty"`
	TopBy     string   `json:"headline_and_summary_by,omitempty"` // the AI that wrote them
	Confirmed []string `json:"confirmed,omitempty"`               // words in them that the user says are true
	Pages     int      `json:"pages,omitempty"`
}

type wants map[string]int

const (
	must = 3
	work = 2
	plus = 1
)

// wants weighs the skills that the ad names and the user has.
func (p *Plan) wants() wants {
	out := wants{}
	for _, skill := range terms.FindSkills(p.Ad) {
		out[skill] = work
	}
	for _, skill := range terms.FindSkills(p.Title) {
		out[skill] = must
	}
	for _, m := range p.Score.Met {
		switch {
		case !m.Plus && !m.Work:
			out[m.Skill] = must
		case m.Plus && out[m.Skill] < must:
			out[m.Skill] = plus
		}
	}
	for skill := range out {
		if !p.knows(skill) {
			delete(out, skill)
		}
	}
	return out
}

func (w wants) in(text string) int {
	n, found := 0, terms.FindSkills(text)
	for skill, worth := range w {
		if slices.Contains(found, skill) || quote.Names(text, skill) {
			n += worth
		}
	}
	return n
}

func (w wants) sorted() []string {
	out := make([]string, 0, len(w))
	for skill := range w {
		out = append(out, skill)
	}
	slices.SortFunc(out, func(a, b string) int { return cmp.Or(w[b]-w[a], strings.Compare(a, b)) })
	return out
}

func words(e career.Entry) string { return e.Title + "\n" + strings.Join(e.Lines, "\n") }

func (p *Plan) knows(skill string) bool {
	return slices.ContainsFunc(p.Profile.Skills, func(s string) bool { return strings.EqualFold(s, skill) }) ||
		slices.ContainsFunc(p.Profile.Career, func(e career.Entry) bool { return e.Names(skill) || slices.Contains(e.Skills(), skill) })
}

func (p *Plan) sections(k career.Kind) []career.Section {
	var out []career.Section
	for _, s := range p.Sheet.Sections {
		if s.Kind == k {
			out = append(out, s)
		}
	}
	return out
}

// inFile returns an entry the way the closest resume has it, and where it stands there.
func (p *Plan) inFile(e career.Entry) (own career.Entry, at int) {
	n := 0
	for _, s := range p.sections(e.Kind) {
		for _, x := range s.Entries {
			if x.Same(e) {
				if len(x.Links) == 0 {
					x.Links = e.Links
				}
				return x, n
			}
			n++
		}
	}
	return e, -1
}

// Suggest keeps every job, study and certificate, and what else the closest resume has,
// with the projects that fit this job best.
func (p *Plan) Suggest() Choice {
	c := Choice{Headline: p.Sheet.Headline, Summary: p.Sheet.Summary, Skills: p.suggestSkills(), Pages: MostPages}
	var projects []career.Entry
	have := 0
	add := func(e career.Entry) {
		if !slices.Contains(c.Entries, e.Name()) {
			c.Entries = append(c.Entries, e.Name())
		}
	}
	for _, e := range p.Profile.Career {
		_, at := p.inFile(e)
		switch {
		case e.Kind == career.Project:
			projects = append(projects, e)
			if at >= 0 {
				have++
			}
		case e.Kind != career.Other || at >= 0:
			add(e)
		}
	}
	w := p.wants()
	own := func(e career.Entry) int {
		if _, at := p.inFile(e); at >= 0 {
			return 1
		}
		return 0
	}
	slices.SortStableFunc(projects, func(a, b career.Entry) int {
		return cmp.Or(w.in(words(b))-w.in(words(a)), own(b)-own(a), cmp.Compare(b.Last(), a.Last()))
	})
	for _, e := range projects[:min(len(projects), max(fewestProjects, min(have, mostProjects)))] {
		add(e)
	}
	return c
}

func (p *Plan) suggestSkills() []string {
	var out []string
	grouped := p.sections(career.SkillList)
	for _, s := range grouped {
		for _, g := range s.Groups {
			out = append(out, g.Skills...)
		}
	}
	for _, skill := range p.wants().sorted() {
		if !says(out, skill) {
			out = append(out, skill)
		}
	}
	if len(grouped) == 0 {
		for _, skill := range p.Profile.Skills {
			if len(out) < mostUngrouped && !lists(out, skill) {
				out = append(out, skill)
			}
		}
	}
	return out
}

// Skills are all that can go in: those of the closest resume, then what the ad names, then
// the rest.
func (p *Plan) Skills() []string {
	out := p.suggestSkills()
	for _, skill := range p.Profile.Skills {
		if !lists(out, skill) {
			out = append(out, skill)
		}
	}
	return out
}

// lists finds a skill also in "Python (3 years)" and "Google Cloud (GCP)".
func lists(items []string, skill string) bool {
	return slices.ContainsFunc(items, func(item string) bool { return sameSkill(item, skill) })
}

func sameSkill(item, skill string) bool {
	if strings.EqualFold(item, skill) {
		return true
	}
	bare := func(s string) string {
		s, _, _ = strings.Cut(s, "(")
		return strings.TrimSpace(s)
	}
	a, b := bare(item), bare(skill)
	return a != "" && strings.EqualFold(terms.Skill(a), terms.Skill(b))
}

// says also finds a skill inside the brackets of another: "TypeScript (Node.js, Deno)".
func says(items []string, skill string) bool {
	return lists(items, skill) || slices.ContainsFunc(items, func(item string) bool {
		return quote.Names(item, skill) || slices.Contains(terms.FindSkills(item), skill)
	})
}

// Make builds the resume. Every entry and every skill has to be the user's own.
func (p *Plan) Make(c Choice) (*Draft, error) {
	contact := p.Profile.Contact
	if contact.Name == "" || contact.Reach == "" {
		return nil, errors.New("a resume needs your name and how to reach you")
	}
	entries, err := p.chosen(c.Entries)
	if err != nil {
		return nil, err
	}
	if c.Pages < 0 || c.Pages > MostPages {
		return nil, fmt.Errorf("a resume has one page or two, not %d", c.Pages)
	}
	d := &Draft{plan: p, choice: c, wants: p.wants(), Language: languageOf(entries)}
	d.w = wordingOf(d.Language)
	groups, err := p.groups(c.Skills, d.wants, d.w)
	if err != nil {
		return nil, err
	}
	for _, s := range p.outline(entries) {
		if s.Heading == "" {
			s.Heading = d.w.heading(s.Kind)
		}
		switch s.Kind {
		case career.SkillList:
			s.Groups, groups = groups, nil
		case career.LanguageList:
			s.Lines = p.spoken(s.Lines, d.w)
		default:
			s.Entries, entries = p.fill(s, entries, d.wants)
		}
		if len(s.Entries)+len(s.Groups)+len(s.Lines) > 0 {
			d.sections = append(d.sections, s)
		}
	}
	return d, nil
}

// Language is the one that these entries are written in.
func (p *Plan) Language(c Choice) string {
	entries, _ := p.chosen(c.Entries)
	return languageOf(entries)
}

// Still takes out what isn't in the profile any more.
func (p *Plan) Still(c Choice) Choice {
	c.Entries = slices.DeleteFunc(slices.Clone(c.Entries), func(name string) bool {
		_, err := p.chosen([]string{name})
		return err != nil
	})
	all := p.Skills()
	c.Skills = slices.DeleteFunc(slices.Clone(c.Skills), func(s string) bool { return !lists(all, s) && !p.knows(s) })
	return c
}

func (p *Plan) chosen(names []string) ([]career.Entry, error) {
	var out []career.Entry
	for _, name := range names {
		found := false
		for _, e := range p.Profile.Career {
			if strings.EqualFold(e.Name(), strings.TrimSpace(name)) {
				found = true
				if own, _ := p.inFile(e); !slices.ContainsFunc(out, own.Same) {
					out = append(out, own)
				}
			}
		}
		if !found {
			return nil, fmt.Errorf("there is no %q in your profile", name)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("choose at least one job, project or study")
	}
	return out, nil
}

// outline has the sections and headings of the closest resume, and puts the kinds that it
// doesn't have in front of the languages.
func (p *Plan) outline(entries []career.Entry) []career.Section {
	usual := []career.Kind{career.Job, career.Project, career.Education, career.SkillList, career.Certificate, career.Other, career.LanguageList}
	if p.Profile.Study != nil {
		usual = []career.Kind{career.Education, career.Job, career.Project, career.SkillList, career.Certificate, career.Other, career.LanguageList}
	}
	out := slices.Clone(p.Sheet.Sections)
	for _, k := range usual {
		if slices.ContainsFunc(out, func(s career.Section) bool { return s.Kind == k }) {
			continue
		}
		at := slices.IndexFunc(out, func(s career.Section) bool { return s.Kind == career.LanguageList })
		if at < 0 {
			at = len(out)
		}
		out = slices.Insert(out, at, career.Section{Kind: k})
	}
	for i := range out {
		if len(out[i].Entries) == 0 && slices.ContainsFunc(entries, func(e career.Entry) bool { return e.Kind == out[i].Kind }) {
			out[i].Lines = nil // the profile has them as entries, for example since an AI read the file
		}
	}
	return out
}

// fill takes the entries of one section, and returns those that are left. New ones go to
// the first section of their kind: projects by how well they fit, the others by date.
func (p *Plan) fill(s career.Section, entries []career.Entry, w wants) (in, left []career.Entry) {
	var added []career.Entry
	for _, own := range s.Entries {
		if i := slices.IndexFunc(entries, own.Same); i >= 0 {
			in = append(in, entries[i])
		}
	}
	for _, e := range entries {
		_, at := p.inFile(e)
		switch {
		case slices.ContainsFunc(in, e.Same):
		case e.Kind == s.Kind && at < 0:
			added = append(added, e)
		default:
			left = append(left, e)
		}
	}
	slices.SortStableFunc(added, func(a, b career.Entry) int { return cmp.Compare(b.Last(), a.Last()) })
	for _, e := range added {
		at := slices.IndexFunc(in, func(x career.Entry) bool { return x.Last() < e.Last() })
		if at < 0 {
			at = len(in)
		}
		in = slices.Insert(in, at, e)
	}
	if s.Kind == career.Project {
		slices.SortStableFunc(in, func(a, b career.Entry) int { return w.in(words(b)) - w.in(words(a)) })
	}
	return in, left
}

// groups are those of the closest resume. A skill that isn't in it goes to the group that
// another resume of the user has it in.
func (p *Plan) groups(chosen []string, w wants, in wording) ([]career.Group, error) {
	var out []career.Group
	left := slices.Clone(chosen)
	for _, s := range p.sections(career.SkillList) {
		for _, g := range s.Groups {
			var kept []string
			for _, item := range g.Skills {
				if i := slices.IndexFunc(left, func(c string) bool { return sameSkill(item, c) }); i >= 0 {
					kept, left = append(kept, item), slices.Delete(left, i, i+1)
				}
			}
			out = append(out, career.Group{Name: g.Name, Skills: kept})
		}
	}
	for _, skill := range left {
		if !p.knows(skill) {
			return nil, fmt.Errorf("%q isn't in your profile, so it can't go in your resume", skill)
		}
		name := p.groupElsewhere(skill)
		if name == "" && len(out) > 0 && !slices.ContainsFunc(out, func(g career.Group) bool { return g.Name == "" }) {
			name = in.more
		}
		at := slices.IndexFunc(out, func(g career.Group) bool { return strings.EqualFold(g.Name, name) })
		if at < 0 {
			at = len(out)
			out = append(out, career.Group{Name: name})
		}
		out[at].Skills = append(out[at].Skills, skill)
	}
	out = slices.DeleteFunc(out, func(g career.Group) bool { return len(g.Skills) == 0 })
	for _, g := range out {
		slices.SortStableFunc(g.Skills, func(a, b string) int { return min(w.in(b), 1) - min(w.in(a), 1) })
	}
	return out, nil
}

func (p *Plan) groupElsewhere(skill string) string {
	for _, sheet := range p.Others {
		for _, s := range sheet.Sections {
			for _, g := range s.Groups {
				if says(g.Skills, skill) {
					return g.Name
				}
			}
		}
	}
	return ""
}

// spoken keeps the user's own line while it says the same as their profile.
func (p *Plan) spoken(own []string, w wording) []string {
	if len(p.Profile.Languages) == 0 {
		return nil
	}
	text := strings.Join(own, "\n")
	read := career.Languages(text)
	same := len(read) == len(p.Profile.Languages)
	for _, l := range p.Profile.Languages {
		same = same && slices.ContainsFunc(read, func(r career.Language) bool { return r.Name == l.Name && r.Level == l.Level })
	}
	if same {
		return own
	}
	var out []string
	for _, l := range p.Profile.Languages {
		level := l.Level
		if level == "native" {
			level = w.native
		}
		out = append(out, fmt.Sprintf("%s (%s)", languageName(l.Name, w.code), level))
	}
	return []string{strings.Join(out, ", ")}
}
