package setup

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/DalyChouikh/jobproof/internal/ask"
	"github.com/DalyChouikh/jobproof/internal/career"
	"github.com/DalyChouikh/jobproof/internal/document"
	"github.com/DalyChouikh/jobproof/internal/place"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/terms"
	"github.com/DalyChouikh/jobproof/internal/when"
)

const (
	pastYearsOffered = 15
	noDate           = "unknown"
)

var kindLabels = map[career.Kind]struct{ one, many string }{
	career.Job:         {"Job or internship", "Jobs"},
	career.Project:     {"Project", "Projects"},
	career.Education:   {"Studies", "Studies"},
	career.Certificate: {"Certificate", "Certificates"},
	career.Other:       {"Something else, such as volunteering or an award", "Other"},
}

// history is the answer to the "career" question.
type history struct {
	Entries []career.Entry `json:"entries"`
	resumes []profile.Resume
}

func (a *history) read(text string, _ time.Time) error {
	if noResume.MatchString(text) {
		return nil
	}
	for _, line := range regexp.MustCompile(`\s*[;\n]\s*`).Split(strings.TrimSpace(text), -1) {
		if line != "" {
			a.Entries = append(a.Entries, career.FromLine(line))
		}
	}
	if len(a.Entries) == 0 {
		return errors.New("name one, for example: Backend intern at Northwind Labs, June to August 2026. Or say none")
	}
	return nil
}

func (a *history) check() error {
	texts := map[string]string{}
	for i, e := range a.Entries {
		if e.Kind == "" {
			e.Kind = career.Job
		}
		e.Title = strings.TrimSpace(e.Title)
		switch {
		case kindLabels[e.Kind].one == "":
			return fmt.Errorf("%q isn't a kind I know; use job, project, education, certificate or other", e.Kind)
		case e.Title == "":
			return errors.New("an entry has no title")
		case !e.From.Valid() || !e.To.Valid():
			return fmt.Errorf("the dates of %q must look like 2026-06, 2026 or now", e.Title)
		case !career.InOrder(e.From, e.To):
			return fmt.Errorf("%q ends before it starts", e.Title)
		}
		if err := a.prove(e, texts); err != nil {
			return err
		}
		a.Entries[i] = e
	}
	return nil
}

// prove refuses an entry whose words aren't in the resume that it names.
func (a *history) prove(e career.Entry, texts map[string]string) error {
	i := slices.IndexFunc(a.resumes, func(r profile.Resume) bool { return r.Name == e.File && r.Path != "" })
	if i < 0 {
		return nil
	}
	if _, read := texts[e.File]; !read {
		d, err := document.Read(a.resumes[i].Path)
		if err != nil {
			return nil // the file is gone, and the entry was in it once
		}
		texts[e.File] = d.Text
	}
	if !career.Proven(texts[e.File], e.Title) {
		return fmt.Errorf("%q isn't in %s; copy it exactly, with \" · \" between words from different lines, or leave out \"file\" when the user told you", e.Title, e.File)
	}
	for _, l := range e.Lines {
		if !career.Proven(texts[e.File], l) {
			return fmt.Errorf("%q isn't in %s; copy it exactly, or leave out \"file\" when the user told you", l, e.File)
		}
	}
	return nil
}

func label(e career.Entry) string {
	if d := e.Dates(); d != "" {
		return e.Title + " (" + d + ")"
	}
	return e.Title
}

func (a *history) sentence() string {
	if len(a.Entries) == 0 {
		return "No job, project or studies to show."
	}
	var parts []string
	for _, k := range career.Kinds {
		var of []string
		for _, e := range a.Entries {
			if e.Kind == k {
				of = append(of, label(e))
			}
		}
		if len(of) > 0 {
			parts = append(parts, fmt.Sprintf("%s: %s.", kindLabels[k].many, strings.Join(of, "; ")))
		}
	}
	return strings.Join(parts, "\n")
}

func (a *history) save(p *profile.Profile) { p.Career = a.Entries }

func historyPlan(p *profile.Profile, now time.Time) plan {
	const perEntry = 4 // kind, from, to, skills
	key := func(e career.Entry) string { return string(e.Kind) + ": " + label(e) }
	byKey := map[string]career.Entry{}
	var options []ask.Option
	var picked []string
	for _, k := range career.Kinds {
		for _, e := range p.Career {
			if e.Kind == k {
				byKey[key(e)] = e
				options = append(options, ask.Option{Value: key(e), Label: key(e)})
				picked = append(picked, key(e))
			}
		}
	}
	added := func(got [][]string) []string {
		return slices.DeleteFunc(slices.Clone(got[0]), func(v string) bool { _, ok := byKey[v]; return ok })
	}
	var kinds []ask.Option
	for _, k := range career.Kinds {
		kinds = append(kinds, ask.Option{Value: string(k), Label: kindLabels[k].one})
	}
	past := func(first ask.Option) []ask.Option {
		out := []ask.Option{first}
		for i := range pastYearsOffered * monthsPerYear {
			index := when.Of(now.Year(), int(now.Month())).Index() - i
			m := when.Of(index/monthsPerYear, index%monthsPerYear+1)
			out = append(out, ask.Option{Value: string(m), Label: m.String()})
		}
		return out
	}
	return plan{
		field: func(got [][]string) *ask.Field {
			if len(got) == 0 {
				return &ask.Field{
					Ask: "Which jobs, projects and studies can you show?", Hint: "Unpick what is wrong. To add one, type its title, such as: Backend intern, Northwind Labs. I ask the rest next.",
					Options: options, Many: true, Add: true, Optional: true, Picked: picked,
				}
			}
			titles, at := added(got), len(got)-1
			if at >= perEntry*len(titles) {
				return nil
			}
			title := titles[at/perEntry]
			switch at % perEntry {
			case 0:
				return &ask.Field{Ask: "What is “" + title + "”?", Options: kinds}
			case 1:
				return &ask.Field{Ask: "When did “" + title + "” start?", Options: past(ask.Option{Value: noDate, Label: "I'd rather leave it out"})}
			case 2:
				if got[len(got)-1][0] == noDate {
					return &ask.Field{Ask: "And when did it end?", Options: past(ask.Option{Value: noDate, Label: "I'd rather leave it out"})}
				}
				return &ask.Field{Ask: "And when did it end?", Options: slices.DeleteFunc(past(ask.Option{Value: string(career.Now), Label: "It's still going on"}), func(o ask.Option) bool { return o.Value < got[len(got)-1][0] })}
			}
			return &ask.Field{Ask: "Which skills did you use for “" + title + "”?", Hint: "They are the proof when a job asks for them.", Options: named(terms.Skills()), Many: true, Add: true, Optional: true, Alias: terms.Skill}
		},
		answer: func(got [][]string) answer {
			a := &history{resumes: p.Resumes}
			for _, v := range got[0] {
				if e, ok := byKey[v]; ok {
					a.Entries = append(a.Entries, e)
				}
			}
			date := func(v string) career.Date {
				if v == noDate {
					return ""
				}
				return career.Date(v)
			}
			for i, title := range added(got) {
				x := got[1+i*perEntry:]
				e := career.Entry{Kind: career.Kind(x[0][0]), Title: title, From: date(x[1][0]), To: date(x[2][0])}
				if len(x[3]) > 0 {
					e.Lines = []string{strings.Join(x[3], ", ")}
				}
				a.Entries = append(a.Entries, e)
			}
			return a
		},
	}
}

type links struct {
	Links []string `json:"links"`
}

func (a *links) read(text string, _ time.Time) error {
	if noResume.MatchString(text) {
		return nil
	}
	a.Links = strings.Fields(strings.NewReplacer(",", " ", ";", " ").Replace(text))
	return nil
}

func (a *links) check() error {
	var out []string
	for _, l := range a.Links {
		l = strings.TrimSpace(l)
		if l == "" {
			continue
		}
		if !strings.Contains(l, "://") {
			l = "https://" + l
		}
		u, err := url.Parse(l)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || !strings.Contains(strings.Trim(u.Host, "."), ".") {
			return fmt.Errorf("%q isn't a link", l)
		}
		if !slices.Contains(out, l) {
			out = append(out, l)
		}
	}
	a.Links = out
	return nil
}

func (a *links) sentence() string {
	if len(a.Links) == 0 {
		return "No links to show."
	}
	return "You show " + place.Join(a.Links, "and") + "."
}

func (a *links) save(p *profile.Profile) { p.Links = a.Links }

func linksPlan(p *profile.Profile) plan {
	return plan{
		field: only(&ask.Field{
			Ask: "Which links do you show employers?", Hint: "Such as your GitHub or your portfolio. Type one to add it, or pick nothing.",
			Options: named(p.Links), Many: true, Add: true, Optional: true, Picked: p.Links,
		}),
		answer: func(got [][]string) answer { return &links{slices.Clone(got[0])} },
	}
}
