// Package search looks for jobs that fit the user, and decides on each one the way a
// check does, without putting it in the tracker.
package search

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"time"

	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/order"
	"github.com/DalyChouikh/jobproof/internal/posting"
	"github.com/DalyChouikh/jobproof/internal/source"
	"github.com/DalyChouikh/jobproof/internal/store"
	"github.com/DalyChouikh/jobproof/internal/when"
	"github.com/DalyChouikh/jobproof/internal/wish"
)

const (
	savedAnswers = "search.json"
	freshFor     = time.Hour // the job sites ask for no more than one search an hour
	longestWait  = 90 * time.Second
)

type Search struct {
	dir     string
	reader  *source.Reader
	now     func() time.Time
	checker *check.Checker
	wish    wish.Wish
	key     string // the wish as text: an answer to another wish is of no use
	order   order.By
}

// New fails with profile.ErrNone when the user hasn't done the setup.
func New(dir string, reader *source.Reader, now func() time.Time) (*Search, error) {
	c, err := check.New(dir, reader, now)
	if err != nil {
		return nil, err
	}
	w := c.Wish()
	key, err := json.Marshal(w)
	if err != nil {
		return nil, err
	}
	return &Search{dir, reader, now, c, w, string(key), c.Order()}, nil
}

func (s *Search) Wish() wish.Wish { return s.wish }

// Report is how one job site did.
type Report struct {
	Name    string
	Home    string
	Slow    string // why it takes long
	Done    bool
	Jobs    int
	Unread  int
	Problem string
}

// Missing says why a site may have more jobs than it gave.
func (r Report) Missing() string {
	if r.Problem == "" && r.Unread > 0 {
		return fmt.Sprintf("%d more could fit, too many to read at once", r.Unread)
	}
	return r.Problem
}

type Result struct {
	Jobs    []check.Assessment
	Order   order.By
	Since   string // jobs from before this day are old
	Reports []Report
	Known   int // jobs left out because they are in the tracker
	Closed  int
	At      time.Time // of the oldest answer
}

type answer struct {
	source.Haul
	Board string    `json:"board"`
	Wish  string    `json:"wish"`
	At    time.Time `json:"at"`
}

// Run asks every job site at once. It tells each time that one of them is done.
func (s *Search) Run(ctx context.Context, tell func([]Report)) (*Result, error) {
	st, err := store.Open(s.dir, s.now)
	if err != nil {
		return nil, err
	}
	defer st.Close()
	links, err := st.AllLinks()
	if err != nil {
		return nil, err
	}
	sources, err := LoadSources(s.dir)
	if err != nil {
		return nil, err
	}
	boards := slices.DeleteFunc(s.reader.Boards(s.wish, links, sources.Sites), func(b source.Board) bool { return !sources.On(b.Name) })
	answers, reports, err := s.ask(ctx, boards, tell)
	if err != nil {
		return nil, err
	}
	out := &Result{Reports: reports, At: s.now(), Since: s.wish.Since}
	var found []*posting.Posting
	for _, a := range answers {
		found = append(found, a.Jobs...)
		if a.At.Before(out.At) {
			out.At = a.At
		}
	}
	var unknown []*posting.Posting
	for _, p := range withoutDoubles(found) {
		switch j, err := st.Find(p.URL, p.Company, p.Title, p.Location); {
		case err != nil:
			return nil, err
		case j != nil:
			out.Known++
		default:
			unknown = append(unknown, p)
		}
	}
	for _, a := range s.assess(unknown) {
		if a.Posting.Status == posting.Closed {
			out.Closed++
		} else {
			out.Jobs = append(out.Jobs, a)
		}
	}
	out.Sort(s.order)
	return out, nil
}

func (r *Result) Sort(by order.By) {
	r.Order = by
	order.Sort(r.Jobs, by, r.Since, func(a check.Assessment) order.Job {
		return order.Job{Verdict: a.Verdict.Verdict, Score: a.Score.Total, PostedOn: a.Posting.PostedOn}
	})
}

// Age also says that an old job is still open, because a search leaves out the others.
func (r *Result) Age(p *posting.Posting, now time.Time) string {
	age := when.Age(p.PostedOn, now)
	if age != "" && p.PostedOn < r.Since {
		age += ", still open"
	}
	return age
}

// assess uses every processor, because one ad can take a tenth of a second.
func (s *Search) assess(jobs []*posting.Posting) []check.Assessment {
	out := make([]check.Assessment, len(jobs))
	next := make(chan int)
	var all sync.WaitGroup
	for range runtime.NumCPU() {
		all.Go(func() {
			for i := range next {
				out[i] = s.checker.Assess(jobs[i])
			}
		})
	}
	for i := range jobs {
		next <- i
	}
	close(next)
	all.Wait()
	return out
}

func (s *Search) ask(ctx context.Context, boards []source.Board, tell func([]Report)) ([]answer, []Report, error) {
	saved := s.load()
	answers, reports := make([]answer, len(boards)), make([]Report, len(boards))
	done := make(chan int)
	for i, b := range boards {
		reports[i] = Report{Name: b.Name, Home: b.Home, Slow: b.Slow}
		go func() {
			defer func() { done <- i }()
			if a, ok := s.fresh(saved, b); ok {
				answers[i] = a
				return
			}
			limited, cancel := context.WithTimeout(ctx, longestWait)
			defer cancel()
			answers[i] = answer{b.Find(limited), b.Name, s.key + b.Asks, s.now()}
		}()
	}
	tell(slices.Clone(reports))
	for range boards {
		i := <-done
		a := answers[i]
		reports[i].Done, reports[i].Jobs, reports[i].Unread, reports[i].Problem = true, len(a.Jobs), a.Unread, a.Problem
		tell(slices.Clone(reports))
	}
	if ctx.Err() != nil {
		return nil, nil, ctx.Err()
	}
	asked := func(a answer) bool {
		return slices.ContainsFunc(boards, func(b source.Board) bool { return b.Name == a.Board })
	}
	return answers, reports, s.save(append(slices.Clone(answers), slices.DeleteFunc(saved, asked)...))
}

func (s *Search) fresh(saved []answer, b source.Board) (answer, bool) {
	for _, a := range saved {
		if a.Board == b.Name && a.Problem == "" && a.Wish == s.key+b.Asks && s.now().Sub(a.At) < freshFor {
			return a, true
		}
	}
	return answer{}, false
}

func (s *Search) load() []answer {
	var out []answer
	if b, err := os.ReadFile(filepath.Join(s.dir, savedAnswers)); err == nil && json.Unmarshal(b, &out) != nil {
		return nil
	}
	return out
}

func (s *Search) save(answers []answer) error {
	b, err := json.Marshal(answers)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(s.dir, savedAnswers), b, 0o600)
}

// withoutDoubles keeps the first of the same job on several sites, unless only a later
// one is sure that it's open. One site can have two jobs with the same title.
func withoutDoubles(all []*posting.Posting) []*posting.Posting {
	var out []*posting.Posting
	places := map[string][]int{}
	for _, p := range all {
		key := cmp.Or(posting.JobKey(p.Company, p.Title), p.URL)
		at := slices.IndexFunc(places[key], func(i int) bool {
			return out[i].URL == p.URL || out[i].Source != p.Source && !posting.DifferentCities(out[i].Location, p.Location)
		})
		switch {
		case at < 0:
			places[key] = append(places[key], len(out))
			out = append(out, p)
		case p.Status == posting.Open && out[places[key][at]].Status != posting.Open:
			out[places[key][at]] = p
		}
	}
	return out
}
