// Package application helps to apply for one tracked job: which resume to send, what
// to write, and what to do next. It never sends anything.
package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/document"
	"github.com/DalyChouikh/jobproof/internal/facts"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/resume"
	"github.com/DalyChouikh/jobproof/internal/score"
	"github.com/DalyChouikh/jobproof/internal/store"
	"github.com/DalyChouikh/jobproof/internal/verdict"
	"github.com/DalyChouikh/jobproof/internal/writing"
)

const patience = 10 // days without an answer before asking is welcome

type Desk struct {
	Dir     string // the user's jobproof folder
	Files   string // where letters and resumes go
	Printer Printer
	Now     func() time.Time
}

// Piece is one text for a job. Doubts are sentences of an AI that no fact stands behind.
type Piece struct {
	ID      int64             `json:"id,omitempty"`
	Order   writing.Order     `json:"order"`
	Subject string            `json:"subject,omitempty"`
	Text    string            `json:"text"`
	By      string            `json:"by,omitempty"` // the AI that wrote the first draft
	Proofs  []writing.Proof   `json:"proofs,omitempty"`
	Doubts  []writing.Finding `json:"doubts,omitempty"`
	SavedAt string            `json:"saved_at,omitempty"`
}

// Suggestion is a text that this job needs now.
type Suggestion struct {
	Kind writing.Kind `json:"kind"`
	Why  string       `json:"why"`
}

// Case is one job with everything that belongs to the application for it.
type Case struct {
	check.Assessment
	Job         *store.Job
	Profile     *profile.Profile
	Language    string // of the ad, or English when jobproof can't write that one
	Pieces      []Piece
	Suggestions []Suggestion
	Need        resume.Need
	OwnResume   *store.Event // the last one that was made for this job
	earlier     []writing.Earlier
	now         time.Time
}

func (d *Desk) Open(job int64) (*Case, error) {
	p, err := profile.Load(d.Dir)
	if err != nil {
		return nil, err
	}
	checker, err := check.New(d.Dir, nil, d.Now)
	if err != nil {
		return nil, err
	}
	st, err := store.Open(d.Dir, d.Now)
	if err != nil {
		return nil, err
	}
	defer st.Close()
	c := &Case{Profile: p, now: d.Now()}
	if c.Job, err = st.Get(job); err != nil {
		return nil, err
	}
	var checked bool
	if c.Assessment, checked = checker.Again(c.Job); !checked {
		return nil, fmt.Errorf("I don't know the text of job %d yet: check its link first", job)
	}
	c.Language = writing.LanguageFor(facts.LanguageOf(c.Job.Text))
	texts, err := st.Texts(job)
	if err != nil {
		return nil, err
	}
	for _, t := range texts {
		c.Pieces = append(c.Pieces, pieceOf(t))
	}
	others, err := st.TextsByCompany(job)
	if err != nil {
		return nil, err
	}
	for company, texts := range others {
		c.earlier = append(c.earlier, writing.Earlier{Company: company, Texts: texts})
	}
	slices.SortFunc(c.earlier, func(a, b writing.Earlier) int { return strings.Compare(a.Company, b.Company) })
	history, err := st.History(job)
	if err != nil {
		return nil, err
	}
	for i := range history {
		if history[i].What == madeResume {
			c.OwnResume = &history[i]
		}
	}
	c.Need = c.need()
	c.Suggestions = c.suggest()
	return c, nil
}

func pieceOf(t store.Text) Piece {
	var p Piece
	_ = json.Unmarshal(t.MadeWith, &p)
	p.ID, p.Subject, p.Text, p.SavedAt = t.ID, t.Subject, t.Text, t.SavedAt
	p.Order.Kind = writing.Kind(t.Kind)
	if t.About != "" {
		p.Order.Question = t.About
	}
	return p
}

// need reads the file again, because the profile keeps only the skills it named.
func (c *Case) need() resume.Need {
	i := slices.IndexFunc(c.Profile.Resumes, func(r profile.Resume) bool { return r.Name == c.Resume && r.Path == c.ResumePath })
	if i < 0 {
		return resume.Look(c.Score, "", "")
	}
	r := c.Profile.Resumes[i]
	text := strings.Join(r.Skills, "\n")
	if d, err := document.Read(r.Path); err == nil {
		text = d.Text
	}
	return resume.Look(c.Score, r.Name, text)
}

func (c *Case) suggest() []Suggestion {
	var out []Suggestion
	add := func(k writing.Kind, why string, args ...any) {
		if c.Piece(writing.Order{Kind: k}) == nil {
			out = append(out, Suggestion{k, fmt.Sprintf(why, args...)})
		}
	}
	switch c.Job.Status {
	case "To apply":
		if n := len(c.Verdict.Notes); n > 0 && c.Verdict.Verdict == verdict.Ask {
			add(writing.Question, "The ad leaves something open that decides if you can apply.")
		}
	case "Applied", "Screening":
		if day, err := time.Parse(time.DateOnly, c.Job.AppliedOn); err == nil {
			if days := int(c.now.Sub(day).Hours() / 24); days >= patience {
				add(writing.FollowUp, "You applied %d days ago.", days)
			}
		}
	case "Interview", "Technical test":
		add(writing.Thanks, "It should go out within 24 hours after the interview.")
	}
	return out
}

// Piece returns the saved text for the same purpose, or nil.
func (c *Case) Piece(o writing.Order) *Piece {
	for i := range c.Pieces {
		if c.Pieces[i].Order.Same(o) {
			return &c.Pieces[i]
		}
	}
	return nil
}

func (c *Case) Proofs() []score.Proof { return c.Score.Proofs(c.Profile.Career) }

// Keep puts a text that was saved after the case was opened into it.
func (c *Case) Keep(p *Piece) {
	if i := slices.IndexFunc(c.Pieces, func(x Piece) bool { return x.ID == p.ID }); i >= 0 {
		c.Pieces[i] = *p
		return
	}
	c.Pieces = append(c.Pieces, *p)
}

// Questions are what the ad leaves open, in that language.
func (c *Case) Questions(language string) []string {
	return writing.QuestionsFor(language, c.Verdict.Notes, c.Profile)
}

// FirstQuestions are those to ask before applying.
func (c *Case) FirstQuestions(language string) []string {
	return writing.QuestionsFor(language, writing.Deciding(c.Verdict.Notes), c.Profile)
}

func (c *Case) Brief(o writing.Order) (*writing.Brief, error) {
	if o.Language == "" {
		o.Language = c.Language
	}
	if o.Kind == writing.Question && len(o.Questions) == 0 {
		o.Questions = c.FirstQuestions(o.Language)
	}
	return writing.New(o, writing.About{
		Posting: c.Posting, Score: c.Score, Open: c.Verdict.Notes, AppliedOn: c.Job.AppliedOn, Profile: c.Profile,
		HasLetter: c.Piece(writing.Order{Kind: writing.Letter}) != nil, Earlier: c.earlier, Now: c.now,
	})
}

// Start is the whole text for a short email, and otherwise a start with gaps for the user.
func (c *Case) Start(o writing.Order) (*Piece, error) {
	b, err := c.Brief(o)
	if err != nil {
		return nil, err
	}
	return &Piece{Order: b.Order, Subject: b.Subject(), Text: b.Start()}, nil
}

// Find is like Piece, and also finds the only text of a kind when the order doesn't say
// which question it's about.
func (c *Case) Find(o writing.Order) *Piece {
	if p := c.Piece(o); p != nil || o.Question != "" {
		return p
	}
	var found *Piece
	for i := range c.Pieces {
		if c.Pieces[i].Order.Kind == o.Kind {
			if found != nil {
				return nil
			}
			found = &c.Pieces[i]
		}
	}
	return found
}

// Rewrite takes the user's own version of a text, saved before or not.
func (c *Case) Rewrite(p *Piece, o writing.Order, text string) (*Piece, error) {
	start, err := c.Start(o)
	if err != nil {
		return nil, err
	}
	if p != nil {
		x := *p
		x.Order, start = start.Order, &x
	}
	start.Text = strings.TrimSpace(text)
	return start, nil
}

// Replaces returns the saved text that a new one would overwrite, if somebody worked on it.
func (c *Case) Replaces(o writing.Order) *Piece {
	p := c.Piece(o)
	if p == nil {
		return nil
	}
	if start, err := c.Start(p.Order); err == nil && start.Text == p.Text {
		return nil
	}
	return p
}

// Draft has an AI write a first draft. What the check finds goes back to it once, and
// the better one of the two stays.
func (c *Case) Draft(ctx context.Context, o writing.Order, by check.Agent) (*Piece, error) {
	b, err := c.Brief(o)
	if err != nil {
		return nil, err
	}
	ask := func(before *writing.Draft, found []writing.Finding) (*writing.Draft, []writing.Finding, error) {
		answer, err := by.Ask(ctx, b.Prompt(before, found), writing.Schema)
		if err != nil {
			return nil, nil, err
		}
		d, err := writing.ParseDraft(answer)
		if err != nil {
			return nil, nil, fmt.Errorf("%s didn't write a draft that I can use: %w", by.Name(), err)
		}
		return d, b.CheckDraft(d), nil
	}
	best, found, err := ask(nil, nil)
	if err != nil {
		return nil, err
	}
	if wrong := writing.ForTheWriter(found); len(wrong) > 0 {
		second, again, err := ask(best, wrong)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err == nil && writing.Weight(again) < writing.Weight(found) {
			best = second
		}
	}
	return c.piece(b, best, by.Name()), nil
}

// Judge takes a draft that an agent wrote with the same facts and rules.
func (c *Case) Judge(o writing.Order, d *writing.Draft, by string) (*Piece, error) {
	b, err := c.Brief(o)
	if err != nil {
		return nil, err
	}
	return c.piece(b, d, by), nil
}

func (c *Case) piece(b *writing.Brief, d *writing.Draft, by string) *Piece {
	return &Piece{Order: b.Order, Subject: b.Subject(), Text: b.Text(d), By: by, Proofs: b.Proofs(d), Doubts: b.Doubts(d)}
}

// Check looks at a text again, for example after the user changed it.
func (c *Case) Check(p *Piece) ([]writing.Finding, error) {
	b, err := c.Brief(p.Order)
	if err != nil {
		return nil, err
	}
	var out []writing.Finding
	if f := c.tooEarly(p.Order.Kind); f != nil {
		out = append(out, *f)
	}
	for _, f := range p.Doubts {
		if f.Words != "" && strings.Contains(strings.ToLower(p.Text), strings.ToLower(f.Words)) && !slices.Contains(p.Order.Confirmed, f.Words) {
			out = append(out, f)
		}
	}
	return append(out, b.Check(p.Text)...), nil
}

// tooEarly finds an email that says "I applied" when the user's list says they didn't.
func (c *Case) tooEarly(k writing.Kind) *writing.Finding {
	after := []writing.Kind{writing.FollowUp, writing.Thanks, writing.NewDate, writing.Withdraw, writing.Decline}
	if c.Job.AppliedOn != "" || !slices.Contains(after, k) || !slices.Contains([]string{"", "To apply", "Skipped"}, c.Job.Status) {
		return nil
	}
	return &writing.Finding{Fix: true, Why: "Your list says that you haven't applied here yet. If you have, change the status of the job first."}
}

// Confirm records that the user says these words are true.
func (p *Piece) Confirm(words string) {
	if words != "" && !slices.Contains(p.Order.Confirmed, words) {
		p.Order.Confirmed = append(p.Order.Confirmed, words)
	}
}

func (p *Piece) Day() string { return p.SavedAt[:min(len(p.SavedAt), len(time.DateOnly))] }

func (d *Desk) Save(job int64, p *Piece) error {
	if strings.TrimSpace(p.Text) == "" {
		return errors.New("there is no text to save")
	}
	with := *p
	with.ID, with.Subject, with.Text, with.SavedAt = 0, "", "", ""
	b, err := json.Marshal(with)
	if err != nil {
		return err
	}
	st, err := store.Open(d.Dir, d.Now)
	if err != nil {
		return err
	}
	defer st.Close()
	t := &store.Text{ID: p.ID, Kind: string(p.Order.Kind), Subject: p.Subject, Text: p.Text, MadeWith: b}
	if p.Order.Kind == writing.Answer || p.Order.Kind == writing.Email {
		t.About = p.Order.Question
	}
	if err := st.SaveText(job, t, p.Order.Kind.Label()); err != nil {
		return err
	}
	p.ID, p.SavedAt = t.ID, t.SavedAt
	return nil
}

func (d *Desk) Remove(p *Piece) error {
	st, err := store.Open(d.Dir, d.Now)
	if err != nil {
		return err
	}
	defer st.Close()
	return st.RemoveText(p.ID)
}

func (d *Desk) SaveContact(contact profile.Contact) error {
	p, err := profile.Load(d.Dir)
	if err != nil {
		return err
	}
	p.Contact = contact
	return p.Save(d.Dir)
}

var (
	mail     = regexp.MustCompile(`[\w.+-]+@[\w-]+(?:\.[\w-]+)+`)
	fullName = regexp.MustCompile(`^\p{Lu}[\pL'’-]+(?:\s+[\pL'’-]+){1,4}$`)
)

// Contact proposes the name and email at the top of the user's resume, for them to confirm.
func (c *Case) Contact() profile.Contact {
	out := c.Profile.Contact
	for _, r := range c.Profile.Resumes {
		if out.Name != "" && out.Reach != "" {
			break
		}
		d, err := document.Read(r.Path)
		if err != nil {
			continue
		}
		first, _, _ := strings.Cut(strings.TrimSpace(d.Text), "\n")
		if first = strings.Join(strings.Fields(first), " "); out.Name == "" && fullName.MatchString(first) {
			out.Name = first
		}
		if out.Reach == "" {
			out.Reach = mail.FindString(d.Text)
		}
	}
	return out
}
