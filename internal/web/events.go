package web

import (
	"encoding/json"
	"net/http"
	"time"
)

const heartbeat = 20 * time.Second

// events sends one line for each piece of news, for as long as the window is open.
func (s *server) events(w http.ResponseWriter, r *http.Request) {
	window := r.URL.Query().Get("window")
	s.life.arrive(window)
	defer s.life.leave(window)
	w.Header().Set("Content-Type", "application/x-ndjson")
	line, out := json.NewEncoder(w), http.NewResponseController(w)
	beat := time.NewTicker(heartbeat)
	defer beat.Stop()
	for version, first := int64(0), true; ; first = false {
		news, now, changed := s.work.since(version)
		version = now
		if first || !news.empty() {
			if line.Encode(news) != nil || out.Flush() != nil {
				return
			}
		}
		select {
		case <-changed:
		case <-beat.C:
			if line.Encode(Event{}) != nil || out.Flush() != nil {
				return
			}
		case <-r.Context().Done():
			return
		}
	}
}
