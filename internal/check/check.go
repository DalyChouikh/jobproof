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

	"github.com/DalyChouikh/jobproof/internal/facts"
	"github.com/DalyChouikh/jobproof/internal/place"
	"github.com/DalyChouikh/jobproof/internal/posting"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/reading"
	"github.com/DalyChouikh/jobproof/internal/score"
	"github.com/DalyChouikh/jobproof/internal/source"
	"github.com/DalyChouikh/jobproof/internal/store"
	"github.com/DalyChouikh/jobproof/internal/verdict"
)

const (
	dateLayout     = "2006-01-02"
	shortestAd     = 80
	longestTitle   = 120
	pastedAdSource = "pasted text"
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
	Posting   *posting.Posting `json:"posting"`
	Reading   *reading.Reading `json:"reading,omitempty"`
	Verdict   verdict.Result   `json:"verdict"`
	Score     score.Score      `json:"score"`
	Resume    string           `json:"resume,omitempty"`
	ResumeWhy string           `json:"resume_why,omitempty"`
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

func (e *UnreadableError) Error() string { return "I can't read this job: " + e.Reason }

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
		p.Status, p.StatusProof, p.SeenOn = posting.Open, "seen open on its page today", now.Format(dateLayout)
	}
	return p, nil
}

// Judge decides again for a tracked job, with an AI's reading of its text.
func (c *Checker) Judge(id int64, ai *reading.Reading) (*Outcome, error) {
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
		return nil, fmt.Errorf("job %d has no text to read: check its link first", id)
	}
	dropped := reading.Check(ai, j.Text, c.now())
	return track(st, assess(old.Posting, ai, dropped, c.profile, c.now()))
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
	a := assess(p, nil, nil, c.profile, c.now())
	st, err := store.Open(c.dir, c.now)
	if err != nil {
		return nil, err
	}
	defer st.Close()
	return track(st, a)
}

func assess(p *posting.Posting, ai *reading.Reading, dropped []reading.Dropped, u *profile.Profile, now time.Time) Assessment {
	f := facts.Find(p, now)
	if p.Deadline == "" {
		p.Deadline = f.Deadline
	}
	if p.Deadline != "" && p.Deadline < now.Format(dateLayout) && p.Status != posting.Closed {
		p.Status, p.StatusProof = posting.Closed, "the deadline was "+p.Deadline
	}
	a := Assessment{Posting: p, Reading: ai, Verdict: verdict.Decide(p, f, ai, dropped, u, now)}
	a.Score = score.Of(p, f, ai, a.Verdict, u, now)
	a.Resume, a.ResumeWhy = score.Resume(p, f, ai, u)
	return a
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
