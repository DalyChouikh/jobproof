package web

import (
	"context"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/order"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/search"
	"github.com/DalyChouikh/jobproof/internal/sift"
)

var errGone = errors.New("this job isn't in the results any more: search again")

// Site is one place that a search looks in.
type Site struct {
	Name       string `json:"name"`
	Link       string `json:"link,omitzero"`
	Done       bool   `json:"done"`
	Jobs       int    `json:"jobs"`
	WhySlow    string `json:"whySlow,omitzero"`
	WhyMissing string `json:"whyMissing,omitzero"`
}

func sitesOf(reports []search.Report) []Site {
	out := make([]Site, len(reports))
	for i, r := range reports {
		out[i] = Site{r.Name, r.Home, r.Done, r.Jobs, r.Slow, r.Missing()}
	}
	return out
}

// Found is what the last search found and the user hasn't decided on.
type Found struct {
	Jobs         []Listed     `json:"jobs"`
	AlreadyMine  int          `json:"alreadyMine"`
	Order        order.By     `json:"order"`
	Facets       []sift.Facet `json:"facets"`
	Sites        []Site       `json:"sites"`
	OldestAnswer string       `json:"oldestAnswer"`
}

// finds holds the last results, because deciding on hundreds of jobs takes a while.
// Nobody waits for that to make a change, so forget doesn't take the lock.
type finds struct {
	mu        sync.Mutex
	last      *search.Result
	decided   int64 // what forgotten was when the rules decided on last
	forgotten atomic.Int64
}

// forget lets the rules decide on the jobs again, because the profile isn't what it was.
func (f *finds) forget() { f.forgotten.Add(1) }

// keep returns what takes the results of a search that begins now.
func (f *finds) keep() func(*search.Result) {
	before := f.forgotten.Load()
	return func(r *search.Result) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.last, f.decided = r, before
	}
}

// with opens the last results, also those from before jobproof was started.
func (s *server) with(do func(*search.Result) error) error {
	f := &s.finds
	f.mu.Lock()
	defer f.mu.Unlock()
	if now := f.forgotten.Load(); f.last == nil || f.decided != now {
		x, err := search.New(s.env.Dir, s.env.Reader, s.env.Now)
		if errors.Is(err, profile.ErrNone) { // before the setup
			return nil
		}
		if err != nil {
			return err
		}
		last, err := x.Last()
		if err != nil {
			return err
		}
		f.last, f.decided = last, now
	}
	if f.last == nil {
		return nil
	}
	return do(f.last)
}

func (s *server) lead(link string) (out check.Assessment, err error) {
	err = errGone
	if e := s.with(func(r *search.Result) error {
		if i := slices.IndexFunc(r.Jobs, func(a check.Assessment) bool { return a.Posting.URL == link }); i >= 0 {
			out, err = r.Jobs[i], nil
		}
		return nil
	}); e != nil {
		return out, e
	}
	return out, err
}

func (s *server) find(context.Context, None) (WorkID, error) {
	x, err := search.New(s.env.Dir, s.env.Reader, s.env.Now)
	if err != nil {
		return WorkID{}, err
	}
	if id := s.work.running(Searching, 0); id != 0 {
		return WorkID{id}, nil
	}
	keep := s.finds.keep()
	return WorkID{s.work.start(Work{Kind: Searching}, func(ctx context.Context, change func(func(*Work))) error {
		r, err := x.Run(ctx, func(reports []search.Report) {
			change(func(w *Work) { w.Sites = sitesOf(reports) })
		})
		if err != nil {
			return err
		}
		keep(r)
		return nil
	})}, nil
}

// found is nil when the user never searched for these jobs.
func (s *server) found(context.Context, None) (out *Found, err error) {
	return out, s.with(func(r *search.Result) error {
		now := s.env.Now()
		out = &Found{Jobs: make([]Listed, len(r.Jobs)), AlreadyMine: r.Known, Order: r.Order, Sites: sitesOf(r.Reports), OldestAnswer: r.At.Format(time.RFC3339)}
		for i, a := range r.Jobs {
			out.Jobs[i] = leadLine(a, r.Age(a.Posting, now))
			out.Jobs[i].Tags = a.Tags(now)
		}
		out.Facets = facetsOf(out.Jobs)
		return nil
	})
}

func (s *server) saveOrder(_ context.Context, in Order) (None, error) {
	by, err := order.Of(string(in.Order))
	if err != nil {
		return None{}, err
	}
	if err := s.env.Desk.SaveOrder(by); err != nil {
		return None{}, err
	}
	return None{}, s.with(func(r *search.Result) error {
		r.Sort(by)
		return nil
	})
}
