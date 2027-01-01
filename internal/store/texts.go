package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Text is something the user wrote for a job, such as a cover letter.
type Text struct {
	ID       int64           `json:"id"`
	Kind     string          `json:"kind"`
	About    string          `json:"about,omitempty"` // the question it answers
	Subject  string          `json:"subject,omitempty"`
	Text     string          `json:"text"`
	MadeWith json.RawMessage `json:"made_with,omitempty"` // what the user gave for it
	SavedAt  string          `json:"saved_at"`
}

const textColumns = "id, kind, about, subject, text, made_with, saved_at"

func scanText(row interface{ Scan(...any) error }, more ...any) (Text, error) {
	var t Text
	var with string
	err := row.Scan(append([]any{&t.ID, &t.Kind, &t.About, &t.Subject, &t.Text, &with, &t.SavedAt}, more...)...)
	if with != "" {
		t.MadeWith = json.RawMessage(with)
	}
	return t, err
}

func (s *Store) Texts(job int64) ([]Text, error) {
	rows, err := s.db.Query("SELECT "+textColumns+" FROM texts WHERE job = ? ORDER BY id", job)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Text
	for rows.Next() {
		t, err := scanText(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// TextsByCompany holds what the user wrote for every other job.
func (s *Store) TextsByCompany(except int64) (map[string][]string, error) {
	rows, err := s.db.Query("SELECT j.company, coalesce(t.text, '') FROM jobs j LEFT JOIN texts t ON t.job = j.id WHERE j.id <> ? AND j.company <> ''", except)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var company, text string
		if err := rows.Scan(&company, &text); err != nil {
			return nil, err
		}
		if out[company] = append(out[company], text); text == "" {
			out[company] = out[company][:len(out[company])-1]
		}
	}
	return out, rows.Err()
}

// SaveText adds a text to a job, or replaces the one with the same number. The history
// gets its name once.
func (s *Store) SaveText(job int64, t *Text, name string) error {
	if _, err := s.Get(job); err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	t.SavedAt = s.now().Format(time.RFC3339)
	if t.ID == 0 {
		if err := insertText(tx, job, t); err != nil {
			return err
		}
		if _, err := s.event(tx, job, "wrote", name); err != nil {
			return err
		}
		return tx.Commit()
	}
	r, err := tx.Exec("UPDATE texts SET kind=?, about=?, subject=?, text=?, made_with=?, saved_at=? WHERE id=? AND job=?", t.Kind, t.About, t.Subject, t.Text, string(t.MadeWith), t.SavedAt, t.ID, job)
	if err != nil {
		return err
	}
	if n, err := r.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, fmt.Errorf("job %d has no text %d any more", job, t.ID))
	}
	return tx.Commit()
}

func insertText(tx *sql.Tx, job int64, t *Text) error {
	r, err := tx.Exec("INSERT INTO texts(job, kind, about, subject, text, made_with, saved_at) VALUES(?,?,?,?,?,?,?)", job, t.Kind, t.About, t.Subject, t.Text, string(t.MadeWith), t.SavedAt)
	if err != nil {
		return err
	}
	t.ID, err = r.LastInsertId()
	return err
}

func (s *Store) RemoveText(id int64) error {
	_, err := s.db.Exec("DELETE FROM texts WHERE id = ?", id)
	return err
}
