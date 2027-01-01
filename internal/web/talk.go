package web

import (
	"context"
	"errors"
	"sync"

	"github.com/DalyChouikh/jobproof/internal/ask"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/sentence"
	"github.com/DalyChouikh/jobproof/internal/setup"
)

const mostTalks = 20

type (
	// Talk is a row of questions, asked one by one. It's over when it has no field, and no
	// work that the next one waits for.
	Talk struct {
		ID       int64         `json:"id"`
		Field    *ask.Field    `json:"field"`
		First    bool          `json:"first"`
		Problem  string        `json:"problem,omitzero"`
		Said     string        `json:"said,omitzero"`
		Greeting string        `json:"greeting,omitzero"`
		Stages   []setup.Stage `json:"stages,omitempty"`
		Asked    string        `json:"asked,omitzero"`  // the question of the setup
		AsksAI   bool          `json:"asksAI,omitzero"` // the choice of the AI comes next
		Found    bool          `json:"found"`           // something waits for a yes
		Work     int64         `json:"work,omitzero"`
		Top      *Top          `json:"top,omitempty"`
		Files    *Files        `json:"files,omitempty"`
		Text     int64         `json:"text,omitzero"` // that was written
	}
	TalkID struct {
		ID int64 `json:"id"`
	}
	Answer struct {
		ID     int64    `json:"id"`
		Values []string `json:"values"`
	}
	Typed struct {
		ID    int64  `json:"id"`
		Words string `json:"words"`
	}
	// Matches are the options that fit what was typed, which is New when it's none of them.
	Matches struct {
		Options []ask.Option `json:"options"`
		New     bool         `json:"new"`
	}
)

type questions interface {
	Field() *ask.Field
	First() bool
	Take(values []string) error
	Back() bool
}

type openTalk struct {
	questions
	goodbye func() string
	after   func() // lets every window follow
}

func says(text string) func() string { return func() string { return text } }

// talks remembers where the user is in each row of questions.
type talks struct {
	mu   sync.Mutex
	last int64
	all  map[int64]*openTalk
}

func (t *talks) begin(q questions, goodbye func() string, after func()) Talk {
	t.mu.Lock()
	defer t.mu.Unlock()
	if m, ok := q.(*making); ok {
		m.goOn()
	}
	return t.open(&openTalk{q, goodbye, after})
}

// open is called with the lock held.
func (t *talks) open(x *openTalk) Talk {
	if t.all == nil {
		t.all = map[int64]*openTalk{}
	}
	t.last++
	delete(t.all, t.last-mostTalks)
	t.all[t.last] = x
	return t.now(t.last)
}

// resume goes on where something would be lost otherwise. The questions get a new number,
// so that a window that had them before doesn't answer another one by mistake.
func (t *talks) resume(about preparing, now *profile.Profile) (Talk, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for id, x := range t.all {
		if m, ok := x.questions.(*making); ok && m.about == about && m.waits(now) {
			delete(t.all, id)
			return t.open(x), true
		}
	}
	return Talk{}, false
}

var errOver = errors.New("these questions are over: start again")

// in does something in a talk that isn't over.
func (t *talks) in(id int64, do func(questions) error) (Talk, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	x := t.all[id]
	if x == nil || x.Field() == nil {
		return Talk{}, errOver
	}
	before := saves(x.questions)
	err := do(x.questions)
	out := t.now(id)
	if err != nil {
		out.Problem = sentence.Of(err.Error())
	}
	if out.Field == nil && out.Work == 0 || saves(x.questions) > before {
		x.after()
	}
	return out, nil
}

// saves counts the answers that questions saved on the way.
func saves(q questions) int {
	if i, ok := q.(*setup.Interview); ok {
		return i.Saves()
	}
	return 0
}

// finish takes in what a work made, and then tells about it.
func (t *talks) finish(m *making, take func() error, tell func()) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	err := m.finish(take)
	if err == nil {
		tell()
	}
	return err
}

// now is called with the lock held.
func (t *talks) now(id int64) Talk {
	x := t.all[id]
	out := Talk{ID: id, Field: x.Field()}
	if m, ok := x.questions.(*making); ok {
		m.tell(&out)
	}
	if i, ok := x.questions.(*setup.Interview); ok {
		out.Stages, out.Asked, out.Found = i.Stages(), i.Asked(), i.Found()
		out.AsksAI = out.Field == nil && !out.Found && i.AsksAI()
		if out.Field != nil {
			out.Greeting = i.Greeting()
		}
	}
	if out.Field == nil {
		out.Said = x.goodbye()
		return out
	}
	out.First = x.First()
	return out
}

// talk tells where the questions are after a work.
func (s *server) talk(_ context.Context, in TalkID) (Talk, error) {
	s.talks.mu.Lock()
	defer s.talks.mu.Unlock()
	if s.talks.all[in.ID] == nil {
		return Talk{}, errOver
	}
	return s.talks.now(in.ID), nil
}

func (s *server) answer(_ context.Context, in Answer) (Talk, error) {
	return s.talks.in(in.ID, func(q questions) error { return q.Take(in.Values) })
}

func (s *server) back(_ context.Context, in TalkID) (Talk, error) {
	return s.talks.in(in.ID, func(q questions) error { q.Back(); return nil })
}

func (s *server) matching(_ context.Context, in Typed) (out Matches, err error) {
	_, err = s.talks.in(in.ID, func(q questions) error {
		f := q.Field()
		out = Matches{f.Matching(in.Words), f.Add && !f.Knows(in.Words)}
		return nil
	})
	return out, err
}
