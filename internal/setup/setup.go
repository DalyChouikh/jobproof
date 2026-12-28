// Package setup asks the user about themselves, one question at a time, like a
// chat. Questions with ready-made answers are picked. Everything else is typed
// freely; jobproof then says what it understood, and saves only after a yes.
//
// The terminal and the agents use the same questions, the same checks and the
// same sentences, so what the user confirms is exactly what gets saved.
package setup

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/terms"
)

// Kind says how a question is answered.
type Kind string

const (
	Choice Kind = "choice" // pick one
	Multi  Kind = "multi"  // pick several
	Text   Kind = "text"   // type freely, then confirm
)

// Option is one ready-made answer.
type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// Question is one step of the setup.
type Question struct {
	ID      string            `json:"id"`
	Ask     string            `json:"ask"`
	Kind    Kind              `json:"kind"`
	Options []Option          `json:"options,omitempty"`
	Example string            `json:"example,omitempty"`
	Fields  map[string]string `json:"fields,omitempty"` // what an agent fills in from the user's words

	applies    func(p *profile.Profile) bool
	newAnswer  func(q *Question, p *profile.Profile) answer
	saveChoice func(p *profile.Profile, a *choice)
	fromWords  func(string) []string
}

func (q *Question) label(v string) string {
	for _, o := range q.Options {
		if o.Value == v {
			return o.Label
		}
	}
	return ""
}

func (q *Question) start(p *profile.Profile) answer {
	if q.newAnswer != nil {
		return q.newAnswer(q, p)
	}
	return &choice{q: q}
}

func internship(p *profile.Profile) bool { return p.Looking == profile.Internship }

// Questions in the order they are asked.
func Questions() []*Question {
	var areas []Option
	for _, a := range terms.Areas {
		areas = append(areas, Option{a.ID, a.Label})
	}
	return []*Question{
		{
			ID: "looking", Ask: "What are you looking for?", Kind: Choice,
			Options: []Option{{profile.Internship, "An internship"}, {profile.FirstJob, "A first job"}, {profile.Job, "A job, with experience"}, {profile.Freelance, "Freelance work"}},
			fromWords: func(s string) []string {
				for _, w := range []struct{ re, v string }{{`intern|stage|praktik|pfe`, profile.Internship}, {`freelanc|contract`, profile.Freelance}, {`first|junior|graduate`, profile.FirstJob}, {`job|work`, profile.Job}} {
					if regexp.MustCompile(`(?i)` + w.re).MatchString(s) {
						return []string{w.v}
					}
				}
				return nil
			},
			saveChoice: func(p *profile.Profile, a *choice) { p.Looking = a.Choice },
		},
		{
			ID: "home", Ask: "Where do you live, and in which countries can you already work without a permit?", Kind: Text,
			Example:   "I live in Tunisia and can work only there",
			Fields:    map[string]string{"country": "country where the user lives", "work_in": "list of countries where they can work without a permit; use \"EU\" for EU citizens"},
			newAnswer: func(*Question, *profile.Profile) answer { return &home{} },
		},
		{
			ID: "study", Ask: "Where do you study, and in which year do you finish?", Kind: Text,
			Example: "ISSAT Sousse in Tunisia, until 2027", applies: internship,
			Fields:    map[string]string{"school": "name of the school", "country": "country of the school", "until": "year of graduation"},
			newAnswer: func(_ *Question, p *profile.Profile) answer { return &study{home: p.Country} },
		},
		{
			ID: "mandatory", Ask: "Does your degree require this internship?", Kind: Choice, applies: internship,
			Options:    []Option{{"yes", "Yes, it's mandatory"}, {"no", "No, it's my choice"}, {"unsure", "I'm not sure"}},
			saveChoice: func(p *profile.Profile, a *choice) { p.Mandatory = a.Choice },
		},
		{
			ID: "timing", Ask: "When can you start, and how long can it last?", Kind: Text,
			Example:   "February to April 2027, for 4 to 6 months",
			Fields:    map[string]string{"from": "first possible start month, YYYY-MM", "to": "last possible start month, YYYY-MM", "min_months": "shortest length in months, internships only", "max_months": "longest length in months, internships only"},
			newAnswer: func(_ *Question, p *profile.Profile) answer { return &timing{needLength: internship(p)} },
		},
		{
			ID: "languages", Ask: "Which languages do you speak, and how well?", Kind: Text,
			Example:   "English B2, French B1, Arabic native",
			Fields:    map[string]string{"languages": "list of {name, level}; level is A1, A2, B1, B2, C1, C2 or native"},
			newAnswer: func(*Question, *profile.Profile) answer { return &tongues{} },
		},
		{
			ID: "areas", Ask: "Which kinds of work do you want? You can pick several.", Kind: Multi, Options: areas,
			fromWords:  terms.FindAreas,
			saveChoice: func(p *profile.Profile, a *choice) { p.Areas = a.Choices },
		},
		{
			ID: "places", Ask: "Where do you want to work?", Kind: Text,
			Example:   "Germany, the rest of the EU, or remote",
			Fields:    map[string]string{"places": "list of countries; use \"EU\" for the whole EU, \"remote\" for remote work and \"anywhere\" for any country"},
			newAnswer: func(*Question, *profile.Profile) answer { return &places{} },
		},
		{
			ID: "skills", Ask: "Which skills could you talk about in an interview?", Kind: Text,
			Example:   "Go, TypeScript, React, PostgreSQL, Docker",
			Fields:    map[string]string{"skills": "list of skills; when the user gives a resume, list only skills that are in it"},
			newAnswer: func(*Question, *profile.Profile) answer { return &skills{} },
		},
		{
			ID: "resumes", Ask: "Do you have different resumes for different kinds of work? List them, or say just one.", Kind: Text,
			Example:   "Master, AI, Backend, Full-stack, Cloud",
			Fields:    map[string]string{"resumes": "list of {name, area}; area is one of " + areaIDs() + "; one of them must be general"},
			newAnswer: func(*Question, *profile.Profile) answer { return &resumes{} },
		},
		{
			ID: "never", Ask: "Is there anything you never want? For example unpaid jobs, or a company.", Kind: Text,
			Example:   "unpaid jobs, or: nothing",
			Fields:    map[string]string{"unpaid": "true when unpaid jobs are unwanted", "words": "list of companies or words to warn about"},
			newAnswer: func(*Question, *profile.Profile) answer { return &never{} },
		},
	}
}

func areaIDs() string {
	var l []string
	for _, a := range terms.Areas {
		l = append(l, a.ID)
	}
	return strings.Join(l, ", ")
}

// state is setup.json: which answers are confirmed, and which wait for a yes.
// Several can wait, because people often answer more than they were asked.
type state struct {
	Done    []string  `json:"done"`
	Pending []pending `json:"pending,omitempty"`
}

type pending struct {
	ID     string          `json:"id"`
	Values json.RawMessage `json:"values"`
}

// Session is a setup in progress. It survives closing the terminal.
type Session struct {
	dir   string
	now   time.Time
	p     *profile.Profile
	state state
}

// Open continues the setup in dir, or starts it.
func Open(dir string, now time.Time) (*Session, error) {
	p, err := profile.Load(dir)
	if err != nil && !errors.Is(err, profile.ErrNone) {
		return nil, err
	}
	s := &Session{dir: dir, now: now, p: p}
	b, err := os.ReadFile(s.path())
	if err == nil {
		if err := json.Unmarshal(b, &s.state); err != nil {
			return nil, fmt.Errorf("setup.json can't be read, delete it to start the setup again: %w", err)
		}
	}
	return s, nil
}

func (s *Session) path() string { return filepath.Join(s.dir, "setup.json") }

func (s *Session) write() error {
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.path(), b, 0o600)
}

// Profile is what has been confirmed so far.
func (s *Session) Profile() *profile.Profile { return s.p }

// Dir is the user's folder.
func (s *Session) Dir() string { return s.dir }

func (s *Session) questions() []*Question {
	var out []*Question
	for _, q := range Questions() {
		if q.applies == nil || q.applies(s.p) {
			out = append(out, q)
		}
	}
	return out
}

func (s *Session) done(id string) bool {
	for _, d := range s.state.Done {
		if d == id {
			return true
		}
	}
	return false
}

// Next returns the first question without a confirmed answer, with its place in
// the list. It returns nil when the setup is finished.
func (s *Session) Next() (q *Question, step, of int) {
	list := s.questions()
	for i, q := range list {
		if !s.done(q.ID) {
			of = len(list)
			if q.ID == "looking" { // the answer decides which questions follow
				of = len(Questions())
			}
			return q, i + 1, of
		}
	}
	return nil, len(list), len(list)
}

func (s *Session) question(id string) (*Question, error) {
	var ids []string
	for _, q := range s.questions() {
		if q.ID == id {
			return q, nil
		}
		ids = append(ids, q.ID)
	}
	return nil, fmt.Errorf("there is no question %q; the questions are %s", id, strings.Join(ids, ", "))
}

// Understood is what jobproof read in an answer.
type Understood struct {
	ID       string `json:"id"`
	Sentence string `json:"understood"`
	Saved    bool   `json:"saved"` // true for a picked option: the pick is the yes
}

// AnswerText reads what the user typed.
func (s *Session) AnswerText(id, text string) (Understood, error) {
	q, err := s.question(id)
	if err != nil {
		return Understood{}, err
	}
	a := q.start(s.p)
	if err := a.read(text, s.now); err != nil {
		return Understood{}, err
	}
	return s.propose(q, a)
}

// AnswerValues takes the fields an agent filled in from the user's words.
func (s *Session) AnswerValues(id string, values []byte) (Understood, error) {
	q, err := s.question(id)
	if err != nil {
		return Understood{}, err
	}
	a := q.start(s.p)
	if err := decode(values, a); err != nil {
		if q.Kind == Text {
			return Understood{}, fmt.Errorf("the values don't fit this question: %w", err)
		}
		return Understood{}, fmt.Errorf("the values don't fit this question, use {\"choice\": \"…\"} or {\"choices\": [\"…\"]}: %w", err)
	}
	return s.propose(q, a)
}

func decode(b []byte, a answer) error {
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	return d.Decode(a)
}

func (s *Session) propose(q *Question, a answer) (Understood, error) {
	if err := a.check(); err != nil {
		return Understood{}, err
	}
	u := Understood{ID: q.ID, Sentence: a.sentence()}
	if q.Kind != Text {
		u.Saved = true
		return u, s.keep(q, a)
	}
	b, err := json.Marshal(a)
	if err != nil {
		return u, err
	}
	s.drop(q.ID)
	s.state.Pending = append(s.state.Pending, pending{ID: q.ID, Values: b})
	return u, s.write()
}

func (s *Session) keep(q *Question, a answer) error {
	a.save(s.p)
	if err := s.p.Save(s.dir); err != nil {
		return err
	}
	s.drop(q.ID)
	if !s.done(q.ID) {
		s.state.Done = append(s.state.Done, q.ID)
	}
	return s.write()
}

func (s *Session) drop(id string) {
	var left []pending
	for _, w := range s.state.Pending {
		if w.ID != id {
			left = append(left, w)
		}
	}
	s.state.Pending = left
}

// Confirm saves the answer that waits. The sentence it returns is built again
// from the stored values, so it can't differ from what is saved.
func (s *Session) Confirm(id string) (Understood, error) {
	var values json.RawMessage
	for _, w := range s.state.Pending {
		if w.ID == id {
			values = w.Values
		}
	}
	if values == nil {
		return Understood{}, fmt.Errorf("no answer to %q is waiting for a yes", id)
	}
	q, err := s.question(id)
	if err != nil {
		return Understood{}, err
	}
	a := q.start(s.p)
	if err := decode(values, a); err != nil {
		return Understood{}, err
	}
	if err := a.check(); err != nil {
		return Understood{}, err
	}
	return Understood{ID: id, Sentence: a.sentence(), Saved: true}, s.keep(q, a)
}

// Redo opens a question again. The old answer stays until a new one is confirmed.
func (s *Session) Redo(id string) error {
	if _, err := s.question(id); err != nil {
		return err
	}
	var left []string
	for _, d := range s.state.Done {
		if d != id {
			left = append(left, d)
		}
	}
	s.state.Done = left
	s.drop(id)
	return s.write()
}

// Summary writes the profile back as the sentences the user confirmed.
func Summary(p *profile.Profile) [][2]string {
	var out [][2]string
	add := func(id string, ok bool, a answer) {
		if ok {
			out = append(out, [2]string{id, a.sentence()})
		}
	}
	pick := func(id string) *Question {
		for _, q := range Questions() {
			if q.ID == id {
				return q
			}
		}
		return nil
	}
	add("looking", p.Looking != "", &choice{q: pick("looking"), Choice: p.Looking})
	add("home", p.Country != "", &home{Country: p.Country, WorkIn: p.WorkIn})
	if p.Study != nil {
		add("study", true, &study{School: p.Study.School, Country: p.Study.Country, Until: p.Study.Until})
	}
	add("mandatory", p.Mandatory != "", &choice{q: pick("mandatory"), Choice: p.Mandatory})
	add("timing", p.Start.From != "", &timing{From: p.Start.From, To: p.Start.To, MinMonths: p.Length.Min, MaxMonths: p.Length.Max})
	add("languages", len(p.Languages) > 0, &tongues{p.Languages})
	add("areas", len(p.Areas) > 0, &choice{q: pick("areas"), Choices: p.Areas})
	add("places", len(p.Places) > 0, &places{p.Places})
	add("skills", len(p.Skills) > 0, &skills{p.Skills})
	add("resumes", len(p.Resumes) > 0, &resumes{p.Resumes})
	add("never", p.Rules.NeverUnpaid || len(p.Rules.Never) > 0, &never{p.Rules.NeverUnpaid, p.Rules.Never})
	return out
}
