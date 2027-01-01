package web

import (
	"crypto/rand"
	"crypto/subtle"
	"net"
	"net/http"
	"sync"
	"time"
)

const (
	keyHeader = "Jobproof-Key"
	codeLasts = 10 * time.Minute
)

// door lets in only a page that jobproof opened itself, because every website in the same
// browser and every program on the computer can reach the address too.
type door struct {
	hosts [2]string
	key   string
	now   func() time.Time
	mu    sync.Mutex
	codes map[string]time.Time
}

func newDoor(address string, now func() time.Time) *door {
	_, port, _ := net.SplitHostPort(address)
	return &door{hosts: [2]string{address, "localhost:" + port}, key: rand.Text(), now: now, codes: map[string]time.Time{}}
}

// code opens the door once. It's part of a link, and links end up in the browser's history.
func (d *door) code() string {
	c := rand.Text()
	d.mu.Lock()
	defer d.mu.Unlock()
	d.codes[c] = d.now().Add(codeLasts)
	return c
}

// enter changes a code for the key.
func (d *door) enter(code string) (key string, ok bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	until, ok := d.codes[code]
	delete(d.codes, code)
	if !ok || d.now().After(until) {
		return "", false
	}
	return d.key, true
}

// address refuses a name that a website pointed at this computer.
func (d *door) address(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if r.Host != d.hosts[0] && r.Host != d.hosts[1] || origin != "" && origin != "http://"+r.Host {
			http.Error(w, "jobproof answers only its own page", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (d *door) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get(keyHeader)), []byte(d.key)) != 1 {
			refuse(w, http.StatusUnauthorized, errClosed)
			return
		}
		next.ServeHTTP(w, r)
	})
}
