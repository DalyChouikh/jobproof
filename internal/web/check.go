package web

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/ask"
	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/search"
	"github.com/DalyChouikh/jobproof/internal/sentence"
	"github.com/DalyChouikh/jobproof/internal/source"
	"github.com/DalyChouikh/jobproof/internal/store"
)

var errOtherQuestions = errors.New("the page sent answers to other questions")

type (
	// Visit is a link to read, and the window that waits for the answer.
	Visit struct {
		Link
		Window string `json:"window"`
	}
	JobRef struct {
		ID     int64  `json:"id,omitzero"`
		Link   string `json:"link,omitzero"`
		Window string `json:"window"`
	}
	Pasted struct {
		Link string `json:"link,omitzero"`
		Text string `json:"text"`
	}
	PastedJob struct {
		Pasted
		Answers [][]string `json:"answers"`
		Window  string     `json:"window"`
	}
)

func (s *server) checker() (*check.Checker, error) {
	return check.New(s.env.Dir, s.env.Reader, s.env.Now)
}

func (s *server) check(_ context.Context, in Visit) (WorkID, error) {
	c, err := s.checker()
	if err != nil {
		return WorkID{}, err
	}
	link := strings.TrimSpace(in.Link.Link)
	return WorkID{s.work.start(Work{Kind: Checking, Link: link, Window: in.Window}, func(ctx context.Context, change func(func(*Work))) error {
		o, err := c.Link(ctx, link)
		if err != nil {
			why, ways := check.WaysOn(err, s.newSite(link) != "", s.env.Show != nil)
			if ways == nil {
				return err
			}
			change(func(w *Work) { w.Next = ways })
			return errors.New(why)
		}
		s.checked(o, in.Window)
		change(func(w *Work) { w.Job, w.Title, w.NewSite = o.Job.ID, o.Job.Title, s.newSite(o.Job.URL) })
		return nil
	})}, nil
}

// checked follows every check, whatever it was that the user gave.
func (s *server) checked(o *check.Outcome, window string) {
	s.leaveOut([]string{o.Job.URL})
	s.work.jobsChanged()
	s.readIfAlways(o.Assessment, o.Job, window)
}

func (s *server) newSite(link string) string {
	clean, err := source.Clean(link)
	if err != nil {
		return ""
	}
	places, err := search.LoadSources(s.env.Dir)
	if err != nil {
		return ""
	}
	return places.NewSite(clean)
}

// details asks what the text of an ad alone doesn't tell for sure.
func (s *server) details(_ context.Context, in Pasted) ([]ask.Field, error) {
	p := check.Pasted{Link: in.Link, Text: in.Text}
	var out []ask.Field
	for _, q := range p.Details() {
		out = append(out, *q.Field())
	}
	return out, nil
}

func (s *server) checkText(_ context.Context, in PastedJob) (JobID, error) {
	c, err := s.checker()
	if err != nil {
		return JobID{}, err
	}
	p := check.Pasted{Link: in.Link, Text: in.Text}
	questions := ask.InOrder(p.Details()...)
	for _, values := range in.Answers {
		f := questions.Field()
		if f == nil {
			return JobID{}, errOtherQuestions
		}
		if err := questions.Take(values); err != nil {
			return JobID{}, fmt.Errorf("%s %s", f.Ask, sentence.Of(err.Error()))
		}
	}
	if questions.Field() != nil {
		return JobID{}, errOtherQuestions
	}
	o, err := c.Text(p)
	if err != nil {
		return JobID{}, err
	}
	s.checked(o, in.Window)
	return JobID{o.Job.ID}, nil
}

// read has an AI read a job in full. A job that a search found is saved first, because the
// answer is kept with it.
func (s *server) read(_ context.Context, in JobRef) (WorkID, error) {
	p, err := profile.Load(s.env.Dir)
	if err != nil {
		return WorkID{}, err
	}
	if p.AI.Use == "" {
		return WorkID{}, errors.New("choose first which AI reads the jobs")
	}
	var job *store.Job
	if in.ID == 0 {
		job, err = s.keep(in.Link)
	} else {
		err = s.tracker(func(st *store.Store) (e error) { job, e = st.Get(in.ID); return e })
	}
	if err != nil {
		return WorkID{}, err
	}
	return WorkID{s.startReading(job, p.AI, in.Window)}, nil
}

func (s *server) keep(link string) (*store.Job, error) {
	a, err := s.lead(link)
	if err != nil {
		return nil, err
	}
	c, err := s.checker()
	if err != nil {
		return nil, err
	}
	o, err := c.Keep(a.Posting)
	if err != nil {
		return nil, err
	}
	s.leaveOut([]string{link})
	s.work.jobsChanged()
	return o.Job, nil
}

func (s *server) readIfAlways(a check.Assessment, job *store.Job, window string) {
	if p, err := profile.Load(s.env.Dir); err == nil && p.AI.Always && p.AI.Use != "" && a.NeedsReading() {
		s.startReading(job, p.AI, window)
	}
}

// startReading also tells by its work that the AI isn't there, because after a check
// nobody waits for an answer.
func (s *server) startReading(job *store.Job, ai profile.AI, window string) int64 {
	if id := s.work.running(Reading, job.ID); id != 0 {
		return id
	}
	w := Work{Kind: Reading, Link: job.URL, Job: job.ID, Title: job.Title, Window: window, Waits: true}
	by, missing := check.Choose(s.env.Desk.Agents, ai.Use, ai.Models)
	if missing == nil {
		w.By = by.Label()
	}
	return s.work.start(w, func(ctx context.Context, change func(func(*Work))) error {
		if missing != nil {
			return missing
		}
		if err := s.turn.take(ctx); err != nil {
			return err
		}
		defer s.turn.leave()
		change(func(w *Work) { w.Waits = false })
		c, err := s.checker()
		if err == nil {
			_, err = c.Read(ctx, job.ID, by)
		}
		if err == nil {
			s.work.jobsChanged()
		}
		return err
	})
}

// turn lets one AI work at a time, because each one is a large program on the user's computer.
type turn chan struct{}

func (t turn) take(ctx context.Context) error {
	select {
	case t <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (t turn) leave() { <-t }
