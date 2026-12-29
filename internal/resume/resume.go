// Package resume decides whether a job needs a resume of its own, and builds it from
// the user's own lines. It picks and sorts them, and never writes one.
package resume

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"golang.org/x/text/language"
	"golang.org/x/text/language/display"

	"github.com/DalyChouikh/jobproof/internal/career"
	"github.com/DalyChouikh/jobproof/internal/facts"
	"github.com/DalyChouikh/jobproof/internal/paper"
	"github.com/DalyChouikh/jobproof/internal/place"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/quote"
	"github.com/DalyChouikh/jobproof/internal/score"
	"github.com/DalyChouikh/jobproof/internal/terms"
)

const mostProjects = 3

// Need says which resume to send for a job.
type Need struct {
	Needed bool
	Why    string
	Send   string   // the user's own file that fits best
	Absent []string // named in the ad, true, and not in that file
}

// Look compares what the user has and the ad asks for with the text of the file that
// would go out.
func Look(s score.Score, sent, text string) Need {
	n := Need{Send: sent}
	if sent == "" {
		n.Needed, n.Why = true, "You have no resume file yet."
		return n
	}
	var musts, pluses []string
	in := terms.FindSkills(text)
	for _, m := range s.Met {
		switch {
		case slices.Contains(in, m.Skill) || quote.Names(text, m.Skill) || slices.Contains(n.Absent, m.Skill):
			continue
		case m.Plus:
			pluses = append(pluses, m.Skill)
		default:
			musts = append(musts, m.Skill)
		}
		n.Absent = append(n.Absent, m.Skill)
	}
	switch {
	case len(musts) > 0:
		n.Needed = true
		n.Why = fmt.Sprintf("%s doesn't say %s. You have it and the ad names it.", sent, place.Join(musts, "or"))
	case len(pluses) > 0:
		n.Why = fmt.Sprintf("%s has everything that the ad needs from you. It only leaves out %s, which is a plus.", sent, place.Join(pluses, "and"))
	default:
		n.Why = sent + " already says everything you have that the ad names."
	}
	return n
}

// Choice is what goes in: names of entries, and skills in their order.
type Choice struct {
	Entries []string `json:"entries"`
	Skills  []string `json:"skills"`
}

// Suggest takes every job, study and certificate, the projects that fit best, and the
// skills with those that the ad asks for first.
func Suggest(p *profile.Profile, s score.Score) Choice {
	var c Choice
	projects := 0
	for _, x := range s.Proofs(p.Career) {
		if x.Kind == career.Project {
			if projects++; projects > mostProjects {
				continue
			}
		}
		if x.Kind != career.Other && !slices.Contains(c.Entries, x.Name()) {
			c.Entries = append(c.Entries, x.Name())
		}
	}
	for _, m := range s.Met {
		c.add(m.Skill)
	}
	for _, skill := range p.Skills {
		c.add(skill)
	}
	return c
}

func (c *Choice) add(skill string) {
	if !slices.ContainsFunc(c.Skills, func(s string) bool { return strings.EqualFold(s, skill) }) {
		c.Skills = append(c.Skills, skill)
	}
}

type wording struct {
	code, now, native, title                                        string
	jobs, projects, studies, certificates, other, skills, languages string
}

var wordings = map[string]wording{
	"English": {"en", "present", "native", "Resume", "Experience", "Projects", "Education", "Certificates", "Activities", "Skills", "Languages"},
	"French":  {"fr", "aujourd'hui", "langue maternelle", "CV", "Expérience", "Projets", "Formation", "Certifications", "Activités", "Compétences", "Langues"},
	"German":  {"de", "heute", "Muttersprache", "Lebenslauf", "Praktische Erfahrung", "Projekte", "Ausbildung", "Zertifikate", "Engagement", "Kenntnisse", "Sprachen"},
	"Spanish": {"es", "actualidad", "nativo", "Currículum", "Experiencia", "Proyectos", "Formación", "Certificados", "Actividades", "Conocimientos", "Idiomas"},
}

// Title names the file in the language of its lines.
func Title(language string) string { return words(language).title }

func words(language string) wording {
	if w, ok := wordings[language]; ok {
		return w
	}
	return wordings["English"]
}

// Page lays the chosen entries out, each line as the user wrote it. It returns the
// language of those lines, which the headings take.
func Page(p *profile.Profile, c Choice) (*paper.Page, string, error) {
	if p.Contact.Name == "" || p.Contact.Reach == "" {
		return nil, "", errors.New("a resume needs your name and how to reach you")
	}
	var entries []career.Entry
	for _, name := range c.Entries {
		found := false
		for _, e := range p.Career {
			if strings.EqualFold(e.Name(), strings.TrimSpace(name)) {
				entries, found = append(entries, e), true
			}
		}
		if !found {
			return nil, "", fmt.Errorf("there is no %q in your profile", name)
		}
	}
	if len(entries) == 0 {
		return nil, "", errors.New("choose at least one job, project or study")
	}
	for _, skill := range c.Skills {
		if !known(p, skill) {
			return nil, "", fmt.Errorf("%q isn't in your profile, so it can't go in your resume", skill)
		}
	}
	in := languageOf(entries)
	w := words(in)
	page := &paper.Page{Title: w.title + ", " + p.Contact.Name, Author: p.Contact.Name, Language: w.code, Dense: true}
	page.Add(paper.Name, p.Contact.Name)
	page.Add(paper.Contact, p.Reach())
	jobs, studies := func() { section(page, w.jobs, entries, career.Job, in) }, func() { section(page, w.studies, entries, career.Education, in) }
	if p.Study != nil {
		studies()
		jobs()
	} else {
		jobs()
	}
	section(page, w.projects, entries, career.Project, in)
	if p.Study == nil {
		studies()
	}
	if len(c.Skills) > 0 {
		page.Add(paper.Heading, w.skills)
		page.Add(paper.Text, strings.Join(c.Skills, ", "))
	}
	section(page, w.certificates, entries, career.Certificate, in)
	section(page, w.other, entries, career.Other, in)
	if len(p.Languages) > 0 {
		var spoken []string
		for _, l := range p.Languages {
			level := l.Level
			if level == "native" {
				level = w.native
			}
			spoken = append(spoken, fmt.Sprintf("%s (%s)", languageName(l.Name, w.code), level))
		}
		page.Add(paper.Heading, w.languages)
		page.Add(paper.Text, strings.Join(spoken, ", "))
	}
	return page, in, nil
}

func known(p *profile.Profile, skill string) bool {
	return slices.ContainsFunc(p.Skills, func(s string) bool { return strings.EqualFold(s, skill) }) ||
		slices.ContainsFunc(p.Career, func(e career.Entry) bool { return e.Names(skill) || slices.Contains(e.Skills(), skill) })
}

func section(page *paper.Page, heading string, all []career.Entry, kind career.Kind, in string) {
	var entries []career.Entry
	for _, e := range all {
		if e.Kind == kind {
			entries = append(entries, e)
		}
	}
	if len(entries) == 0 {
		return
	}
	slices.SortStableFunc(entries, func(a, b career.Entry) int { return cmp.Compare(b.Last(), a.Last()) })
	page.Add(paper.Heading, heading)
	for _, e := range entries {
		page.Lines = append(page.Lines, paper.Line{Style: paper.Entry, Text: e.Title, Right: dates(e, in)})
		for _, l := range e.Lines {
			page.Add(paper.Bullet, l)
		}
	}
}

// dates are numbers outside English, as resumes there have them: 06/2026 – 08/2026.
func dates(e career.Entry, in string) string {
	if w := words(in); w.code == "en" {
		if e.To == career.Now {
			return strings.TrimSuffix(e.Dates(), career.Now.String()) + w.now
		}
		return e.Dates()
	}
	short := func(d career.Date) string {
		if d == career.Now {
			return words(in).now
		}
		if year, month, ok := strings.Cut(string(d), "-"); ok {
			return month + "/" + year
		}
		return string(d)
	}
	from, to := short(e.From), short(e.To)
	switch {
	case from == "":
		return to
	case to == "" || to == from:
		return from
	}
	return from + " – " + to
}

func languageOf(entries []career.Entry) string {
	var b strings.Builder
	for _, e := range entries {
		b.WriteString(e.Title + ".\n" + strings.Join(e.Lines, ".\n") + ".\n")
	}
	return facts.LanguageOf(b.String())
}

var languageTags = sync.OnceValue(func() map[string]language.Tag {
	out := map[string]language.Tag{}
	names := display.English.Languages()
	for a := 'a'; a <= 'z'; a++ {
		for b := 'a'; b <= 'z'; b++ {
			if tag, err := language.Parse(string([]rune{a, b})); err == nil {
				out[names.Name(tag)] = tag
			}
		}
	}
	return out
})

func languageName(name, code string) string {
	tag, ok := languageTags()[name]
	if !ok || code == "en" {
		return name
	}
	if shown := display.Languages(language.MustParse(code)).Name(tag); shown != "" {
		return shown
	}
	return name
}
