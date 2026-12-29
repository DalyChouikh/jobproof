package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// File is a letter or a resume that was made for a job, as Word and as PDF.
type File struct {
	Kind     string
	Word     string // the whole path
	PDF      string // empty when none could be made
	Pages    int
	Sum      string // of the Word file as it was made
	MadeWith json.RawMessage
	MadeAt   string
}

func (f *File) Day() string { return f.MadeAt[:min(len(f.MadeAt), len(time.DateOnly))] }

// FileOf returns nil when there is none of this kind.
func (s *Store) FileOf(job int64, kind string) (*File, error) {
	f := File{Kind: kind}
	var with string
	err := s.db.QueryRow("SELECT word, pdf, pages, sum, made_with, made_at FROM files WHERE job = ? AND kind = ?", job, kind).
		Scan(&f.Word, &f.PDF, &f.Pages, &f.Sum, &with, &f.MadeAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	f.MadeWith = json.RawMessage(with)
	return &f, err
}

// SaveFile keeps one file of a kind for each job.
func (s *Store) SaveFile(job int64, f *File) error {
	f.MadeAt = s.now().Format(time.RFC3339)
	_, err := s.db.Exec(`INSERT INTO files (job, kind, word, pdf, pages, sum, made_with, made_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (job, kind) DO UPDATE SET word = excluded.word, pdf = excluded.pdf, pages = excluded.pages, sum = excluded.sum, made_with = excluded.made_with, made_at = excluded.made_at`,
		job, f.Kind, f.Word, f.PDF, f.Pages, f.Sum, string(f.MadeWith), f.MadeAt)
	return err
}

func (s *Store) ForgetFile(job int64, kind string) error {
	_, err := s.db.Exec("DELETE FROM files WHERE job = ? AND kind = ?", job, kind)
	return err
}
