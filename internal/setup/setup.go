// Package setup asks the user about themselves, one question at a time, and saves an
// answer in their own words only after they confirm what jobproof understood.
package setup

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/DalyChouikh/jobproof/internal/ask"
	"github.com/DalyChouikh/jobproof/internal/disk"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/terms"
)

type Kind string

const (
	Choice Kind = "choice"
	Multi  Kind = "multi"
	Text   Kind = "text"
	File   Kind = "file"
)

// Group keeps questions together that belong to the same thing.
type Group string

const (
	Papers Group = "Your resume"
	Wanted Group = "The job you want"
	You    Group = "About you"
)

type Question struct {
	ID      string            `json:"id"`
	Ask     string            `json:"ask"`
	Kind    Kind              `json:"kind"`
	Options []ask.Option      `json:"options,omitempty"`
	Example string            `json:"example,omitempty"`
	Fields  map[string]string `json:"fields,omitempty"`
	Name    string            `json:"-"`
	Group   Group             `json:"-"`
	Add     bool              `json:"add,omitempty"` // the user's own words are welcome, too

	applies    func(p *profile.Profile) bool
	newAnswer  func(q *Question, p *profile.Profile) answer
	saveChoice func(p *profile.Profile, a *choice)
	fromWords  func(string) []string
}

func (q *Question) offers(v string) bool {
	return slices.ContainsFunc(q.Options, func(o ask.Option) bool { return o.Value == v })
}

func (q *Question) label(v string) string {
	for _, o := range q.Options {
		if o.Value == v {
			return o.Label
		}
	}
	return v
}

func (q *Question) start(p *profile.Profile) answer {
	if q.newAnswer != nil {
		return q.newAnswer(q, p)
	}
	return &choice{q: q}
}

// eachResume is a question of its own only for an agent, and for what the files don't answer.
const eachResume = "resumes"

func internship(p *profile.Profile) bool { return p.Looking == profile.Internship }

func Questions() []*Question {
	var areas []ask.Option
	for _, a := range terms.Areas {
		areas = append(areas, ask.Option{Value: a.ID, Label: a.Label})
	}
	var degrees []ask.Option
	for _, d := range terms.Degrees {
		degrees = append(degrees, ask.Option{Value: d.ID, Label: d.Label})
	}
	return []*Question{
		{
			ID: "files", Name: "Resumes", Group: Papers,
			Ask: "Where is your resume?", Kind: File,
			Example:   "~/Documents/My resume.pdf",
			Fields:    map[string]string{"paths": "full paths of the user's resume files (PDF, Word .docx, OpenDocument or text); an empty list when they have none"},
			newAnswer: func(*Question, *profile.Profile) answer { return &files{} },
		},
		{
			ID: eachResume, Name: "Each resume is for", Group: Papers,
			Ask: "Which kind of work is each resume for?", Kind: Text,
			Example: "the first is for backend, the second for any job", applies: func(p *profile.Profile) bool { return len(p.Resumes) > 1 },
			Fields:    map[string]string{"resumes": "list of {name, area}; area is one of " + areaIDs() + ", or a kind of work in the user's own words; general means any job"},
			newAnswer: func(_ *Question, p *profile.Profile) answer { return &resumes{have: p.Resumes, areas: p.AllAreas()} },
		},
		{
			ID: "looking", Name: "Looking for", Group: Wanted,
			Ask: "What are you looking for?", Kind: Choice,
			Options: []ask.Option{{Value: profile.Internship, Label: "An internship"}, {Value: profile.FirstJob, Label: "A first job"}, {Value: profile.Job, Label: "A job, with experience"}, {Value: profile.Freelance, Label: "Freelance work"}},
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
			ID: "areas", Name: "Kinds of work", Group: Wanted,
			Ask: "Which kinds of work do you want? You can pick several.", Kind: Multi, Options: areas, Add: true,
			fromWords: terms.FindAreas,
			saveChoice: func(p *profile.Profile, a *choice) {
				p.Areas, p.Rules.NeverAreas, p.Rules.Never = a.Choices, without(p.Rules.NeverAreas, a.Choices), without(p.Rules.Never, a.Choices)
			},
		},
		{
			ID: "places", Name: "Where", Group: Wanted,
			Ask: "Where do you want to work?", Kind: Text,
			Example:   "Germany, the rest of the EU, or remote",
			Fields:    map[string]string{"places": "list of countries; use \"EU\" for the whole EU, \"remote\" for remote work and \"anywhere\" for any country"},
			newAnswer: func(*Question, *profile.Profile) answer { return &places{} },
		},
		{
			ID: "office", Name: "Days in the office", Group: Wanted,
			Ask: "How many days a week could you work in the office?", Kind: Choice, Options: officeDays,
			applies:   func(p *profile.Profile) bool { return !p.PicksOnlyRemote() },
			fromWords: officeFromWords,
			saveChoice: func(p *profile.Profile, a *choice) {
				days, _ := strconv.Atoi(a.Choice)
				p.Office = &days
			},
		},
		{
			ID: "timing", Name: "When", Group: Wanted,
			Ask: "When can you start, and how long can it last?", Kind: Text,
			Example:   "February to April 2027, for 4 to 6 months",
			Fields:    map[string]string{"from": "first possible start month, YYYY-MM", "to": "last possible start month, YYYY-MM", "min_months": "shortest length in months, internships only", "max_months": "longest length in months, internships only"},
			newAnswer: func(_ *Question, p *profile.Profile) answer { return &timing{needLength: internship(p)} },
		},
		{
			ID: "pay", Name: "Least pay", Group: Wanted,
			Ask: "What is the least pay you would accept, before tax?", Kind: Text,
			Example:   "1500 euros a month, or: any",
			Fields:    map[string]string{"least": "the lowest amount before tax, as a number; 0 when any pay is fine", "currency": "its code, such as EUR", "per": "month, year, day or hour"},
			newAnswer: func(*Question, *profile.Profile) answer { return &leastPay{} },
		},
		{
			ID: "never", Name: "Never show me", Group: Wanted,
			Ask: "Is there anything you never want? For example unpaid jobs, a kind of work, or a company.", Kind: Text,
			Example:   "unpaid jobs, security, or: nothing",
			Fields:    map[string]string{"unpaid": "true when unpaid jobs are unwanted", "areas": "list of kinds of work to leave out; one of " + areaIDs() + ", without general", "words": "list of companies or words to warn about"},
			newAnswer: func(_ *Question, p *profile.Profile) answer { return &never{wanted: p.Areas} },
		},
		{
			ID: "home", Name: "Where you live", Group: You,
			Ask: "Where do you live, and in which countries can you already work without a permit?", Kind: Text,
			Example:   "I live in Tunisia and can work only there",
			Fields:    map[string]string{"country": "country where the user lives", "work_in": "list of countries where they can work without a permit; use \"EU\" for EU citizens"},
			newAnswer: func(*Question, *profile.Profile) answer { return &home{} },
		},
		{
			ID: "study", Name: "School", Group: You,
			Ask: "Where do you study, and in which year do you finish?", Kind: Text,
			Example: "ISSAT Sousse in Tunisia, until 2027", applies: internship,
			Fields:    map[string]string{"school": "name of the school", "country": "country of the school", "until": "year of graduation"},
			newAnswer: func(_ *Question, p *profile.Profile) answer { return &study{home: p.Country} },
		},
		{
			ID: "mandatory", Name: "Internship required", Group: You,
			Ask: "Does your degree require this internship?", Kind: Choice, applies: internship,
			Options:    []ask.Option{{Value: "yes", Label: "Yes, it's mandatory"}, {Value: "no", Label: "No, it's my choice"}, {Value: "unsure", Label: "I'm not sure"}},
			saveChoice: func(p *profile.Profile, a *choice) { p.Mandatory = a.Choice },
		},
		{
			ID: "degree", Name: "Highest degree", Group: You,
			Ask: "What is your highest degree? Count the one you study for.", Kind: Choice,
			Options:    append(degrees, ask.Option{Value: noDegree, Label: "None of these"}),
			saveChoice: func(p *profile.Profile, a *choice) { p.Degree = a.Choice },
		},
		{
			ID: "languages", Name: "Languages", Group: You,
			Ask: "Which languages do you speak, and how well?", Kind: Text,
			Example:   "English B2, French B1, Arabic native",
			Fields:    map[string]string{"languages": "list of {name, level}; level is A1, A2, B1, B2, C1, C2 or native"},
			newAnswer: func(*Question, *profile.Profile) answer { return &tongues{} },
		},
		{
			ID: "skills", Name: "Skills", Group: You,
			Ask: "Which skills could you talk about in an interview?", Kind: Text,
			Example:   "Go, TypeScript, React, PostgreSQL, Docker",
			Fields:    map[string]string{"skills": "list of skills; when the user gives a resume, list only skills that are in it"},
			newAnswer: func(*Question, *profile.Profile) answer { return &skills{} },
		},
		{
			ID: "career", Name: "Experience", Group: You,
			Ask: "Which jobs, projects and studies can you show?", Kind: Text,
			Example:   "Backend intern at Northwind Labs, June to August 2026",
			Fields:    map[string]string{"entries": "list of {kind, title, from, to, lines, file}; kind is job, project, education, certificate or other; from and to are 2026-06, 2026 or now; lines are what the user did there; file is the resume it comes from, and then title and lines must be copied from it exactly; an empty list when they have none"},
			newAnswer: func(_ *Question, p *profile.Profile) answer { return &history{resumes: p.Resumes} },
		},
		{
			ID: "links", Name: "Links", Group: You,
			Ask: "Which links do you show employers?", Kind: Text,
			Example:   "github.com/your-name, or: none",
			Fields:    map[string]string{"links": "list of links, such as GitHub or a portfolio; an empty list when they have none"},
			newAnswer: func(*Question, *profile.Profile) answer { return &links{} },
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

type Session struct {
	dir   string
	now   time.Time
	p     *profile.Profile
	state state
}

// Open continues the setup in dir, or starts it.
func Open(dir string, now time.Time) (*Session, error) {
	s := &Session{dir: dir, now: now}
	if err := s.read(); err != nil {
		return nil, err
	}
	return s, nil
}

// read comes before every change, because the page and the terminal can be open together,
// and a later save would bring older answers back.
func (s *Session) read() error {
	p, err := profile.Load(s.dir)
	if err != nil && !errors.Is(err, profile.ErrNone) {
		return err
	}
	var now state
	b, err := disk.Read(s.path())
	if err != nil {
		return err
	}
	if len(b) > 0 {
		if err := json.Unmarshal(b, &now); err != nil {
			return fmt.Errorf("setup.json can't be read, delete it to start the setup again: %w", err)
		}
	}
	if s.p == nil {
		s.p = p
	}
	*s.p, s.state = *p, now
	return nil
}

func (s *Session) path() string { return filepath.Join(s.dir, "setup.json") }

func (s *Session) write() error {
	b, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return err
	}
	return disk.Write(s.path(), b)
}

// Profile is what has been confirmed so far.
func (s *Session) Profile() *profile.Profile { return s.p }

func (s *Session) Dir() string { return s.dir }

// Questions are the ones that fit what the user is looking for.
func (s *Session) Questions() []*Question {
	var out []*Question
	for _, q := range Questions() {
		if q.applies == nil || q.applies(s.p) {
			out = append(out, q)
		}
	}
	return out
}

func (s *Session) done(id string) bool {
	return slices.Contains(s.state.Done, id)
}

// Begun says that a question is answered already.
func (s *Session) Begun() bool {
	return slices.ContainsFunc(s.Questions(), func(q *Question) bool { return s.done(q.ID) })
}

// Next returns the first question without a confirmed answer, with its place in
// the list. It returns nil when the setup is finished.
func (s *Session) Next() (q *Question, step, of int) {
	list := s.Questions()
	for i, q := range list {
		if !s.done(q.ID) {
			of = len(list)
			if !s.done("looking") { // the answer decides which questions follow
				of = len(Questions())
			}
			return q, i + 1, of
		}
	}
	return nil, len(list), len(list)
}

func question(id string) *Question {
	for _, q := range Questions() {
		if q.ID == id {
			return q
		}
	}
	return nil
}

// NameOf is how the screens call a question.
func NameOf(id string) string {
	if q := question(id); q != nil {
		return q.Name
	}
	return id
}

func (s *Session) question(id string) (*Question, error) {
	var ids []string
	for _, q := range s.Questions() {
		if q.ID == id {
			return q, nil
		}
		ids = append(ids, q.ID)
	}
	return nil, fmt.Errorf("there is no question %q; the questions are %s", id, strings.Join(ids, ", "))
}

type Understood struct {
	ID       string `json:"id"`
	Sentence string `json:"understood"`
	Saved    bool   `json:"saved"` // true for a picked option: the pick is the yes
}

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
	if err := s.wait(q.ID, a); err != nil {
		return u, err
	}
	return u, s.write()
}

func (s *Session) wait(id string, a answer) error {
	b, err := json.Marshal(a)
	if err != nil {
		return err
	}
	s.drop(id)
	s.state.Pending = append(s.state.Pending, pending{ID: id, Values: b})
	return nil
}

func (s *Session) keep(q *Question, a answer) error {
	read, fromFiles := a.(*files)
	if fromFiles {
		var others []profile.Resume
		if read.beside {
			others = s.p.Resumes
		}
		read.interpret(s.now, others...)
	}
	changed, shelved := a.(*arranged)
	a.save(s.p)
	if err := s.p.Save(s.dir); err != nil {
		return err
	}
	s.drop(q.ID)
	s.finish(q.ID)
	if fromFiles {
		if err := s.suggest(read.found); err != nil {
			return err
		}
	}
	if shelved {
		s.drop(eachResume)
		if changed.area == "" && filepath.Dir(changed.key) == CopiesIn(s.dir) {
			_ = os.Remove(changed.key)
		}
	}
	if shelved || fromFiles && read.beside {
		s.finish(eachResume)
	}
	return s.write()
}

func (s *Session) finish(id string) {
	if !s.done(id) {
		s.state.Done = append(s.state.Done, id)
	}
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
	q := question(id)
	if q == nil {
		return Understood{}, fmt.Errorf("there is no question %q any more", id)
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

// Limits says what the rules don't cover yet for this user, if anything.
func Limits(p *profile.Profile) string {
	if internship(p) {
		return ""
	}
	return "the rules are finished for internships. For other jobs I don't check how long the contract lasts."
}

// Line is one confirmed answer, as a sentence and in a few words.
type Line struct{ ID, Sentence, Brief string }

func (s *Session) Summary() []Line {
	p := s.p
	var out []Line
	add := func(id string, ok bool, a answer) {
		if ok {
			out = append(out, Line{id, a.sentence(), a.brief()})
		}
	}
	add("files", len(p.Resumes) > 0, &files{resumes: p.Resumes})
	add("looking", p.Looking != "", &choice{q: question("looking"), Choice: p.Looking})
	add("home", p.Country != "", &home{Country: p.Country, WorkIn: p.WorkIn})
	if p.Study != nil {
		add("study", true, &study{School: p.Study.School, Country: p.Study.Country, Until: p.Study.Until})
	}
	add("mandatory", p.Mandatory != "", &choice{q: question("mandatory"), Choice: p.Mandatory})
	add("timing", p.Start.From != "", &timing{From: p.Start.From, To: p.Start.To, MinMonths: p.Length.Min, MaxMonths: p.Length.Max})
	add("languages", len(p.Languages) > 0, &tongues{p.Languages})
	add("degree", p.Degree != "", &choice{q: question("degree"), Choice: p.Degree})
	add("areas", len(p.Areas) > 0, &choice{q: question("areas"), Choices: p.Areas})
	add("places", len(p.Places) > 0, &places{p.Places})
	if p.Office != nil && !p.PicksOnlyRemote() {
		add("office", true, &choice{q: question("office"), Choice: strconv.Itoa(*p.Office)})
	}
	if p.Pay != nil {
		add("pay", true, &leastPay{p.Pay.Amount, p.Pay.Currency, p.Pay.Per})
	} else {
		add("pay", s.done("pay"), &leastPay{})
	}
	add("skills", len(p.Skills) > 0, &skills{p.Skills})
	add("career", len(p.Career) > 0, &history{Entries: p.Career})
	add("links", len(p.Links) > 0, &links{p.Links})
	add(eachResume, len(p.Resumes) > 1, &resumes{Resumes: p.Resumes})
	add("never", p.Rules.NeverUnpaid || len(p.Rules.Never)+len(p.Rules.NeverAreas) > 0, &never{Unpaid: p.Rules.NeverUnpaid, Words: p.Rules.Never, Areas: p.Rules.NeverAreas})
	return out
}
