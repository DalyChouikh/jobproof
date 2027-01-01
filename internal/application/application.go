// Package application helps to apply for one tracked job: which resume to send, what
// to write, and what to do next. It never sends anything.
package application

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/DalyChouikh/jobproof/internal/career"
	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/document"
	"github.com/DalyChouikh/jobproof/internal/facts"
	"github.com/DalyChouikh/jobproof/internal/order"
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
	Files   string // where letters and resumes go, unless the user chose a folder
	Spare   string // when that one can't be written
	Printer Printer
	Agents  []check.Agent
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
	OwnResume   *OwnFile // that was made for this job
	OwnLetter   *OwnFile
	earlier     []writing.Earlier
	plan        *resume.Plan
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
	if c.OwnResume, err = own(st, job, resumeFile); err != nil {
		return nil, err
	}
	if c.OwnLetter, err = own(st, job, letterFile); err != nil {
		return nil, err
	}
	c.look()
	return c, nil
}

// Preview is the case of a job that isn't saved yet.
func (d *Desk) Preview(a check.Assessment) (*Case, error) {
	p, err := profile.Load(d.Dir)
	if err != nil {
		return nil, err
	}
	c := &Case{Assessment: a, Profile: p, Job: &store.Job{Status: store.ToApply}, now: d.Now()}
	c.look()
	return c, nil
}

func (c *Case) look() {
	c.Need = c.need()
	c.Suggestions = c.suggest()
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

// Plan reads the user's resumes again, for a new one that starts from the closest.
func (c *Case) Plan() *resume.Plan {
	if c.plan != nil {
		return c.plan
	}
	c.plan = &resume.Plan{Profile: c.Profile, Score: c.Score, Title: c.Posting.Title, Ad: c.Posting.Text, Now: c.now}
	for _, r := range c.Profile.Resumes {
		sheet, err := sheetOf(r, c.now)
		if err != nil {
			continue
		}
		if r.Name == c.Resume && r.Path == c.ResumePath {
			c.plan.File, c.plan.Sheet = r.Name, sheet
		} else {
			c.plan.Others = append(c.plan.Others, sheet)
		}
	}
	return c.plan
}

func (c *Case) suggest() []Suggestion {
	var out []Suggestion
	add := func(k writing.Kind, why string, args ...any) {
		if c.Piece(writing.Order{Kind: k}) == nil {
			out = append(out, Suggestion{k, fmt.Sprintf(why, args...)})
		}
	}
	switch c.Job.Status {
	case store.ToApply:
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
	about := writing.About{
		Posting: c.Posting, Score: c.Score, Open: c.Verdict.Notes, AppliedOn: c.Job.AppliedOn, Profile: c.Profile,
		HasLetter: c.Piece(writing.Order{Kind: writing.Letter}) != nil, Earlier: c.earlier, Now: c.now,
	}
	if o.Kind == writing.Summary {
		about.Headline, about.Summary = c.Plan().Sheet.Headline, c.Plan().Sheet.Summary
	}
	return writing.New(o, about)
}

// Person is who the ad names as the contact, or nobody.
func (c *Case) Person() string { return writing.PersonIn(c.Posting.Text, c.Posting.Company) }

// Top orders a headline and a summary for a resume with these entries.
func (c *Case) Top(choice resume.Choice) writing.Order {
	return writing.Order{Kind: writing.Summary, Language: c.Plan().Language(choice), Use: choice.Entries}
}

// Choice is what the last resume for this job was made with, or else a suggestion.
func (c *Case) Choice() resume.Choice {
	if c.OwnResume != nil {
		var before resume.Choice
		if err := json.Unmarshal(c.OwnResume.MadeWith, &before); err == nil {
			if before = c.Plan().Still(before); len(before.Entries) > 0 {
				return before
			}
		}
	}
	return c.Plan().Suggest()
}

// CheckTop looks at a headline and a summary that aren't those of the user's own resume.
func (c *Case) CheckTop(choice resume.Choice) ([]writing.Finding, error) {
	own := c.Plan().Sheet
	if (choice.Headline == "" || choice.Headline == own.Headline) && (choice.Summary == "" || choice.Summary == own.Summary) {
		return nil, nil
	}
	return c.Check(c.TopPiece(choice))
}

// TopPiece is the headline and the summary as one text.
func (c *Case) TopPiece(choice resume.Choice) *Piece {
	o := c.Top(choice)
	o.Confirmed = slices.Clone(choice.Confirmed)
	return &Piece{Order: o, Text: writing.JoinTop(choice.Headline, choice.Summary), By: choice.TopBy}
}

// WithTop puts that text into the choice.
func (p *Piece) WithTop(choice resume.Choice) resume.Choice {
	choice.Headline, choice.Summary = writing.Top(p.Text)
	choice.TopBy, choice.Confirmed = p.By, slices.Clone(p.Order.Confirmed)
	return choice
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
func (c *Case) Draft(ctx context.Context, o writing.Order, by *check.AI) (*Piece, error) {
	b, err := c.Brief(o)
	if err != nil {
		return nil, err
	}
	who := by.Label()
	ask := func(before *writing.Draft, found []writing.Finding) (*writing.Draft, []writing.Finding, error) {
		answer, used, err := by.Ask(ctx, b.Prompt(before, found), writing.Schema)
		if err != nil {
			return nil, nil, err
		}
		who = used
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
	return c.piece(b, best, who), nil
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
	if c.Job.AppliedOn != "" || !slices.Contains(after, k) || !slices.Contains([]string{"", store.ToApply, store.Skipped}, c.Job.Status) {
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

// Remove forgets a text. A letter takes its Word and PDF file along, and over says that the
// user's own changes in them may go.
func (d *Desk) Remove(c *Case, p *Piece, over bool) error {
	if p.Order.Kind == writing.Letter && c.OwnLetter != nil {
		if err := d.RemoveLetter(c, over); err != nil {
			return err
		}
	}
	st, err := store.Open(d.Dir, d.Now)
	if err != nil {
		return err
	}
	defer st.Close()
	return st.RemoveText(p.ID)
}

func (d *Desk) SaveContact(contact profile.Contact) error {
	return d.change(func(p *profile.Profile) { p.Contact = contact })
}

func (d *Desk) SaveAI(ai profile.AI) error {
	return d.change(func(p *profile.Profile) { p.AI = ai })
}

func (d *Desk) SaveOrder(by order.By) error {
	return d.change(func(p *profile.Profile) { p.Rules.Order = string(by) })
}

func (d *Desk) change(how func(*profile.Profile)) error {
	p, err := profile.Load(d.Dir)
	if err != nil {
		return err
	}
	how(p)
	return p.Save(d.Dir)
}

const shortestSample = 200 // characters; less doesn't show how somebody writes

// SaveSample keeps a text that the user wrote on their own, so that a draft can sound like
// them. An empty one takes it away.
func (d *Desk) SaveSample(text string) error {
	if n := len([]rune(strings.TrimSpace(text))); n > 0 && n < shortestSample {
		return fmt.Errorf("this is too short to show how you write: it has %d characters, and I need %d", n, shortestSample)
	}
	return profile.SaveSample(d.Dir, text)
}

// SampleFrom takes the text of a file, such as an old letter.
func (d *Desk) SampleFrom(path string) error {
	doc, err := document.Read(path)
	if err != nil {
		return err
	}
	if err := d.SaveSample(doc.Text); err != nil {
		return err
	}
	d.dropCopy(doc.Path)
	return nil
}

// Reach is what can stand on top of a letter and a resume: a name, and all the ways to
// reach the user. What they saved comes first, then what their resumes say.
type Reach struct {
	Name string
	Ways []string
}

func (c *Case) Reach() Reach {
	return reachOf(c.Profile, append([]career.Sheet{c.Plan().Sheet}, c.Plan().Others...))
}

func (d *Desk) Reach(p *profile.Profile) Reach {
	var sheets []career.Sheet
	for _, r := range p.Resumes {
		if sheet, err := sheetOf(r, d.Now()); err == nil {
			sheets = append(sheets, sheet)
		}
	}
	return reachOf(p, sheets)
}

func reachOf(p *profile.Profile, sheets []career.Sheet) Reach {
	out := Reach{Name: p.Contact.Name}
	add := func(ways []string) {
		for _, w := range ways {
			if w = strings.TrimSpace(w); w != "" && !slices.Contains(out.Ways, w) {
				out.Ways = append(out.Ways, w)
			}
		}
	}
	add(strings.Split(p.Contact.Reach, profile.Between))
	for _, sheet := range sheets {
		out.Name = cmp.Or(out.Name, sheet.Name)
		add(sheet.Reach)
	}
	return out
}

func sheetOf(r profile.Resume, now time.Time) (career.Sheet, error) {
	d, err := document.Read(r.Path)
	if err != nil {
		return career.Sheet{}, err
	}
	return career.Read(r.Name, d.Text, d.Links, now).Sheet, nil
}
