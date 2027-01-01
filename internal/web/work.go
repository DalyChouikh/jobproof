package web

import (
	"context"
	"errors"
	"slices"
	"sync"

	"github.com/DalyChouikh/jobproof/internal/ask"
	"github.com/DalyChouikh/jobproof/internal/sentence"
	"github.com/DalyChouikh/jobproof/internal/source"
)

type State string

const (
	Running State = "running"
	Done    State = "done"
	Failed  State = "failed"
	Stopped State = "stopped"
)

type Kind string

const (
	Searching      Kind = "search"
	Checking       Kind = "check"
	Reading        Kind = "read"
	ReadingResumes Kind = "resumes"
	Trying         Kind = "try"
	Preparing      Kind = "prepare"
)

var kinds = []Kind{Searching, Checking, Reading, ReadingResumes, Trying, Preparing}

const mostFinished = 20

// Work is something that takes a while. It goes on when its window closes.
type Work struct {
	ID      int64  `json:"id"`
	Kind    Kind   `json:"kind"`
	State   State  `json:"state"`
	Problem string `json:"problem,omitzero"`

	Window  string     `json:"window,omitzero"`
	Link    string     `json:"link,omitzero"`
	Job     int64      `json:"job,omitzero"`
	Title   string     `json:"title,omitzero"`
	Sites   []Site     `json:"sites"`
	Make    Making     `json:"make,omitzero"`
	Text    int64      `json:"text,omitzero"`
	By      string     `json:"by,omitzero"`
	Says    string     `json:"says,omitzero"`
	Hint    string     `json:"hint,omitzero"`
	Waits   bool       `json:"waits"`
	Said    string     `json:"said,omitzero"`
	NewSite string     `json:"newSite,omitzero"`
	Trial   *Trial     `json:"trial,omitempty"`
	Next    *ask.Field `json:"next,omitempty"`

	version int64
	stop    context.CancelFunc
	trial   *source.Trial
}

// workshop runs the work and remembers what is new, so that each window can catch up.
type workshop struct {
	ctx     context.Context
	life    *life
	all     sync.WaitGroup
	mu      sync.Mutex
	version int64
	works   []*Work
	data    int64         // the version in which the jobs or the profile changed last
	changed chan struct{} // closed when there is a new version
}

func newWorkshop(ctx context.Context, l *life) *workshop {
	return &workshop{ctx: ctx, life: l, version: 1, changed: make(chan struct{})}
}

// start runs do, which gets a way to change the work while it's running.
func (s *workshop) start(w Work, do func(ctx context.Context, change func(func(*Work))) error) int64 {
	ctx, stop := context.WithCancel(s.ctx)
	w.State, w.stop = Running, stop
	s.add(&w)
	s.life.begin()
	s.all.Go(func() {
		defer s.life.finish()
		defer stop()
		err := do(ctx, func(how func(*Work)) { s.change(&w, how) })
		s.change(&w, func(w *Work) {
			switch {
			case err == nil:
				w.State = Done
			case ctx.Err() != nil && errors.Is(err, context.Canceled):
				w.State = Stopped
			default:
				w.State, w.Problem = Failed, sentence.Of(err.Error())
			}
		})
	})
	return w.ID
}

func (s *workshop) add(w *Work) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.news()
	w.ID, w.version = s.version, s.version
	if len(s.works) >= mostFinished {
		if old := slices.IndexFunc(s.works, func(w *Work) bool { return w.State != Running }); old >= 0 {
			s.works = slices.Delete(s.works, old, old+1)
		}
	}
	s.works = append(s.works, w)
}

func (s *workshop) change(w *Work, how func(*Work)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	how(w)
	s.news()
	w.version = s.version
}

// news wakes every window. The caller holds the lock.
func (s *workshop) news() {
	s.version++
	close(s.changed)
	s.changed = make(chan struct{})
}

func (s *workshop) dataChanged() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.news()
	s.data = s.version
}

// running returns the work of a kind that isn't done, about a job if there is one, or 0.
func (s *workshop) running(k Kind, job int64) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, w := range s.works {
		if w.Kind == k && w.Job == job && w.State == Running {
			return w.ID
		}
	}
	return 0
}

func (s *workshop) get(id int64) *Work {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, w := range s.works {
		if w.ID == id {
			return new(*w)
		}
	}
	return nil
}

func (s *workshop) stop(id int64) {
	if w := s.get(id); w != nil {
		w.stop()
	}
}

// quit waits, because an AI that outlives jobproof costs the user for nothing.
func (s *workshop) quit() {
	s.mu.Lock()
	for _, w := range s.works {
		w.stop()
	}
	s.mu.Unlock()
	s.all.Wait()
}

// Event is what a window hears about.
type Event struct {
	Works   []Work `json:"works"`
	Changed bool   `json:"changed"` // the jobs or the profile aren't what they were
}

func (e Event) empty() bool { return len(e.Works) == 0 && !e.Changed }

// since returns what is new after a version, and a channel that closes at the next news.
// A window that hears for the first time has version 0.
func (s *workshop) since(version int64) (Event, int64, <-chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e := Event{Changed: version > 0 && s.data > version}
	for _, w := range s.works {
		if w.version > version {
			e.Works = append(e.Works, *w)
		}
	}
	return e, s.version, s.changed
}
