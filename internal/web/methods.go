package web

import (
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"reflect"
	"sync"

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

// inTurn is for what writes the profile or a text, because each write replaces the whole of it.
func inTurn[In, Out any](turn *sync.Mutex, do func(context.Context, In) (Out, error)) func(context.Context, In) (Out, error) {
	return func(ctx context.Context, in In) (Out, error) {
		turn.Lock()
		defer turn.Unlock()
		return do(ctx, in)
	}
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
		on("saveOrder", inTurn(&s.writes, s.saveOrder)),
		on("decide", s.decide),
		on("addNote", s.addNote),
		on("undo", s.undo),
		on("visit", s.visit),
		on("check", s.check),
		on("details", s.details),
		on("checkText", s.checkText),
		on("read", s.read),
		on("answer", inTurn(&s.writes, s.answer)),
		on("back", s.back),
		on("talk", s.talk),
		on("matching", s.matching),
		on("interview", s.interview),
		on("findings", s.findings),
		on("unread", s.unread),
		on("settle", inTurn(&s.writes, s.settle)),
		on("readAgain", s.readAgain),
		on("askToRead", s.askToRead),
		on("told", s.told),
		on("programs", s.programs),
		on("chooseAI", inTurn(&s.writes, s.chooseAI)),
		on("tryAI", s.tryAI),
		on("change", s.change),
		on("folderAt", s.folderAt),
		on("places", s.places),
		on("turnPlace", inTurn(&s.writes, s.turnPlace)),
		on("dropPlace", inTurn(&s.writes, s.dropPlace)),
		on("keepPlace", inTurn(&s.writes, s.keepPlace)),
		on("trySite", s.trySite),
		on("addSite", inTurn(&s.writes, s.addSite)),
		on("neverAsk", inTurn(&s.writes, s.neverAsk)),
		on("needs", s.needs),
		on("prepare", s.prepare),
		on("prepareLead", s.prepareLead),
		on("text", s.text),
		on("saveText", inTurn(&s.texts, s.saveText)),
		on("confirmWords", inTurn(&s.texts, s.confirmWords)),
		on("askToRemove", s.askToRemove),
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
