package web

import (
	"sync"
	"time"
)

const (
	firstWindow = 10 * time.Minute // as long as the link works
	afterBye    = 5 * time.Second  // a page that is loaded again says bye too
	// A browser short of memory drops a window without a word, and the user may come back.
	afterSilence = 30 * time.Minute
)

// life ends the program when no window is open any more and no work is running.
type life struct {
	end     func()
	mu      sync.Mutex
	windows map[string]bool
	left    map[string]bool // windows that said bye
	works   int
	overdue bool
	timer   *time.Timer
}

func newLife(end func()) *life {
	l := &life{end: end, windows: map[string]bool{}, left: map[string]bool{}}
	l.timer = time.AfterFunc(firstWindow, l.check)
	return l
}

func (l *life) check() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.windows) > 0 {
		return
	}
	if l.overdue = l.works > 0; !l.overdue {
		l.end()
	}
}

func (l *life) arrive(window string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.windows[window] = true
	l.overdue = false
	l.timer.Stop()
}

// bye can come before or after the connection of the window ends.
func (l *life) bye(window string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.windows[window] {
		l.left[window] = true
	} else if len(l.windows) == 0 {
		l.timer.Reset(afterBye)
	}
}

func (l *life) leave(window string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	wait := afterSilence
	if l.left[window] {
		wait = afterBye
	}
	delete(l.windows, window)
	delete(l.left, window)
	if len(l.windows) == 0 {
		l.timer.Reset(wait)
	}
}

func (l *life) begin() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.works++
}

func (l *life) finish() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.works--
	if l.works == 0 && l.overdue {
		l.timer.Reset(afterBye)
	}
}
