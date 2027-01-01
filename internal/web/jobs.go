package web

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/facts"
	"github.com/DalyChouikh/jobproof/internal/order"
	"github.com/DalyChouikh/jobproof/internal/posting"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/reading"
	"github.com/DalyChouikh/jobproof/internal/score"
	"github.com/DalyChouikh/jobproof/internal/search"
	"github.com/DalyChouikh/jobproof/internal/sentence"
	"github.com/DalyChouikh/jobproof/internal/sift"
	"github.com/DalyChouikh/jobproof/internal/store"
	"github.com/DalyChouikh/jobproof/internal/verdict"
	"github.com/DalyChouikh/jobproof/internal/when"
)

// Status is one of store.Statuses.
type Status string

type (
	Listed struct {
		ID       int64         `json:"id,omitzero"`
		Link     string        `json:"link"`
		Title    string        `json:"title"`
		Company  string        `json:"company"`
		Location string        `json:"location"`
		Source   string        `json:"source,omitzero"`
		Age      string        `json:"age,omitzero"`
		Verdict  verdict.Level `json:"verdict,omitzero"`
		Score    int           `json:"score"`
		Reason   *verdict.Row  `json:"reason,omitempty"`
		Catch    string        `json:"catch,omitzero"`
		Status   Status        `json:"status,omitzero"`
		Tags     []sift.Tag    `json:"tags"`
	}
	Mine struct {
		Jobs   []Listed     `json:"jobs"`
		Order  order.By     `json:"order"`
		Facets []sift.Facet `json:"facets"`
	}
	Order struct {
		Order order.By `json:"order"`
	}
)

func leadLine(a check.Assessment, age string) Listed {
	p := a.Posting
	return Listed{Link: p.URL, Title: p.Title, Company: p.Company, Location: p.Location, Source: p.Source, Age: age, Verdict: a.Verdict.Verdict, Score: a.Score.Total, Reason: reasonOf(a.Verdict), Catch: sentence.Of(a.Verdict.Catch)}
}

func facetsOf(jobs []Listed) []sift.Facet {
	tags := make([][]sift.Tag, len(jobs))
	for i, j := range jobs {
		tags[i] = j.Tags
	}
	return sift.Facets(tags)
}

// reasonOf returns what stands in the way, or else the first sentence that proves something.
func reasonOf(r verdict.Result) *verdict.Row {
	i := slices.IndexFunc(r.Rows, func(x verdict.Row) bool {
		return x.Level == r.Verdict && (r.Verdict != verdict.Can || x.Quote != "")
	})
	if i < 0 {
		return nil
	}
	return new(readable(r.Rows[i]))
}

func readable(r verdict.Row) verdict.Row {
	r.Why = sentence.Of(when.InWords(r.Why))
	return r
}

func (s *server) jobs(context.Context, None) (Mine, error) {
	p, err := profile.Load(s.env.Dir)
	if errors.Is(err, profile.ErrNone) {
		p, err = &profile.Profile{Rules: profile.DefaultRules()}, nil
	}
	if err != nil {
		return Mine{}, err
	}
	var all []*store.Job
	if err := s.tracker(func(st *store.Store) (err error) {
		all, err = st.List(store.Filter{})
		return err
	}); err != nil {
		return Mine{}, err
	}
	now := s.env.Now()
	out := Mine{Jobs: make([]Listed, len(all)), Order: check.OrderOf(p.Rules)}
	check.SortJobs(all, out.Order, p.Rules.Since(now))
	for i, j := range all {
		out.Jobs[i] = Listed{ID: j.ID, Link: j.URL, Title: j.Title, Company: j.Company, Location: j.Location, Source: j.Source, Age: when.Age(j.PostedOn, now), Verdict: verdict.Level(j.Verdict), Score: j.Score, Status: Status(j.Status), Tags: check.TagsOf(j, now)}
	}
	out.Facets = facetsOf(out.Jobs)
	return out, nil
}

func (s *server) tracker(do func(*store.Store) error) error {
	st, err := store.Open(s.env.Dir, s.env.Now)
	if err != nil {
		return err
	}
	defer st.Close()
	return do(st)
}

type (
	Job struct {
		Listed
		Checked      bool              `json:"checked"`
		Closed       bool              `json:"closed"`
		HowChecked   string            `json:"howChecked"`
		AIHelps      bool              `json:"aiHelps"`
		Rows         []verdict.Row     `json:"rows"`
		Pay          *verdict.Row      `json:"pay,omitempty"`
		Warnings     []string          `json:"warnings"`
		Unproven     []reading.Dropped `json:"unproven"`
		GoodToKnow   []facts.Extra     `json:"goodToKnow"`
		Questions    []string          `json:"questions"`
		ResumeToSend *Resume           `json:"resumeToSend,omitempty"`
		ScoreParts   []score.Part      `json:"scoreParts"`
		ScoreNotes   []string          `json:"scoreNotes"`
		Ad           []check.Line      `json:"ad"`
		Days         []Dated           `json:"days"`
		Links        []string          `json:"links"`
		Notes        string            `json:"notes,omitzero"`
		History      []Dated           `json:"history"`
	}
	Resume struct {
		Name string `json:"name"`
		Why  string `json:"why,omitzero"`
		Path string `json:"path,omitzero"`
	}
	Dated struct {
		What   string `json:"what"`
		Detail string `json:"detail,omitzero"`
		Day    string `json:"day"`
	}
	JobID struct {
		ID int64 `json:"id"`
	}
)

func (s *server) job(_ context.Context, in JobID) (out Job, err error) {
	return out, s.tracker(func(st *store.Store) error {
		r, err := check.ReadRecord(st, in.ID)
		if err != nil {
			return err
		}
		out = viewOf(r, when.Age(r.Job.PostedOn, s.env.Now()))
		out.ID, out.Status, out.Source = r.Job.ID, Status(r.Job.Status), r.Job.Source
		return nil
	})
}

// openLead shows a job that a search found, also after the user saved it.
func (s *server) openLead(ctx context.Context, in Link) (Job, error) {
	a, err := s.lead(in.Link)
	if errors.Is(err, errGone) {
		var saved *store.Job
		err = s.tracker(func(st *store.Store) (e error) { saved, e = st.Find(in.Link, "", "", ""); return e })
		if saved != nil {
			return s.job(ctx, JobID{saved.ID})
		}
		err = cmp.Or(err, errGone)
	}
	if err != nil {
		return Job{}, err
	}
	line := leadLine(a, "")
	out := viewOf(a.Preview(), when.Age(a.Posting.PostedOn, s.env.Now()))
	out.Source = line.Source
	return out, nil
}

func viewOf(r *check.Record, age string) Job {
	j := r.Job
	out := Job{
		Listed:  Listed{Link: j.URL, Title: j.Title, Company: j.Company, Location: j.Location, Age: age, Verdict: verdict.Level(j.Verdict), Score: j.Score},
		Checked: r.Checked, Links: r.Links, Notes: when.InWords(j.Notes), Days: daysOf(j),
	}
	for _, e := range r.History {
		out.History = append(out.History, Dated{sentence.Capital(e.What), sentence.Capital(when.InWords(spelled.Replace(e.Detail))), when.InWords(e.Day())})
	}
	if !r.Checked {
		return out
	}
	v := r.Verdict
	out.Reason, out.Closed, out.HowChecked, out.AIHelps = reasonOf(v), r.Posting.Status == posting.Closed, r.How(), r.NeedsReading()
	for _, x := range v.Rows {
		out.Rows = append(out.Rows, readable(x))
	}
	if p := v.Pay; p != nil {
		out.Pay = &verdict.Row{Check: "Pay", Why: p.String(), Quote: p.Quote}
	}
	for _, x := range v.Warnings {
		out.Warnings = append(out.Warnings, sentence.Of(when.InWords(x)))
	}
	for _, x := range r.AppliedHere {
		out.Warnings = append(out.Warnings, fmt.Sprintf("You already applied to %s: %s (%s).", x.Company, x.Title, strings.ToLower(x.Status)))
	}
	out.Unproven, out.GoodToKnow = v.Dropped, v.GoodToKnow
	for _, n := range v.Notes {
		out.Questions = append(out.Questions, n.Question)
	}
	if r.Resume != "" && v.Verdict != verdict.Cant {
		out.ResumeToSend = &Resume{r.Resume, sentence.Of(r.ResumeWhy), r.ResumePath}
	}
	for _, x := range r.Score.Parts {
		x.Why = sentence.Of(x.Why)
		out.ScoreParts = append(out.ScoreParts, x)
	}
	out.ScoreNotes, out.Ad = r.Score.Lines(), r.Ad()
	return out
}

var spelled = strings.NewReplacer("cant_apply", "can't apply", "_", " ")

func daysOf(j *store.Job) []Dated {
	var out []Dated
	for _, d := range []Dated{{What: "Posted", Day: j.PostedOn}, {What: "Deadline", Day: j.Deadline}, {What: "Checked", Day: j.CheckedOn}, {What: "Applied", Day: j.AppliedOn}} {
		if d.Day != "" {
			d.Day = when.InWords(d.Day)
			out = append(out, d)
		}
	}
	return out
}

const undoable = 20 // decisions

// undos remembers what the user decided, for as long as jobproof runs.
type undos struct {
	mu    sync.Mutex
	last  int64
	saved map[int64][]*store.Change
}

func (u *undos) add(changes []*store.Change) int64 {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.saved == nil {
		u.saved = map[int64][]*store.Change{}
	}
	u.last++
	u.saved[u.last] = changes
	delete(u.saved, u.last-undoable)
	return u.last
}

func (u *undos) take(id int64) []*store.Change {
	u.mu.Lock()
	defer u.mu.Unlock()
	defer delete(u.saved, id)
	return u.saved[id]
}

type (
	Picked struct {
		IDs   []int64  `json:"ids"`
		Links []string `json:"links"`
	}
	Decision struct {
		Picked
		Status Status `json:"status"`
		Window string `json:"window"`
	}
	NewNote struct {
		IDs  []int64 `json:"ids"`
		Text string  `json:"text"`
	}
	Decided struct {
		Undo int64   `json:"undo"`
		IDs  []int64 `json:"ids"`
	}
	UndoID struct {
		Undo int64 `json:"undo"`
	}
)

// decide gives jobs a status. A job that a search found comes into the list with it.
func (s *server) decide(_ context.Context, in Decision) (Decided, error) {
	status, err := store.Status(string(in.Status))
	if err != nil {
		return Decided{}, err
	}
	var changes []*store.Change
	var kept *check.Assessment
	undo := func() {
		_ = s.tracker(func(st *store.Store) error { return takeBack(st, changes) })
	}
	if len(in.Links) > 0 {
		c, err := s.checker()
		if err != nil {
			return Decided{}, err
		}
		for _, link := range in.Links {
			a, err := s.lead(link)
			if err != nil {
				undo()
				return Decided{}, err
			}
			change, err := c.Take(a.Posting, status, "")
			if err != nil {
				undo()
				return Decided{}, err
			}
			changes, kept = append(changes, change), &a
		}
	}
	mine, err := s.changeEach(in.IDs, func(st *store.Store, id int64) (*store.Change, error) { return st.SetStatus(id, status, "") })
	if err != nil {
		undo()
		return Decided{}, err
	}
	changes = append(changes, mine...)
	s.leaveOut(in.Links)
	out := s.decided(changes)
	if len(in.Links) == 1 && status == store.ToApply {
		s.readIfAlways(*kept, changes[0].Job, in.Window)
	}
	return out, nil
}

func (s *server) addNote(_ context.Context, in NewNote) (Decided, error) {
	text := strings.TrimSpace(in.Text)
	if text == "" {
		return Decided{}, errors.New("the note is empty")
	}
	changes, err := s.changeEach(in.IDs, func(st *store.Store, id int64) (*store.Change, error) { return st.AddNote(id, text) })
	if err != nil {
		return Decided{}, err
	}
	return s.decided(changes), nil
}

// changeEach changes all of these jobs or none.
func (s *server) changeEach(ids []int64, change func(*store.Store, int64) (*store.Change, error)) (changes []*store.Change, err error) {
	err = s.tracker(func(st *store.Store) error {
		for _, id := range ids {
			c, err := change(st, id)
			if err != nil {
				return errors.Join(err, takeBack(st, changes))
			}
			changes = append(changes, c)
		}
		return nil
	})
	return changes, err
}

func (s *server) decided(changes []*store.Change) Decided {
	s.work.dataChanged()
	out := Decided{Undo: s.undos.add(changes)}
	for _, c := range changes {
		out.IDs = append(out.IDs, c.Job.ID)
	}
	return out
}

func (s *server) undo(_ context.Context, in UndoID) (None, error) {
	changes := s.undos.take(in.Undo)
	if changes == nil {
		return None{}, errors.New("this can't be taken back any more")
	}
	err := s.tracker(func(st *store.Store) error { return takeBack(st, changes) })
	s.changed()
	return None{}, err
}

func takeBack(st *store.Store, changes []*store.Change) error {
	var first error
	for _, c := range slices.Backward(changes) {
		if err := st.Undo(c); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// leaveOut takes jobs out of the results that the user decided on.
func (s *server) leaveOut(links []string) {
	if len(links) == 0 {
		return
	}
	_ = s.with(func(r *search.Result) error {
		before := len(r.Jobs)
		r.Jobs = slices.DeleteFunc(r.Jobs, func(a check.Assessment) bool { return slices.Contains(links, a.Posting.URL) })
		r.Known += before - len(r.Jobs)
		return nil
	})
}

// visit opens a page in the browser that the user normally uses, which can be another one
// than the one that shows jobproof.
func (s *server) visit(_ context.Context, in Link) (None, error) {
	if s.env.Show == nil || !strings.HasPrefix(in.Link, "https://") && !strings.HasPrefix(in.Link, "http://") {
		return None{}, errors.New("I can't open this link")
	}
	return None{}, s.env.Show(in.Link)
}
