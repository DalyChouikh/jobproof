// Package check runs a whole check: it reads a posting, decides, scores it and
// keeps the outcome in the tracker.
package check

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/DalyChouikh/jobproof/internal/ask"
	"github.com/DalyChouikh/jobproof/internal/document"
	"github.com/DalyChouikh/jobproof/internal/facts"
	"github.com/DalyChouikh/jobproof/internal/order"
	"github.com/DalyChouikh/jobproof/internal/place"
	"github.com/DalyChouikh/jobproof/internal/posting"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/reading"
	"github.com/DalyChouikh/jobproof/internal/score"
	"github.com/DalyChouikh/jobproof/internal/sift"
	"github.com/DalyChouikh/jobproof/internal/source"
	"github.com/DalyChouikh/jobproof/internal/store"
	"github.com/DalyChouikh/jobproof/internal/terms"
	"github.com/DalyChouikh/jobproof/internal/verdict"
	"github.com/DalyChouikh/jobproof/internal/when"
	"github.com/DalyChouikh/jobproof/internal/wish"
)

const (
	shortestAd     = 80
	longestTitle   = 120
	pastedAdSource = "pasted text"
	seenOpen       = "open"
	notSure        = "unsure"
)

var remote = regexp.MustCompile(`(?i)\bremote\b`)

type Checker struct {
	dir     string
	profile *profile.Profile
	reader  *source.Reader
	now     func() time.Time
}

// New fails with profile.ErrNone when the user hasn't done the setup.
func New(dir string, reader *source.Reader, now func() time.Time) (*Checker, error) {
	p, err := profile.Load(dir)
	if err != nil {
		return nil, err
	}
	return &Checker{dir: dir, profile: p, reader: reader, now: now}, nil
}

// Assessment is what jobproof thinks of one posting. The tracker stores it as
// JSON, so renaming a field here loses it for jobs that are already tracked.
type Assessment struct {
	Posting    *posting.Posting `json:"posting"`
	Reading    *reading.Reading `json:"reading,omitempty"`
	ReadBy     string           `json:"read_by,omitempty"` // the AI and its model
	ReadOn     string           `json:"read_on,omitempty"`
	Verdict    verdict.Result   `json:"verdict"`
	Score      score.Score      `json:"score"`
	Resume     string           `json:"resume,omitempty"`
	ResumePath string           `json:"resume_path,omitempty"`
	ResumeWhy  string           `json:"resume_why,omitempty"`
}

func (a Assessment) NeedsReading() bool {
	return a.Verdict.Quick && a.Posting.Status != posting.Closed && a.Posting.Text != ""
}

// How says who read the ad and who decided.
func (a Assessment) How() string {
	switch {
	case a.NeedsReading():
		return "Quick check without AI: it can miss details in long sentences."
	case a.Verdict.Quick:
		return ""
	case a.ReadBy == "":
		return "Full check: an AI read the ad, and fixed rules decided."
	}
	return fmt.Sprintf("Full check: %s read the ad on %s, and fixed rules decided.", a.ReadBy, when.InWords(a.ReadOn))
}

type Outcome struct {
	Assessment
	Job         *store.Job
	New         bool
	AppliedHere []*store.Job
}

// UnreadableError means the page opened but holds no text to judge.
type UnreadableError struct {
	URL    string
	Reason string
}

func (e *UnreadableError) Error() string { return "I couldn't read this page: " + e.Reason }

// Link checks the job behind a link with the fixed rules only.
func (c *Checker) Link(ctx context.Context, link string) (*Outcome, error) {
	p, err := c.reader.Read(ctx, link)
	if err != nil {
		return nil, err
	}
	if p.Text == "" && p.Status != posting.Closed {
		return nil, &UnreadableError{URL: p.URL, Reason: p.StatusProof}
	}
	return c.quick(p)
}

type Pasted struct {
	Link, Text, Title, Company, Location string
	SeenOpen                             bool
}

// Details asks what the text alone doesn't tell for sure.
func (p *Pasted) Details() []ask.Question {
	line := func(f ask.Field, value *string) ask.Question {
		return ask.Question{
			Field: func() *ask.Field {
				f := f
				f.Picked = []string{*value}
				return &f
			},
			Take: func(v []string) error {
				*value = v[0]
				return nil
			},
		}
	}
	if first, _, _ := strings.Cut(strings.TrimSpace(p.Text), "\n"); p.Title == "" && len([]rune(first)) <= longestTitle {
		p.Title = strings.Join(strings.Fields(first), " ")
	}
	return []ask.Question{
		line(ask.Field{Ask: "What is the job title?"}, &p.Title),
		line(ask.Field{Ask: "Which company is it?", Example: "Northwind Labs"}, &p.Company),
		line(ask.Field{Ask: "Where is it?", Example: "Hamburg, Germany", Optional: true}, &p.Location),
		{
			Field: func() *ask.Field {
				return &ask.Field{Ask: "Does it still take applications?", Options: []ask.Option{{Value: seenOpen, Label: "Yes, I saw it open"}, {Value: notSure, Label: "I'm not sure"}}}
			},
			Take: func(v []string) error {
				p.SeenOpen = v[0] == seenOpen
				return nil
			},
		},
	}
}

// Text checks an ad that the user or their agent copied, with the fixed rules only.
func (c *Checker) Text(in Pasted) (*Outcome, error) {
	p, err := in.posting(c.now())
	if err != nil {
		return nil, err
	}
	return c.quick(p)
}

func (in Pasted) posting(now time.Time) (*posting.Posting, error) {
	p := &posting.Posting{
		Source:      pastedAdSource,
		Title:       in.Title,
		Company:     in.Company,
		Location:    in.Location,
		Countries:   place.Find(in.Location),
		Remote:      remote.MatchString(in.Location),
		Text:        posting.Tidy(in.Text),
		Status:      posting.Unknown,
		StatusProof: "you gave me the text, so I didn't see the page",
	}
	if len([]rune(p.Text)) < shortestAd {
		return nil, errors.New("this text is too short to be a job ad")
	}
	if in.Link != "" {
		link, err := source.Clean(in.Link)
		if err != nil {
			return nil, err
		}
		p.URL = link
	}
	if p.Title == "" {
		if first, _, _ := strings.Cut(p.Text, "\n"); len([]rune(first)) <= longestTitle {
			p.Title = first
		}
	}
	if in.SeenOpen {
		p.Status, p.StatusProof, p.SeenOn = posting.Open, "seen open on its page today", now.Format(time.DateOnly)
	}
	return p, nil
}

// Assess decides on a posting with the fixed rules, and leaves the tracker alone.
func (c *Checker) Assess(p *posting.Posting) Assessment {
	return assess(p, nil, nil, c.profile, c.now())
}

// Again decides on a tracked job with the profile of today, and changes nothing. It
// returns false when the job was never checked.
func (c *Checker) Again(j *store.Job) (Assessment, bool) {
	old, ok := Stored(j)
	if !ok {
		return Assessment{}, false
	}
	return assess(old.Posting, old.Reading, old.Verdict.Dropped, c.profile, c.now()).readBy(old), true
}

// Keep puts a posting that a search found in the tracker.
func (c *Checker) Keep(p *posting.Posting) (*Outcome, error) { return c.quick(p) }

// Take puts a posting in the tracker with the user's decision on it. A job that they skip
// is there too, so that no search shows it again.
func (c *Checker) Take(p *posting.Posting, status, note string) (*store.Change, error) {
	o, err := c.quick(p)
	if err != nil {
		return nil, err
	}
	st, err := store.Open(c.dir, c.now)
	if err != nil {
		return nil, err
	}
	defer st.Close()
	change, err := st.SetStatus(o.Job.ID, status, note)
	if err != nil {
		return nil, err
	}
	change.New = o.New
	return change, nil
}

// Preview shows a job that isn't in the tracker the way a tracked one is shown.
func (a Assessment) Preview() *Record {
	p := a.Posting
	return &Record{
		Assessment: a, Checked: true, Links: []string{p.URL},
		Job: &store.Job{URL: p.URL, Title: p.Title, Company: p.Company, Location: p.Location, PostedOn: p.PostedOn, Deadline: p.Deadline, Score: a.Score.Total, Verdict: string(a.Verdict.Verdict)},
	}
}

func (c *Checker) Wish() wish.Wish { return wish.Of(c.profile, c.now()) }

func (c *Checker) PreferredAI() profile.AI { return c.profile.AI }

func (c *Checker) Order() order.By { return OrderOf(c.profile.Rules) }

// OrderOf takes a name that nobody knows, typed into the file, for the usual order.
func OrderOf(rules profile.Rules) order.By {
	by, _ := order.Of(rules.Order)
	return by
}

func SortJobs(jobs []*store.Job, by order.By, since string) {
	order.Sort(jobs, by, since, func(j *store.Job) order.Job {
		return order.Job{Verdict: verdict.Level(j.Verdict), Score: j.Score, PostedOn: j.PostedOn}
	})
}

// Tags says by what the user can find this job in a list.
func (a Assessment) Tags(now time.Time) []sift.Tag { return a.sifted().Tags(now) }

// TagsOf also works for an imported job, which only has what the user wrote about it.
func TagsOf(j *store.Job, now time.Time) []sift.Tag {
	job := sift.Job{Countries: place.Find(j.Location), PostedOn: j.PostedOn, Score: j.Score, Checked: j.Verdict != ""}
	if a, ok := Stored(j); ok {
		job = a.sifted()
	}
	job.Source, job.Status = j.Source, j.Status
	return job.Tags(now)
}

func (a Assessment) sifted() sift.Job {
	p := a.Posting
	where, work := p.Countries, p.Workplace
	if where == nil {
		where = place.Find(p.Location)
	}
	if work == "" && p.Remote {
		work = posting.Remote
	}
	return sift.Job{Countries: where, Workplace: string(work), PostedOn: p.PostedOn, Source: p.Source, Score: a.Score.Total, Checked: true, Catch: a.Verdict.Catch != ""}
}

// Read has an agent read a tracked job, then decides again.
func (c *Checker) Read(ctx context.Context, id int64, by *AI) (*Outcome, error) {
	p, err := c.posting(id)
	if err != nil {
		return nil, err
	}
	answer, who, err := by.Ask(ctx, reading.Prompt(p.Text, p.WrittenOn(c.now())), reading.Schema)
	if err != nil {
		return nil, err
	}
	ai, err := reading.Parse(answer)
	if err != nil {
		return nil, fmt.Errorf("%s didn't fill the form, so I kept the quick check: %w", who, err)
	}
	return c.Judge(id, ai, who)
}

func (c *Checker) posting(id int64) (*posting.Posting, error) {
	st, err := store.Open(c.dir, c.now)
	if err != nil {
		return nil, err
	}
	defer st.Close()
	j, err := st.Get(id)
	if err != nil {
		return nil, err
	}
	a, ok := Stored(j)
	if !ok || j.Text == "" {
		return nil, noText(id)
	}
	return a.Posting, nil
}

func noText(id int64) error {
	return fmt.Errorf("job %d has no text to read: check its link first", id)
}

// Judge decides again for a tracked job, with what the AI called by read in its text.
func (c *Checker) Judge(id int64, ai *reading.Reading, by string) (*Outcome, error) {
	st, err := store.Open(c.dir, c.now)
	if err != nil {
		return nil, err
	}
	defer st.Close()
	j, err := st.Get(id)
	if err != nil {
		return nil, err
	}
	old, ok := Stored(j)
	if !ok {
		return nil, noText(id)
	}
	dropped := reading.Check(ai, j.Text, old.Posting.WrittenOn(c.now()))
	a := assess(old.Posting, ai, dropped, c.profile, c.now())
	a.ReadBy, a.ReadOn = by, c.now().Format(time.DateOnly)
	return track(st, a)
}

// Stored returns the last assessment of a tracked job. Imported jobs have none.
func Stored(j *store.Job) (Assessment, bool) {
	var a Assessment
	if err := json.Unmarshal(j.Result, &a); err != nil || a.Posting == nil {
		return Assessment{}, false
	}
	a.Posting.Text = j.Text
	return a, true
}

// Record is everything the tracker knows about one job.
type Record struct {
	Assessment
	Checked     bool // false for imported jobs, which have no Assessment
	Job         *store.Job
	Links       []string
	History     []store.Event
	AppliedHere []*store.Job
}

func ReadRecord(st *store.Store, id int64) (*Record, error) {
	var r Record
	var err error
	if r.Job, err = st.Get(id); err != nil {
		return nil, err
	}
	if r.Links, err = st.Links(id); err != nil {
		return nil, err
	}
	if r.History, err = st.History(id); err != nil {
		return nil, err
	}
	if r.AppliedHere, err = st.Applied(r.Job.Company, id); err != nil {
		return nil, err
	}
	r.Assessment, r.Checked = Stored(r.Job)
	return &r, nil
}

func (c *Checker) quick(p *posting.Posting) (*Outcome, error) {
	st, err := store.Open(c.dir, c.now)
	if err != nil {
		return nil, err
	}
	defer st.Close()
	old, err := earlier(st, p)
	if err != nil {
		return nil, err
	}
	return track(st, assess(p, old.Reading, old.Verdict.Dropped, c.profile, c.now()).readBy(old))
}

// earlier returns the last check of the same text. What an AI read there is still true.
func earlier(st *store.Store, p *posting.Posting) (Assessment, error) {
	j, err := st.Find(p.URL, p.Company, p.Title, p.Location)
	if err != nil || j == nil || j.Text != p.Text {
		return Assessment{}, err
	}
	old, _ := Stored(j)
	return old, nil
}

func (a Assessment) readBy(old Assessment) Assessment {
	if a.Reading != nil {
		a.ReadBy, a.ReadOn = old.ReadBy, old.ReadOn
	}
	return a
}

func assess(p *posting.Posting, ai *reading.Reading, dropped []reading.Dropped, u *profile.Profile, now time.Time) Assessment {
	f := facts.Find(p, now)
	f.Areas = append(terms.OwnAreasIn(p.Title, u.AllAreas()), f.Areas...)
	if p.Deadline == "" {
		p.Deadline = f.Deadline
	}
	if p.Deadline != "" && p.Deadline < now.Format(time.DateOnly) && p.Status != posting.Closed {
		p.Status, p.StatusProof = posting.Closed, "the deadline was "+p.Deadline
	}
	f = ai.Into(f)
	a := Assessment{Posting: p, Reading: ai, Verdict: verdict.Decide(p, f, ai, dropped, u, now)}
	a.Score = score.Of(p, f, a.Verdict, u, now)
	if r, why := score.Resume(f, u); r != nil {
		a.Resume, a.ResumePath, a.ResumeWhy = r.Name, r.Path, why
		if note := outdated(r); note != "" && a.Verdict.Verdict != verdict.Cant {
			a.Verdict.Warnings = append(a.Verdict.Warnings, note)
		}
	}
	return a
}

func outdated(r *profile.Resume) string {
	if r.Path == "" {
		return ""
	}
	switch d, err := document.Date(r.Path); {
	case err != nil:
		return "I can't find your resume at " + r.Path + " any more. Choose the file again in your profile"
	case r.Date != "" && d.Format(time.RFC3339) != r.Date:
		return "Your resume " + r.Name + " changed after I read it. Choose it again in your profile, so that I know what is in it"
	}
	return ""
}

func track(st *store.Store, a Assessment) (*Outcome, error) {
	p := a.Posting
	result, err := a.withoutText()
	if err != nil {
		return nil, err
	}
	o := &Outcome{Assessment: a, Job: &store.Job{
		URL: p.URL, Source: p.Source, Company: p.Company, Title: p.Title, Location: p.Location,
		Verdict: string(a.Verdict.Verdict), Quick: a.Verdict.Quick, Score: a.Score.Total, Resume: a.Resume,
		PostedOn: p.PostedOn, Deadline: p.Deadline, Open: string(p.Status), Text: p.Text, Result: result,
	}}
	if o.New, err = st.Check(o.Job); err != nil {
		return nil, err
	}
	if o.AppliedHere, err = st.Applied(o.Job.Company, o.Job.ID); err != nil {
		return nil, err
	}
	return o, nil
}

func (a Assessment) withoutText() ([]byte, error) {
	p := *a.Posting
	p.Text = ""
	a.Posting = &p
	return json.Marshal(a)
}
