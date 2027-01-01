package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/posting"
)

type Imported struct {
	Added, Skipped int
	Problems       []string
}

type hubJob struct {
	ID         string   `json:"id"`
	Company    string   `json:"company"`
	Role       string   `json:"role"`
	Status     string   `json:"status"`
	URL        string   `json:"url"`
	OtherLinks []string `json:"otherLinks"`
	Location   string   `json:"location"`
	CVTrack    string   `json:"cvTrack"`
	Source     string   `json:"source"`
	Notes      string   `json:"notes"`
	Why        string   `json:"why"`
	AppliedOn  string   `json:"appliedOn"`
	Deadline   string   `json:"deadline"`
	PostedOn   string   `json:"postedOn"`
	CreatedAt  string   `json:"createdAt"`
	Text       string   `json:"postingText"`
	Verified   string   `json:"verifiedStatus"`
	VerifiedAt string   `json:"verifiedAt"`
	Score      float64  `json:"score"`
	Breakdown  struct {
		Skills, Track, Start, Language, Location float64
	} `json:"breakdown"`
	History []struct { // newest first
		At   string `json:"at"`
		From string `json:"from"`
		To   string `json:"to"`
		Note string `json:"note"`
	} `json:"history"`
}

// Import brings in jobs from a Career hub backup or a jobproof export. Running it
// twice adds nothing twice.
func (s *Store) Import(b []byte, clean func(string) (string, error)) (Imported, error) {
	var file struct {
		Jobs []json.RawMessage `json:"jobs"`
	}
	if err := json.Unmarshal(b, &file); err != nil {
		return Imported{}, fmt.Errorf("this isn't a JSON backup: %w", err)
	}
	if len(file.Jobs) == 0 {
		return Imported{}, errors.New("this file has no jobs in it")
	}
	var out Imported
	tx, err := s.db.Begin()
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	// Compare only with what was there before: two jobs in one file are two jobs.
	var last int64
	if err := tx.QueryRow("SELECT coalesce(max(id), 0) FROM jobs").Scan(&last); err != nil {
		return out, err
	}
	for i, raw := range file.Jobs {
		var h hubJob
		var own Job
		_ = json.Unmarshal(raw, &own)
		fromHub := own.Title == ""
		if err := json.Unmarshal(raw, &h); err != nil && fromHub {
			out.Problems = append(out.Problems, fmt.Sprintf("job %d can't be read", i+1))
			continue
		}
		j := own
		if fromHub {
			if b := h.Breakdown; h.Score == 0 { // the hub computes it from the parts
				h.Score = b.Skills*40 + b.Track*20 + b.Start*15 + b.Language*15 + b.Location*10
			}
			j = Job{URL: h.URL, Source: h.Source, Company: h.Company, Title: h.Role, Location: h.Location, Status: h.Status, Resume: h.CVTrack, Score: int(h.Score),
				PostedOn: h.PostedOn, Deadline: h.Deadline, Notes: h.Notes, AppliedOn: h.AppliedOn, AddedOn: cut(h.CreatedAt), Text: h.Text, CheckedOn: cut(h.VerifiedAt), Open: map[string]string{"Live": "open", "Closed": "closed", "Unverified": "unknown"}[h.Verified]}
		}
		if j.Company == "" && j.Title == "" {
			out.Problems = append(out.Problems, fmt.Sprintf("job %d has no company and no title", i+1))
			continue
		}
		if st, err := Status(j.Status); err == nil {
			j.Status = st
		} else {
			out.Problems = append(out.Problems, fmt.Sprintf("%s, %s: unknown status %q, set to \"To apply\"", j.Company, j.Title, j.Status))
			j.Status = "To apply"
		}
		if j.AddedOn == "" {
			j.AddedOn = s.today()
		}
		links := append([]string{j.URL}, h.OtherLinks...)
		var good []string
		for _, l := range links {
			if c, err := clean(l); l != "" && err == nil {
				good = append(good, c)
			}
		}
		j.URL = ""
		if len(good) > 0 {
			j.URL = good[0]
		}
		outside := h.ID
		if outside == "" || !fromHub {
			outside = posting.JobKey(j.Company, j.Title) + "|" + j.URL + "|" + j.AppliedOn
		}
		var n int
		if err := tx.QueryRow("SELECT count(*) FROM jobs WHERE outside_id = ? AND id <= ?", outside, last).Scan(&n); err != nil {
			return out, err
		}
		if n == 0 && j.URL != "" {
			if err := tx.QueryRow("SELECT count(*) FROM links WHERE url = ? AND job <= ?", j.URL, last).Scan(&n); err != nil {
				return out, err
			}
		}
		if k := posting.JobKey(j.Company, j.Title); n == 0 && !fromHub && j.URL == "" && k != "" {
			if err := tx.QueryRow("SELECT count(*) FROM jobs WHERE same = ? AND url = '' AND applied_on = ? AND id <= ?", k, j.AppliedOn, last).Scan(&n); err != nil {
				return out, err
			}
		}
		if n > 0 {
			out.Skipped++
			continue
		}
		id, err := insert(tx, &j, outside)
		if err != nil {
			return out, err
		}
		for _, l := range good {
			if _, err := tx.Exec("INSERT OR IGNORE INTO links(url, job) VALUES(?,?)", l, id); err != nil {
				return out, err
			}
		}
		if err := s.oldHistory(tx, id, own, h); err != nil {
			return out, err
		}
		for _, t := range own.Texts {
			if err := insertText(tx, id, &t); err != nil {
				return out, err
			}
		}
		if _, err := s.event(tx, id, "imported", j.Status); err != nil {
			return out, err
		}
		out.Added++
	}
	return out, tx.Commit()
}

func (s *Store) oldHistory(tx *sql.Tx, id int64, own Job, h hubJob) error {
	list := own.History
	if own.Title == "" {
		list = nil
		for i := len(h.History) - 1; i >= 0; i-- {
			e := h.History[i]
			x := Event{At: e.At, What: "status", Detail: e.To}
			if e.From == e.To {
				x.What, x.Detail = "note", ""
			} else if e.From != "" {
				x.Detail = e.From + " → " + e.To
			}
			if e.Note != "" {
				x.Detail = strings.TrimPrefix(x.Detail+": "+e.Note, ": ")
			}
			list = append(list, x)
		}
	}
	for _, e := range list {
		if e.At == "" || e.Detail == "" {
			continue
		}
		if _, err := tx.Exec("INSERT INTO history(job, at, what, detail) VALUES(?,?,?,?)", id, e.At, e.What, e.Detail); err != nil {
			return err
		}
	}
	return nil
}

func cut(s string) string {
	if len(s) >= 10 {
		return s[:10]
	}
	return s
}
