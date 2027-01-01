package web

import (
	"testing"
	"testing/synctest"
	"time"
)

func TestStopsWhenNobodyNeedsIt(t *testing.T) {
	for name, x := range map[string]struct {
		do   func(*life)
		want time.Duration
	}{
		"nobody ever came": {func(*life) {}, firstWindow},
		"the window closed": {func(l *life) {
			l.arrive("a")
			l.bye("a")
			l.leave("a")
		}, afterBye},
		"the goodbye came last": {func(l *life) {
			l.arrive("a")
			l.leave("a")
			l.bye("a")
		}, afterBye},
		"the browser dropped the window": {func(l *life) {
			l.arrive("a")
			l.leave("a")
		}, afterSilence},
		"the page was loaded again": {func(l *life) {
			l.arrive("a")
			l.bye("a")
			l.leave("a")
			time.Sleep(afterBye / 2)
			l.arrive("b")
			time.Sleep(time.Hour)
			l.bye("b")
			l.leave("b")
		}, afterBye/2 + time.Hour + afterBye},
		"one of two windows closed": {func(l *life) {
			l.arrive("a")
			l.arrive("b")
			l.bye("a")
			l.leave("a")
			time.Sleep(time.Hour)
			l.bye("b")
			l.leave("b")
		}, time.Hour + afterBye},
		"work was still running": {func(l *life) {
			l.arrive("a")
			l.begin()
			l.bye("a")
			l.leave("a")
			time.Sleep(time.Minute)
			l.finish()
		}, time.Minute + afterBye},
		"work ended before the time was up": {func(l *life) {
			l.arrive("a")
			l.begin()
			l.leave("a")
			time.Sleep(time.Minute)
			l.finish()
		}, afterSilence},
		"a window came back to the work": {func(l *life) {
			l.arrive("a")
			l.begin()
			l.bye("a")
			l.leave("a")
			time.Sleep(time.Minute)
			l.arrive("b")
			l.finish()
			time.Sleep(time.Hour)
			l.bye("b")
			l.leave("b")
		}, time.Minute + time.Hour + afterBye},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				began := time.Now()
				over := make(chan time.Duration, 1)
				l := newLife(func() { over <- time.Since(began) })
				x.do(l)
				if got := <-over; got != x.want {
					t.Errorf("stopped after %s, want %s", got, x.want)
				}
			})
		})
	}
}
