package web

import (
	"context"
	"errors"
	"sync"

	"github.com/DalyChouikh/jobproof/internal/ask"
	"github.com/DalyChouikh/jobproof/internal/sentence"
	"github.com/DalyChouikh/jobproof/internal/setup"
)

const mostTalks = 20

type (
	// Talk is a row of questions, asked one by one. It's over when it has no field.
	Talk struct {
		ID         int64      `json:"id"`
		Field      *ask.Field `json:"field"`
		First      bool       `json:"first"`
		Problem    string     `json:"problem,omitzero"`
		Said       string     `json:"said,omitzero"`
		Greeting   string     `json:"greeting,omitzero"`
		Understood string     `json:"understood,omitzero"`
		At         int        `json:"at,omitzero"`
		Of         int        `json:"of,omitzero"`
		Found      bool       `json:"found"` // something waits for a yes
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
}

func says(text string) func() string { return func() string { return text } }

// talks remembers where the user is in each row of questions.
type talks struct {
	mu   sync.Mutex
	last int64
	open map[int64]*openTalk
}

func (t *talks) begin(q questions, goodbye func() string) Talk {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.open == nil {
		t.open = map[int64]*openTalk{}
	}
	t.last++
	delete(t.open, t.last-mostTalks)
	t.open[t.last] = &openTalk{q, goodbye}
	return t.now(t.last)
}

// in does something in a talk that isn't over.
func (t *talks) in(id int64, do func(questions) error) (Talk, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	x := t.open[id]
	if x == nil || x.Field() == nil {
		return Talk{}, errors.New("these questions are over: start again")
	}
	err := do(x.questions)
	out := t.now(id)
	if err != nil {
		out.Problem = sentence.Of(err.Error())
	}
	return out, nil
}

// now is called with the lock held.
func (t *talks) now(id int64) Talk {
	x := t.open[id]
	out := Talk{ID: id, Field: x.Field()}
	i, asksAll := x.questions.(*setup.Interview)
	if out.Field == nil {
		out.Said, out.Found = x.goodbye(), asksAll && i.Found()
		return out
	}
	out.First = x.First()
	if asksAll {
		out.Greeting, out.Understood = i.Greeting(), i.Understood()
		out.At, out.Of = i.Step()
	}
	return out
}

// answer lets every window follow when the last one may have changed the profile.
func (s *server) answer(_ context.Context, in Answer) (Talk, error) {
	out, err := s.talks.in(in.ID, func(q questions) error { return q.Take(in.Values) })
	if err == nil && out.Field == nil {
		s.changed()
	}
	return out, err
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
