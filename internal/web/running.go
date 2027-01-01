package web

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

const (
	runningFile    = "web.json"
	longestJoining = 3 * time.Second
)

// running is how a second jobproof finds the one that is open already.
type running struct {
	Link string `json:"link"`
	Key  string `json:"key"`
}

func (s *server) remember() (forget func(), err error) {
	path := filepath.Join(s.env.Dir, runningFile)
	b, err := json.Marshal(running{s.link, s.door.key})
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(s.env.Dir, 0o700); err != nil {
		return nil, err
	}
	// Without the old file first, its looser rights would stay.
	_ = os.Remove(path)
	if err := os.WriteFile(path, b, 0o600); err != nil {
		return nil, err
	}
	return func() {
		if now, err := os.ReadFile(path); err == nil && bytes.Equal(now, b) {
			_ = os.Remove(path)
		}
	}, nil
}

// joinRunning returns no link when no jobproof is open, also when one ended without a word.
func joinRunning(ctx context.Context, env Env) (link string, err error) {
	var r running
	b, err := os.ReadFile(filepath.Join(env.Dir, runningFile))
	if err != nil || json.Unmarshal(b, &r) != nil {
		return "", nil
	}
	ctx, cancel := context.WithTimeout(ctx, longestJoining)
	defer cancel()
	body, err := json.Marshal(Program{env.Version})
	if err != nil {
		return "", err
	}
	q, err := http.NewRequestWithContext(ctx, http.MethodPost, r.Link+"api/join", bytes.NewReader(body))
	if err != nil {
		return "", nil
	}
	q.Header.Set(keyHeader, r.Key)
	direct := http.Client{Transport: &http.Transport{DisableKeepAlives: true}}
	a, err := direct.Do(q)
	if err != nil {
		return "", nil
	}
	defer a.Body.Close()
	switch a.StatusCode {
	case http.StatusOK:
		var l Link
		err = json.NewDecoder(a.Body).Decode(&l)
		return l.Link, err
	case http.StatusUnprocessableEntity:
		var p Problem
		if err := json.NewDecoder(a.Body).Decode(&p); err != nil {
			return "", err
		}
		return "", errors.New(p.Error)
	}
	return "", nil
}
