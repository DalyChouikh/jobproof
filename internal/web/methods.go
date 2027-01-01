package web

import (
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"reflect"

	"github.com/DalyChouikh/jobproof/internal/sentence"
)

const largestInput = 16 << 20

var (
	errClosed = errors.New("this page is no longer connected: close it, and start jobproof again")
	errOther  = errors.New("another version of jobproof is still open: close its window first")
)

// method is something that the page can ask for. Its types are also the types of the page.
type method struct {
	name    string
	open    bool // works without the key
	in, out reflect.Type
	serve   http.HandlerFunc
}

func on[In, Out any](name string, do func(context.Context, In) (Out, error)) method {
	return method{name: name, in: reflect.TypeFor[In](), out: reflect.TypeFor[Out](), serve: func(w http.ResponseWriter, r *http.Request) {
		var in In
		if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, largestInput), &in); err != nil {
			refuse(w, http.StatusBadRequest, errors.New("the page sent something that I can't read"))
			return
		}
		out, err := do(r.Context(), in)
		switch {
		case errors.Is(err, errClosed):
			refuse(w, http.StatusUnauthorized, err)
		case err != nil:
			refuse(w, http.StatusUnprocessableEntity, err)
		default:
			answer(w, http.StatusOK, out)
		}
	}}
}

// Problem is the answer when something didn't work.
type Problem struct {
	Error string `json:"error"`
}

func refuse(w http.ResponseWriter, status int, err error) {
	answer(w, status, Problem{sentence.Of(err.Error())})
}

func answer(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.MarshalWrite(w, v)
}

type (
	None struct{}

	Code struct {
		Code string `json:"code"`
	}
	Key struct {
		Key string `json:"key"`
	}
	Window struct {
		Window string `json:"window"`
	}
	WorkID struct {
		ID int64 `json:"id"`
	}
	Program struct {
		Version string `json:"version"`
	}
	Link struct {
		Link string `json:"link"`
	}
)

func (s *server) methods() []method {
	enter := on("enter", s.enter)
	enter.open = true
	return []method{
		enter,
		on("join", s.join),
		on("bye", s.bye),
		on("start", s.start),
		on("stop", s.stop),
		on("saveLook", s.saveLook),
		on("find", s.find),
		on("found", s.found),
		on("lead", s.openLead),
		on("jobs", s.jobs),
		on("job", s.job),
		on("saveOrder", s.saveOrder),
		on("decide", s.decide),
		on("addNote", s.addNote),
		on("undo", s.undo),
		on("visit", s.visit),
		on("check", s.check),
		on("details", s.details),
		on("checkText", s.checkText),
		on("read", s.read),
		on("askAI", s.askAI),
		on("answer", s.answer),
		on("back", s.back),
		on("trySite", s.trySite),
		on("addSite", s.addSite),
		on("neverAsk", s.neverAsk),
	}
}

func (s *server) enter(_ context.Context, in Code) (Key, error) {
	key, ok := s.door.enter(in.Code)
	if !ok {
		return Key{}, errClosed
	}
	return Key{key}, nil
}

func (s *server) bye(_ context.Context, in Window) (None, error) {
	s.life.bye(in.Window)
	return None{}, nil
}

// join opens one more window for a jobproof that was started while this one runs.
func (s *server) join(_ context.Context, in Program) (Link, error) {
	if in.Version != s.env.Version {
		return Link{}, errOther
	}
	return Link{s.open()}, nil
}

func (s *server) stop(_ context.Context, in WorkID) (None, error) {
	s.work.stop(in.ID)
	return None{}, nil
}
