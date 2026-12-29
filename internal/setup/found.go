package setup

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/career"
	"github.com/DalyChouikh/jobproof/internal/document"
	"github.com/DalyChouikh/jobproof/internal/link"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/terms"
)

// Waiting is something that jobproof understood or found, and that the user hasn't
// confirmed yet. Missing says what is left to ask before it can be saved.
type Waiting struct {
	ID       string `json:"id"`
	Sentence string `json:"understood,omitempty"`
	Missing  string `json:"missing,omitempty"`
}

func (s *Session) Waiting() []Waiting {
	var out []Waiting
	for _, q := range Questions() {
		a, ok := s.waitingAnswer(q)
		if !ok {
			continue
		}
		w := Waiting{ID: q.ID}
		if err := a.check(); err != nil {
			w.Missing = err.Error()
		} else {
			w.Sentence = a.sentence()
		}
		out = append(out, w)
	}
	return out
}

func (s *Session) waitingAnswer(q *Question) (answer, bool) {
	i := slices.IndexFunc(s.state.Pending, func(w pending) bool { return w.ID == q.ID })
	if i < 0 {
		return nil, false
	}
	a := q.start(s.p)
	return a, decode(s.state.Pending[i].Values, a) == nil
}

// ConfirmAll saves everything that waits and has nothing missing.
func (s *Session) ConfirmAll() error {
	for _, w := range s.Waiting() {
		if w.Missing != "" {
			continue
		}
		if _, err := s.Confirm(w.ID); err != nil {
			return err
		}
	}
	return nil
}

// draft is the profile as it would be if the user confirmed everything.
func (s *Session) draft() *profile.Profile {
	p := *s.p
	for _, q := range Questions() {
		if a, ok := s.waitingAnswer(q); ok {
			a.save(&p)
		}
	}
	return &p
}

// suggest puts what the resumes say in line for a yes, next to what is already
// saved. It never replaces something the user has said.
func (s *Session) suggest(found []resumeFile) error {
	if len(found) == 0 {
		return nil
	}
	p := s.p
	want := map[string]answer{}
	known, shown := slices.Clone(p.Skills), slices.Clone(p.Links)
	spoken := slices.Clone(p.Languages)
	var entries []career.Entry
	var read, pages []string
	degree := ""
	var school career.Study
	var countries []string
	for _, f := range found {
		read = append(read, f.File)
		known = union(known, f.Skills, f.Mentioned)
		pages = append(pages, f.Found.Links...)
		entries = career.Merge(entries, f.Entries)
		spoken = addLanguages(spoken, f.Languages)
		if terms.DegreeRank(f.Degree) > terms.DegreeRank(degree) {
			degree = f.Degree
		}
		if school.School == "" {
			school = f.Study
		}
		countries = union(countries, f.Countries)
	}
	shown = union(shown, pages)
	mine := slices.DeleteFunc(slices.Clone(p.Career), func(e career.Entry) bool { return slices.Contains(read, e.File) })
	entries = career.Merge(mine, entries)
	known = slices.DeleteFunc(known, func(s string) bool { return strings.Count(s, "(") != strings.Count(s, ")") })
	shown = slices.DeleteFunc(shown, func(url string) bool { return !slices.Contains(pages, url) && ofAnEntry(entries, url) })
	if !slices.Equal(known, p.Skills) {
		want["skills"] = &skills{known}
	}
	if !slices.Equal(shown, p.Links) {
		want["links"] = &links{shown}
	}
	if len(spoken) > len(p.Languages) {
		want["languages"] = &tongues{spoken}
	}
	if len(entries) > 0 && !reflect.DeepEqual(entries, p.Career) {
		want["career"] = &history{Entries: entries}
	}
	if p.Degree == "" && degree != "" {
		want["degree"] = &choice{Choice: degree}
	}
	if p.Study == nil && school.School != "" {
		want["study"] = &study{School: school.School, Country: school.Country, Until: school.Until}
	}
	if p.Country == "" && len(countries) == 1 {
		want["home"] = &home{Country: countries[0]}
	}
	if len(p.Resumes) > 1 && !s.done("resumes") {
		want["resumes"] = &resumes{Resumes: p.Resumes}
	}
	for _, q := range Questions() {
		if a := want[q.ID]; a != nil {
			if err := s.wait(q.ID, a); err != nil {
				return err
			}
		}
	}
	return nil
}

// ofAnEntry finds the link of a project or a certificate, which doesn't belong next to
// the user's name.
func ofAnEntry(entries []career.Entry, url string) bool {
	return slices.ContainsFunc(entries, func(e career.Entry) bool {
		return slices.ContainsFunc(e.Links, func(l link.Link) bool { return strings.TrimSuffix(l.URL, "/") == url })
	})
}

func union(lists ...[]string) []string {
	var out []string
	for _, x := range slices.Concat(lists...) {
		if !slices.ContainsFunc(out, func(y string) bool { return strings.EqualFold(x, y) }) {
			out = append(out, x)
		}
	}
	return out
}

// addLanguages adds the new ones, and the levels that another resume leaves out.
func addLanguages(have []profile.Language, more []career.Language) []profile.Language {
	for _, l := range more {
		i := slices.IndexFunc(have, func(h profile.Language) bool { return h.Name == l.Name })
		switch {
		case i < 0:
			have = append(have, profile.Language{Name: l.Name, Level: l.Level})
		case have[i].Level == "":
			have[i].Level = l.Level
		}
	}
	return have
}

type AI interface {
	Name() string
	Ask(ctx context.Context, prompt, schema string) ([]byte, error)
}

// Second is what an AI found in the user's resumes. It changes nothing until Take.
type Second struct {
	found   []resumeFile
	Dropped []string // claims whose words aren't in the resume
}

// ReadWith has the user's AI read the same files. Their text goes to that AI, so
// the user has to agree first.
func (s *Session) ReadWith(ctx context.Context, ai AI) (*Second, error) {
	a := files{}
	for _, r := range s.p.Resumes {
		if r.Path != "" {
			a.Paths = append(a.Paths, r.Path)
		}
	}
	if len(a.Paths) == 0 {
		return nil, errors.New("there is no resume file to read yet")
	}
	if err := a.check(); err != nil {
		return nil, err
	}
	a.interpret(s.now)
	second := &Second{found: a.found}
	for i := range second.found {
		f := &second.found[i]
		answer, err := ai.Ask(ctx, career.Prompt(f.Text), career.Schema)
		if err != nil {
			return nil, err
		}
		dropped, err := f.Improve(answer, f.Text, s.now)
		if err != nil {
			return nil, fmt.Errorf("%s didn't fill the form, so I kept what I found myself: %w", ai.Name(), err)
		}
		second.Dropped = append(second.Dropped, dropped...)
	}
	return second, nil
}

func (s *Session) Take(second *Second) error {
	(&files{found: second.found}).save(s.p)
	if err := s.p.Save(s.dir); err != nil {
		return err
	}
	if err := s.suggest(second.found); err != nil {
		return err
	}
	return s.write()
}

// Unread names the parts of the resumes that are there, but that the fixed rules
// can't split.
func (s *Session) Unread() []string {
	var out []string
	a := files{}
	for _, r := range s.p.Resumes {
		if d, err := document.Read(r.Path); err == nil && r.Path != "" {
			a.found = append(a.found, resumeFile{Document: d})
		}
	}
	a.interpret(s.now)
	for _, f := range a.found {
		for _, k := range f.Unsplit {
			out = append(out, fmt.Sprintf("%s has a part about %s that I can't split into entries.", f.Name(), strings.ToLower(kindLabels[k].many)))
		}
	}
	return out
}
