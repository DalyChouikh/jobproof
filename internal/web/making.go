package web

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"

	"github.com/DalyChouikh/jobproof/internal/application"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/sentence"
	"github.com/DalyChouikh/jobproof/internal/writing"
)

// Making is what the user prepares for a job: the resume, a text of some kind, or the files
// of a letter.
type Making string

const (
	TheResume Making = "resume"
	TheFiles  Making = "files"
)

func makings() []Making {
	out := []Making{TheResume, TheFiles}
	for _, k := range writing.Kinds {
		out = append(out, Making(k))
	}
	return out
}

type (
	TextID struct {
		Job  int64 `json:"job"`
		Text int64 `json:"text"`
	}
	Wanted struct {
		TextID        // the text to start from, or 0
		Make   Making `json:"make"`
		Window string `json:"window"`
	}
	// Top is a headline and a summary that wait for a yes.
	Top struct {
		Headline string            `json:"headline"`
		Summary  string            `json:"summary"`
		By       string            `json:"by,omitzero"`
		Found    []writing.Finding `json:"found"`
	}
	Files struct {
		Title   string        `json:"title"`
		About   string        `json:"about"`
		Names   []string      `json:"names"`
		Folder  string        `json:"folder"`
		Remarks []string      `json:"remarks"`
		Tips    []writing.Tip `json:"tips"`
	}
)

// preparing says which questions belong together, so that the user finds them again.
type preparing struct {
	TextID
	make Making
}

// making is a flow that waits for the user, and whose work goes on when nobody looks at it.
type making struct {
	*application.Flow
	about   preparing
	knows   *profile.Profile // what it asks from
	visit   func(path string) error
	begin   func(*application.Task) (work int64)
	work    int64
	problem string // of the last work
	unseen  bool   // the work is done, and no window knows it yet
}

func (m *making) Take(values []string) error {
	m.problem = ""
	if path := m.Opens(values); path != "" && m.visit != nil {
		return m.visit(path)
	}
	err := m.Flow.Take(values)
	m.goOn()
	return err
}

func (m *making) Back() bool {
	m.problem = ""
	return m.Flow.Back()
}

func (m *making) goOn() {
	if t := m.Task(); t != nil {
		m.work = m.begin(t)
	}
}

// waits is true when something would be lost if the questions began again. Answers that
// belong to an older profile aren't worth much any more.
func (m *making) waits(now *profile.Profile) bool {
	if m.Field() == nil {
		return m.work != 0
	}
	return m.unseen || m.Top != nil || !m.First() && reflect.DeepEqual(m.knows, now)
}

func (m *making) finish(take func() error) error {
	err := take()
	m.work, m.unseen = 0, true
	if err != nil && !errors.Is(err, context.Canceled) {
		m.problem = sentence.Of(err.Error())
	}
	m.goOn()
	return err
}

func (m *making) tell(out *Talk) {
	out.Work = m.work
	if m.work != 0 {
		return
	}
	m.unseen = false
	if out.Problem == "" {
		out.Problem = m.problem
	}
	if t := m.Top; t != nil {
		out.Top = &Top{By: t.Piece.By, Found: t.Found}
		out.Top.Headline, out.Top.Summary = writing.Top(t.Piece.Text)
	}
	if f := m.Files; f != nil {
		out.Files = &Files{Title: f.Title, About: f.About, Names: []string{filepath.Base(f.Word)}, Folder: filepath.Dir(f.Word), Remarks: f.Remarks(), Tips: f.Tips}
		if f.PDF != "" {
			out.Files.Names = append(out.Files.Names, filepath.Base(f.PDF))
		}
	}
	if m.Written != nil {
		out.Text = m.Written.ID
	}
}

// news is for a user who did something else meanwhile.
func (m *making) news(job string) string {
	job = "“" + job + "”"
	switch {
	case m.Written != nil:
		return "The first draft for " + job + " is ready."
	case m.Top != nil:
		return "The headline and the summary for " + job + " are ready to look at."
	case m.Files != nil:
		return "The files for " + job + " are ready."
	}
	return "I have a question about the files for " + job + "."
}

// prepare asks what only the user knows, and makes what they want with it.
func (s *server) prepare(_ context.Context, in Wanted) (Talk, error) {
	c, err := s.env.Desk.Open(in.Job)
	if err != nil {
		return Talk{}, err
	}
	about := preparing{in.TextID, in.Make}
	if t, ok := s.talks.resume(about, c.Profile); ok {
		return t, nil
	}
	order := writing.Order{Kind: writing.Kind(in.Make)}
	var from *application.Piece
	if in.Text != 0 {
		if from, err = pieceIn(c, in.Text); err != nil {
			return Talk{}, err
		}
		order = from.Order
	}
	m := &making{about: about, knows: c.Profile, visit: s.env.Show}
	opens := s.env.Show != nil
	switch {
	case in.Make == TheResume:
		m.Flow = s.env.Desk.Tailor(c, opens)
	case in.Make == TheFiles && from != nil:
		m.Flow = s.env.Desk.File(c, from, opens)
	default:
		if order.Kind, err = writing.KindOf(string(order.Kind)); err != nil {
			return Talk{}, err
		}
		m.Flow = s.env.Desk.Compose(c, order)
	}
	m.begin = func(t *application.Task) int64 {
		return s.startMaking(m, t, Work{Kind: Preparing, Job: in.Job, Title: c.Job.Title, Make: in.Make, Text: in.Text, Window: in.Window})
	}
	return s.talks.begin(m, func() string { return m.Said }, s.work.dataChanged), nil
}

func (s *server) startMaking(m *making, t *application.Task, w Work) int64 {
	w.By, w.Says, w.Hint, w.Waits = t.By, t.Says, t.Hint, t.By != ""
	return s.work.start(w, func(ctx context.Context, change func(func(*Work))) error {
		if t.By == "" {
			s.writes.Lock()
			defer s.writes.Unlock()
		} else if s.turn.take(ctx) == nil {
			defer s.turn.leave()
			change(func(w *Work) { w.Waits = false })
		}
		take := t.Do(ctx)
		err := s.talks.finish(m, take, func() {
			change(func(w *Work) {
				if w.Said = m.news(w.Title); m.Written != nil {
					w.Text = m.Written.ID
				}
			})
		})
		s.work.dataChanged()
		return err
	})
}

// prepareLead saves a job that a search found, because what is made belongs to a saved job.
func (s *server) prepareLead(_ context.Context, in Link) (JobID, error) {
	job, err := s.keep(in.Link)
	if err != nil {
		return JobID{}, err
	}
	return JobID{job.ID}, nil
}
