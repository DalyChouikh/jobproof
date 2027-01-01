// Package web serves jobproof as a page on the user's own computer, for people who don't
// work in a terminal.
package web

import (
	"bytes"
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/DalyChouikh/jobproof/internal/application"
	"github.com/DalyChouikh/jobproof/internal/source"
)

const (
	onlyThisComputer = "127.0.0.1:0"
	slowestHeader    = 10 * time.Second
	lastWords        = 2 * time.Second
)

//go:embed all:page
var built embed.FS

// Env is what the page needs from outside.
type Env struct {
	Dir     string
	Version string
	Now     func() time.Time
	Reader  *source.Reader
	Desk    *application.Desk
	Show    func(link string) error // opens a link or a file for the user; nil when it can't
	Window  func(link string) error // opens the page; nil leaves it to the user
}

type server struct {
	env  Env
	door *door
	life *life
	work *workshop
	link string // without a code nobody gets in

	finds  finds
	undos  undos
	talks  talks
	turn   turn
	writes sync.Mutex // what the user tells is saved one after another
	texts  sync.Mutex // and so is what they write
	copied []string   // the files that came from a page

	dropped source.Site // can be taken back
}

// Run serves the page until nobody needs it any more, or ctx ends. It tells the link that
// opens it.
func Run(ctx context.Context, env Env, tell func(link string)) error {
	if link, err := joinRunning(ctx, env); err != nil || link != "" {
		if link != "" {
			tell(link)
		}
		return err
	}
	l, err := net.Listen("tcp4", onlyThisComputer)
	if err != nil {
		return err
	}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	s := newServer(ctx, env, l.Addr().String(), stop)
	forget, err := s.remember()
	if err != nil {
		l.Close()
		return err
	}
	defer forget()
	h := &http.Server{
		Handler: s.handler(), ReadHeaderTimeout: slowestHeader,
		BaseContext: func(net.Listener) context.Context { return ctx },
	}
	served := make(chan error, 1)
	go func() { served <- h.Serve(l) }()
	tell(s.open())
	select {
	case err = <-served:
	case <-ctx.Done():
		soon, cancel := context.WithTimeout(context.WithoutCancel(ctx), lastWords)
		defer cancel()
		err = h.Shutdown(soon)
	}
	s.work.quit()
	if errors.Is(err, context.DeadlineExceeded) {
		return h.Close()
	}
	return err
}

func newServer(ctx context.Context, env Env, address string, stop func()) *server {
	s := &server{env: env, door: newDoor(address, env.Now), life: newLife(stop), link: "http://" + address + "/", turn: make(turn, 1)}
	s.work = newWorkshop(ctx, s.life)
	return s
}

// open shows the page in a window, and returns a link for when that doesn't work.
func (s *server) open() string {
	if s.env.Window != nil {
		_ = s.env.Window(s.link + "#" + s.door.code())
	}
	return s.link + "#" + s.door.code()
}

func (s *server) handler() http.Handler {
	page, err := fs.Sub(built, "page")
	if err != nil {
		panic(err) // the folder is part of the program
	}
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(page))
	mux.HandleFunc("GET /{$}", s.front)
	for _, m := range s.methods() {
		serve := http.Handler(m.serve)
		if !m.open {
			serve = s.door.guard(serve)
		}
		mux.Handle("POST /api/"+m.name, serve)
	}
	mux.Handle("POST /api/file", s.door.guard(http.HandlerFunc(s.takeFile)))
	mux.Handle("GET /api/events", s.door.guard(http.HandlerFunc(s.events)))
	return s.door.address(shielded(mux))
}

// front sends the page with the chosen colours in it, or a dark page would begin with a white flash.
func (s *server) front(w http.ResponseWriter, _ *http.Request) {
	b, err := built.ReadFile("page/index.html")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if theme := s.look().Theme; theme != System {
		b = bytes.Replace(b, []byte("<html "), fmt.Appendf(nil, `<html data-theme="%s" `, theme), 1)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(b)
}

// shielded keeps the page to what came with the program, whatever an ad has in it.
func shielded(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}
