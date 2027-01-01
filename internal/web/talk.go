package web

import (
	"context"
	"errors"
	"sync"

	"github.com/DalyChouikh/jobproof/internal/ask"
	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/profile"
)

const mostTalks = 20

type (
	// Talk is a row of questions, asked one by one. It's over when it has no field.
	Talk struct {
		ID    int64      `json:"id"`
		Field *ask.Field `json:"field"`
		First bool       `json:"first"`
		Said  string     `json:"said,omitzero"`
	}
	TalkID struct {
		ID int64 `json:"id"`
	}
	Answer struct {
		ID     int64    `json:"id"`
		Values []string `json:"values"`
	}
)

type openTalk struct {
	questions *ask.Questions
	goodbye   string
}

// talks remembers where the user is in each row of questions.
type talks struct {
	mu   sync.Mutex
	last int64
	open map[int64]*openTalk
}

func (t *talks) begin(goodbye string, questions ...ask.Question) Talk {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.open == nil {
		t.open = map[int64]*openTalk{}
	}
	t.last++
	delete(t.open, t.last-mostTalks)
	t.open[t.last] = &openTalk{ask.InOrder(questions...), goodbye}
	return t.now(t.last)
}

func (t *talks) step(id int64, how func(*ask.Questions) error) (Talk, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	x := t.open[id]
	if x == nil || x.questions.Field() == nil {
		return Talk{}, errors.New("these questions are over: start again")
	}
	if err := how(x.questions); err != nil {
		return Talk{}, err
	}
	return t.now(id), nil
}

// now is called with the lock held.
func (t *talks) now(id int64) Talk {
	x := t.open[id]
	out := Talk{ID: id, Field: x.questions.Field(), First: x.questions.First()}
	if out.Field == nil {
		out.Said = x.goodbye
	}
	return out
}

func (s *server) answer(_ context.Context, in Answer) (Talk, error) {
	return s.talks.step(in.ID, func(q *ask.Questions) error { return q.Take(in.Values) })
}

func (s *server) back(_ context.Context, in TalkID) (Talk, error) {
	return s.talks.step(in.ID, func(q *ask.Questions) error { q.Back(); return nil })
}

func (s *server) askAI(context.Context, None) (Talk, error) {
	p, err := profile.Load(s.env.Dir)
	if err != nil {
		return Talk{}, err
	}
	return s.talks.begin("Saved. You can change it in your profile.", check.AskAI(s.env.Desk.Agents, p.AI, s.env.Desk.SaveAI)...), nil
}
