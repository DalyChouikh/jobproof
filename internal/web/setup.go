package web

import (
	"context"
	"errors"
	"io"
	"net/http"

	"github.com/DalyChouikh/jobproof/internal/application"
	"github.com/DalyChouikh/jobproof/internal/ask"
	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/document"
	"github.com/DalyChouikh/jobproof/internal/sentence"
	"github.com/DalyChouikh/jobproof/internal/setup"
)

type (
	// Findings are what the user's files say, and what they can do with it.
	Findings struct {
		Lines  []FoundLine `json:"lines"`
		Choice *ask.Field  `json:"choice"`
		Later  string      `json:"later"` // what happens when the user decides later
	}
	// FoundLine is one thing that the files say.
	FoundLine struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Text    string `json:"text"`
		Missing bool   `json:"missing"` // the text says what to ask
	}
	Choice struct {
		Choice string `json:"choice"`
	}
	Profile struct {
		Sections []application.Section `json:"sections"`
		Folder   string                `json:"folder"`
	}
	Again struct {
		Again bool   `json:"again"` // asks everything once more
		After string `json:"after"` // the question that was the last one
	}
	ToldID struct {
		ID string `json:"id"`
	}
	Path struct {
		Path string `json:"path"`
	}
)

func (s *server) session() (*setup.Session, error) { return setup.Open(s.env.Dir, s.env.Now()) }

// changed follows everything that can give a job another verdict.
func (s *server) changed() {
	s.finds.forget()
	s.work.dataChanged()
}

// interview asks what isn't answered yet, or everything once more.
func (s *server) interview(_ context.Context, in Again) (Talk, error) {
	session, err := s.session()
	if err != nil {
		return Talk{}, err
	}
	begin := session.Interview
	if in.Again {
		begin = func() (*setup.Interview, error) { return session.Review(in.After) }
	}
	i, err := begin()
	if err != nil {
		return Talk{}, err
	}
	return s.talks.begin(i, func() string {
		if i.Found() {
			return ""
		}
		return sentence.Of(setup.Limits(session.Profile()))
	}, s.changed), nil
}

func (s *server) findings(context.Context, None) (Findings, error) {
	session, err := s.session()
	if err != nil {
		return Findings{}, err
	}
	out := Findings{Later: session.Postponed(), Choice: session.AskFound(len(s.env.Desk.Readers(session.Profile())) > 0)}
	for _, w := range session.Waiting() {
		line := FoundLine{w.ID, setup.NameOf(w.ID), w.Sentence, w.Missing != ""}
		if line.Missing {
			line.Text = sentence.Of(w.Missing)
		}
		out.Lines = append(out.Lines, line)
	}
	return out, nil
}

// unread takes a while, because it reads the files again.
func (s *server) unread(context.Context, None) ([]string, error) {
	session, err := s.session()
	if err != nil {
		return nil, err
	}
	return session.Unread(), nil
}

func (s *server) settle(_ context.Context, in Choice) (Said, error) {
	session, err := s.session()
	if err != nil {
		return Said{}, err
	}
	said, err := session.Settle(in.Choice)
	if err != nil {
		return Said{}, err
	}
	s.changed()
	return Said{said}, nil
}

func (s *server) readAgain(context.Context, None) (Talk, error) {
	session, err := s.session()
	if err != nil {
		return Talk{}, err
	}
	news := ""
	return s.talks.begin(ask.InOrder(session.AskToReadAgain(func(s string) { news = s })), func() string { return news }, s.changed), nil
}

func (s *server) askToRead(_ context.Context, in Window) (Talk, error) {
	session, err := s.session()
	if err != nil {
		return Talk{}, err
	}
	read := func(by check.AI) { s.readResumes(by, in.Window) }
	return s.talks.begin(ask.InOrder(s.env.Desk.AskToRead(session.Profile(), read)...), says(""), s.changed), nil
}

func (s *server) readResumes(by check.AI, window string) {
	if s.work.running(ReadingResumes, 0) != 0 {
		return
	}
	s.work.start(Work{Kind: ReadingResumes, By: by.Label(), Window: window, Waits: true}, func(ctx context.Context, change func(func(*Work))) error {
		if err := s.turn.take(ctx); err != nil {
			return err
		}
		defer s.turn.leave()
		change(func(w *Work) { w.Waits = false })
		session, err := s.session()
		if err != nil {
			return err
		}
		second, err := session.ReadWith(ctx, by)
		if err != nil {
			return err
		}
		s.writes.Lock()
		defer s.writes.Unlock()
		if err := session.Take(second); err != nil {
			return err
		}
		change(func(w *Work) { w.Said = second.News() })
		s.changed()
		return nil
	})
}

func (s *server) told(context.Context, None) (Profile, error) {
	session, err := s.session()
	if err != nil {
		return Profile{}, err
	}
	told, err := s.env.Desk.Told(session)
	return Profile{told, session.Dir()}, err
}

func (s *server) change(_ context.Context, in ToldID) (Talk, error) {
	session, err := s.session()
	if err != nil {
		return Talk{}, err
	}
	more, err := s.env.Desk.AskAgain(in.ID, session.Profile())
	if err != nil {
		return Talk{}, err
	}
	if more != nil {
		return s.talks.begin(ask.InOrder(more...), says("Saved."), s.changed), nil
	}
	i, err := session.Change(in.ID)
	if err != nil {
		return Talk{}, err
	}
	return s.talks.begin(i, says("Saved."), s.changed), nil
}

func (s *server) folderAt(_ context.Context, in Path) (document.Folder, error) {
	return document.FolderAt(in.Path), nil
}

const largestFile = 20 << 20

// takeFile keeps a copy of a file that the user picked on the page.
func (s *server) takeFile(w http.ResponseWriter, r *http.Request) {
	content, err := io.ReadAll(http.MaxBytesReader(w, r.Body, largestFile))
	if err != nil {
		refuse(w, http.StatusRequestEntityTooLarge, errors.New("this file is larger than 20 MB, so it's probably not a resume"))
		return
	}
	s.writes.Lock()
	defer s.writes.Unlock()
	path, err := s.env.Desk.KeepCopy(r.URL.Query().Get("name"), content, s.copied)
	if err != nil {
		refuse(w, http.StatusUnprocessableEntity, err)
		return
	}
	s.copied = append(s.copied, path)
	answer(w, http.StatusOK, Path{path})
}
