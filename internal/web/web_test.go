package web

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DalyChouikh/jobproof/internal/application"
)

// visitor is a page in a browser.
type visitor struct {
	t    *testing.T
	home string // the address, with the last slash
	code string
	key  string
}

type session struct {
	*visitor
	dir  string
	done chan error
	stop context.CancelFunc
}

func start(t *testing.T, dir string, change func(*Env)) *session {
	t.Helper()
	env := Env{Dir: dir, Version: "1.2.3", Now: time.Now, Desk: &application.Desk{Dir: dir, Now: time.Now}}
	if change != nil {
		change(&env)
	}
	ctx, stop := context.WithCancel(t.Context())
	r := &session{dir: dir, done: make(chan error, 1), stop: stop}
	links := make(chan string, 1)
	go func() { r.done <- Run(ctx, env, func(link string) { links <- link }) }()
	select {
	case link := <-links:
		home, code, _ := strings.Cut(link, "#")
		r.visitor = &visitor{t: t, home: home, code: code}
	case err := <-r.done:
		t.Fatal(err)
	}
	t.Cleanup(stop)
	return r
}

func (v *visitor) ask(name string, in any, change func(*http.Request)) (status int, body string) {
	v.t.Helper()
	b, err := json.Marshal(in)
	if err != nil {
		v.t.Fatal(err)
	}
	q, err := http.NewRequest(http.MethodPost, v.home+"api/"+name, bytes.NewReader(b))
	if err != nil {
		v.t.Fatal(err)
	}
	q.Header.Set(keyHeader, v.key)
	if change != nil {
		change(q)
	}
	a, err := http.DefaultClient.Do(q)
	if err != nil {
		v.t.Fatal(err)
	}
	defer a.Body.Close()
	all, err := io.ReadAll(a.Body)
	if err != nil {
		v.t.Fatal(err)
	}
	return a.StatusCode, string(all)
}

func (v *visitor) enter() {
	v.t.Helper()
	status, body := v.ask("enter", Code{v.code}, nil)
	var k Key
	if err := json.Unmarshal([]byte(body), &k); err != nil || status != http.StatusOK || k.Key == "" {
		v.t.Fatal(status, body, err)
	}
	v.key = k.Key
}

// listen opens the line of events. It ends with the returned function.
func (v *visitor) listen(window string) (next func() Event, hangUp func()) {
	v.t.Helper()
	ctx, cancel := context.WithCancel(v.t.Context())
	q, err := http.NewRequestWithContext(ctx, http.MethodGet, v.home+"api/events?window="+window, nil)
	if err != nil {
		v.t.Fatal(err)
	}
	q.Header.Set(keyHeader, v.key)
	a, err := http.DefaultClient.Do(q)
	if err != nil {
		v.t.Fatal(err)
	}
	if a.StatusCode != http.StatusOK {
		v.t.Fatal(a.Status)
	}
	lines := bufio.NewScanner(a.Body)
	return func() Event {
			v.t.Helper()
			var e Event
			if !lines.Scan() {
				v.t.Fatal("the line of events has ended: ", lines.Err())
			}
			if err := json.Unmarshal(lines.Bytes(), &e); err != nil {
				v.t.Fatal(err)
			}
			return e
		}, func() {
			cancel()
			a.Body.Close()
		}
}

func TestOnlyItsOwnPageGetsIn(t *testing.T) {
	r := start(t, t.TempDir(), nil)
	if status, _ := r.ask("start", None{}, nil); status != http.StatusUnauthorized {
		t.Errorf("without a key: %d", status)
	}
	if status, _ := r.ask("enter", Code{"a guess"}, nil); status != http.StatusUnauthorized {
		t.Errorf("with a guessed code: %d", status)
	}
	r.enter()
	if status, body := r.ask("enter", Code{r.code}, nil); status != http.StatusUnauthorized {
		t.Errorf("a code works once: %d %s", status, body)
	}
	if status, body := r.ask("start", None{}, nil); status != http.StatusOK || !strings.Contains(body, "1.2.3") {
		t.Errorf("with the key: %d %s", status, body)
	}
	for name, change := range map[string]func(*http.Request){
		"a wrong key":                        func(q *http.Request) { q.Header.Set(keyHeader, r.key[1:]+"A") },
		"no key":                             func(q *http.Request) { q.Header.Del(keyHeader) },
		"another website":                    func(q *http.Request) { q.Header.Set("Origin", "https://jobs.example.com") },
		"another server on the computer":     func(q *http.Request) { q.Header.Set("Origin", "http://127.0.0.1:1") },
		"a file":                             func(q *http.Request) { q.Header.Set("Origin", "null") },
		"a name that points at the computer": func(q *http.Request) { q.Host = strings.Replace(q.Host, "127.0.0.1", "rebound.example.com", 1) },
		"an address without its port":        func(q *http.Request) { q.Host = "127.0.0.1" },
	} {
		if status, body := r.ask("start", None{}, change); status != http.StatusForbidden && status != http.StatusUnauthorized || strings.Contains(body, "1.2.3") {
			t.Errorf("%s: %d %s", name, status, body)
		}
	}
	if status, _ := r.ask("start", None{}, func(q *http.Request) { q.Header.Set("Origin", strings.TrimSuffix(r.home, "/")) }); status != http.StatusOK {
		t.Errorf("its own page: %d", status)
	}
}

func TestPageIsShielded(t *testing.T) {
	r := start(t, t.TempDir(), nil)
	a, err := http.Get(r.home)
	if err != nil {
		t.Fatal(err)
	}
	a.Body.Close()
	if a.StatusCode != http.StatusOK || a.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Error(a.Status, a.Header)
	}
	policy := a.Header.Get("Content-Security-Policy")
	for _, part := range []string{"default-src 'none'", "script-src 'self'", "style-src 'self'", "frame-ancestors 'none'"} {
		if !strings.Contains(policy, part) {
			t.Errorf("%q isn't in %q", part, policy)
		}
	}
	if strings.Contains(policy, "unsafe") {
		t.Error(policy)
	}
}

func TestSecondStartOpensAWindowOfTheFirst(t *testing.T) {
	dir := t.TempDir()
	var opened []string
	first := start(t, dir, func(e *Env) { e.Window = func(link string) error { opened = append(opened, link); return nil } })
	if info, err := os.Stat(filepath.Join(dir, runningFile)); err != nil {
		t.Fatal(err)
	} else if p := info.Mode().Perm(); p&0o077 != 0 && os.PathSeparator == '/' {
		t.Errorf("others can read the key: %v", p)
	}
	var link string
	again := Env{Dir: dir, Version: "1.2.3", Now: time.Now}
	if err := Run(t.Context(), again, func(l string) { link = l }); err != nil || !strings.HasPrefix(link, first.home+"#") {
		t.Fatal(link, err)
	}
	if len(opened) != 2 || opened[0] == opened[1] || opened[1] == link {
		t.Errorf("each window needs a code of its own: %v and %s", opened, link)
	}
	again.Version = "1.3.0"
	if err := Run(t.Context(), again, func(string) { t.Error("another version can't be joined") }); err == nil || !strings.Contains(err.Error(), "close its window") {
		t.Error(err)
	}
	first.stop()
	if err := <-first.done; err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(filepath.Join(dir, runningFile)); !os.IsNotExist(err) {
		t.Error("the address must go when the server stops")
	}
}

func TestAStartAfterACrash(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, runningFile), []byte(`{"link":"http://127.0.0.1:1/","key":"old"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	start(t, dir, nil).enter()
}

func TestWorkGoesOnWithoutItsWindow(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	s := newWorkshop(ctx, newLife(func() {}))
	goOn := make(chan struct{})
	id := s.start(Work{}, func(ctx context.Context, change func(func(*Work))) error {
		<-goOn
		return errors.New("the site is closed")
	})
	news, version, _ := s.since(0)
	if len(news.Works) != 1 || news.Works[0].ID != id || news.Works[0].State != Running {
		t.Fatalf("%+v", news)
	}
	if news, _, _ := s.since(version); !news.empty() {
		t.Errorf("nothing is new: %+v", news)
	}
	close(goOn)
	s.all.Wait()
	if news, _, _ := s.since(version); len(news.Works) != 1 || news.Works[0].State != Failed || news.Works[0].Problem != "The site is closed." {
		t.Errorf("%+v", news)
	}

	endless := func(ctx context.Context, _ func(func(*Work))) error {
		<-ctx.Done()
		return ctx.Err()
	}
	s.stop(s.start(Work{}, endless))
	s.all.Wait()
	s.start(Work{}, endless)
	s.quit()
	_, version, _ = s.since(0)
	s.dataChanged()
	news, _, _ = s.since(version)
	if !news.Changed || len(news.Works) != 0 {
		t.Errorf("%+v", news)
	}
	all, _, _ := s.since(0)
	for _, w := range all.Works[1:] {
		if w.State != Stopped || w.Problem != "" {
			t.Errorf("%+v", w)
		}
	}
	for range mostFinished * 2 {
		s.start(Work{}, func(context.Context, func(func(*Work))) error { return nil })
		s.all.Wait()
	}
	if all, _, _ := s.since(0); len(all.Works) != mostFinished {
		t.Errorf("%d works are remembered", len(all.Works))
	}
}

func TestEventsReachTheWindow(t *testing.T) {
	r := start(t, t.TempDir(), nil)
	r.enter()
	next, hangUp := r.listen("one")
	defer hangUp()
	if e := next(); !e.empty() {
		t.Errorf("%+v", e)
	}
	get[Said](r.visitor, "turnPlace", PlaceTurn{PlaceName{"EURES"}, false})
	if e := next(); !e.Changed {
		t.Errorf("the first change is lost: %+v", e)
	}
}
