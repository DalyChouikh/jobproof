// Package store is the tracker: every job checked, its status and its history,
// in one SQLite file on the user's computer.
package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/DalyChouikh/jobproof/internal/posting"
	_ "github.com/ncruces/go-sqlite3/driver" // SQLite in pure Go
)

const (
	ToApply = "To apply"
	Skipped = "Skipped"
)

var Statuses = []string{ToApply, "Applied", "Screening", "Interview", "Technical test", "Offer", "Accepted", "Rejected", "Withdrawn", Skipped, "Closed"}

var appliedStatuses = map[string]bool{"Applied": true, "Screening": true, "Interview": true, "Technical test": true, "Offer": true, "Accepted": true, "Rejected": true, "Withdrawn": true}

type Job struct {
	ID        int64           `json:"id"`
	URL       string          `json:"url"`
	Source    string          `json:"source,omitempty"`
	Company   string          `json:"company"`
	Title     string          `json:"title"`
	Location  string          `json:"location,omitempty"`
	Status    string          `json:"status"`
	Verdict   string          `json:"verdict,omitempty"`
	Quick     bool            `json:"quick,omitempty"`
	Score     int             `json:"score"`
	Resume    string          `json:"resume,omitempty"`
	PostedOn  string          `json:"posted_on,omitempty"`
	Deadline  string          `json:"deadline,omitempty"`
	Open      string          `json:"open,omitempty"`
	Text      string          `json:"text,omitempty"`
	Result    json.RawMessage `json:"result,omitempty"`
	Notes     string          `json:"notes,omitempty"`
	AppliedOn string          `json:"applied_on,omitempty"`
	CheckedOn string          `json:"checked_on,omitempty"`
	AddedOn   string          `json:"added_on"`
	History   []Event         `json:"history,omitempty"` // only in exports
	Texts     []Text          `json:"texts,omitempty"`   // only in exports
}

type Event struct {
	At     string `json:"at"`
	What   string `json:"what"`
	Detail string `json:"detail,omitempty"`
}

func (e Event) Day() string { return e.At[:min(len(e.At), len(time.DateOnly))] }

type Store struct {
	db  *sql.DB
	now func() time.Time
}

// steps brings a file from one version to the next. A released step never changes.
var steps = []string{`
CREATE TABLE jobs (
  id INTEGER PRIMARY KEY,
  url TEXT NOT NULL DEFAULT '', source TEXT NOT NULL DEFAULT '',
  company TEXT NOT NULL DEFAULT '', title TEXT NOT NULL DEFAULT '', location TEXT NOT NULL DEFAULT '',
  same TEXT NOT NULL, status TEXT NOT NULL, verdict TEXT NOT NULL DEFAULT '', quick INTEGER NOT NULL DEFAULT 0,
  score INTEGER NOT NULL DEFAULT 0, resume TEXT NOT NULL DEFAULT '',
  posted_on TEXT NOT NULL DEFAULT '', deadline TEXT NOT NULL DEFAULT '', open TEXT NOT NULL DEFAULT '',
  text TEXT NOT NULL DEFAULT '', result TEXT NOT NULL DEFAULT '', notes TEXT NOT NULL DEFAULT '',
  applied_on TEXT NOT NULL DEFAULT '', checked_on TEXT NOT NULL DEFAULT '', added_on TEXT NOT NULL,
  outside_id TEXT NOT NULL DEFAULT ''
);
CREATE INDEX jobs_same ON jobs(same);
CREATE TABLE links (url TEXT PRIMARY KEY, job INTEGER NOT NULL REFERENCES jobs(id) ON DELETE CASCADE);
CREATE TABLE history (id INTEGER PRIMARY KEY, job INTEGER NOT NULL REFERENCES jobs(id) ON DELETE CASCADE, at TEXT NOT NULL, what TEXT NOT NULL, detail TEXT NOT NULL DEFAULT '');
CREATE INDEX history_job ON history(job);`, `
CREATE TABLE texts (
  id INTEGER PRIMARY KEY, job INTEGER NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
  kind TEXT NOT NULL, about TEXT NOT NULL DEFAULT '', subject TEXT NOT NULL DEFAULT '', text TEXT NOT NULL,
  made_with TEXT NOT NULL DEFAULT '', saved_at TEXT NOT NULL
);
CREATE INDEX texts_job ON texts(job);`, `
CREATE TABLE files (
  job INTEGER NOT NULL REFERENCES jobs(id) ON DELETE CASCADE, kind TEXT NOT NULL,
  word TEXT NOT NULL, pdf TEXT NOT NULL DEFAULT '', pages INTEGER NOT NULL DEFAULT 0, sum TEXT NOT NULL DEFAULT '',
  made_with TEXT NOT NULL DEFAULT '', made_at TEXT NOT NULL,
  PRIMARY KEY (job, kind)
);`,
}

// Open opens tracker.db in dir, and creates it the first time.
func Open(dir string, now func() time.Time) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	path := filepath.ToSlash(filepath.Join(dir, "tracker.db"))
	db, err := sql.Open("sqlite3", "file:"+strings.NewReplacer("%", "%25", "?", "%3f", "#", "%23").Replace(path)+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	var v int
	if err := db.QueryRow("PRAGMA user_version").Scan(&v); err != nil {
		db.Close()
		return nil, fmt.Errorf("tracker.db can't be opened: %w", err)
	}
	if v > len(steps) {
		db.Close()
		return nil, errors.New("tracker.db was made by a newer jobproof: update jobproof first")
	}
	for ; v < len(steps); v++ {
		if err := upgrade(db, v); err != nil {
			db.Close()
			return nil, fmt.Errorf("tracker.db can't be updated: %w", err)
		}
	}
	return &Store{db, now}, nil
}

func upgrade(db *sql.DB, from int) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(steps[from] + fmt.Sprintf("PRAGMA user_version = %d;", from+1)); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) today() string { return s.now().Format(time.DateOnly) }

const columns = "id, url, source, company, title, location, status, verdict, quick, score, resume, posted_on, deadline, open, text, result, notes, applied_on, checked_on, added_on"

func scan(row interface{ Scan(...any) error }) (*Job, error) {
	var j Job
	var result string
	err := row.Scan(&j.ID, &j.URL, &j.Source, &j.Company, &j.Title, &j.Location, &j.Status, &j.Verdict, &j.Quick, &j.Score, &j.Resume, &j.PostedOn, &j.Deadline, &j.Open, &j.Text, &result, &j.Notes, &j.AppliedOn, &j.CheckedOn, &j.AddedOn)
	if err != nil {
		return nil, err
	}
	if result != "" {
		j.Result = json.RawMessage(result)
	}
	return &j, nil
}

// Find returns the tracked job with this link, or the same job seen on another
// site: same company, title and city. Two links on one site are two jobs, because
// big companies post one title many times. It returns nil when there is none.
func (s *Store) Find(link, company, title, location string) (*Job, error) {
	if link != "" {
		var id int64
		err := s.db.QueryRow("SELECT job FROM links WHERE url = ?", link).Scan(&id)
		if err == nil {
			return s.Get(id)
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
	}
	k := posting.JobKey(company, title)
	if k == "" {
		return nil, nil
	}
	rows, err := s.db.Query("SELECT id, location FROM jobs WHERE same = ? ORDER BY id", k)
	if err != nil {
		return nil, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		var at string
		if err := rows.Scan(&id, &at); err != nil {
			rows.Close()
			return nil, err
		}
		if !posting.DifferentCities(at, location) {
			ids = append(ids, id)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, id := range ids {
		links, err := s.Links(id)
		if err != nil {
			return nil, err
		}
		twice := false
		for _, l := range links {
			twice = twice || (link != "" && host(l) == host(link))
		}
		if !twice {
			return s.Get(id)
		}
	}
	return nil, nil
}

func host(link string) string {
	u, err := url.Parse(link)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(u.Hostname(), "www.")
}

func (s *Store) Get(id int64) (*Job, error) {
	j, err := scan(s.db.QueryRow("SELECT "+columns+" FROM jobs WHERE id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("there is no job %d; see \"jobproof list\"", id)
	}
	return j, err
}

// Check saves a checked job. A job that is already tracked keeps its status,
// notes and history. It reports whether the job is new.
func (s *Store) Check(j *Job) (bool, error) {
	old, err := s.Find(j.URL, j.Company, j.Title, j.Location)
	if err != nil {
		return false, err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	j.CheckedOn = s.today()
	if old == nil {
		if j.Status == "" {
			j.Status = ToApply
		}
		if j.AddedOn == "" {
			j.AddedOn = s.today()
		}
		if j.ID, err = insert(tx, j, ""); err != nil {
			return false, err
		}
	} else {
		j.ID, j.Status, j.Notes, j.AppliedOn, j.AddedOn = old.ID, old.Status, old.Notes, old.AppliedOn, old.AddedOn
		if old.PostedOn > j.PostedOn {
			j.PostedOn = old.PostedOn // the newest date counts: a repost
		}
		_, err = tx.Exec(`UPDATE jobs SET source=?, company=?, title=?, location=?, same=?, verdict=?, quick=?, score=?, resume=?, posted_on=?, deadline=?, open=?, text=?, result=?, checked_on=? WHERE id=?`,
			j.Source, j.Company, j.Title, j.Location, posting.JobKey(j.Company, j.Title), j.Verdict, j.Quick, j.Score, j.Resume, j.PostedOn, j.Deadline, j.Open, j.Text, string(j.Result), j.CheckedOn, j.ID)
		if err != nil {
			return false, err
		}
	}
	if j.URL != "" {
		if _, err := tx.Exec("INSERT OR IGNORE INTO links(url, job) VALUES(?,?)", j.URL, j.ID); err != nil {
			return false, err
		}
	}
	detail := j.Verdict
	if j.Quick {
		detail += " (quick check)"
	}
	if old == nil || old.Verdict != j.Verdict || old.Quick != j.Quick || old.Open != j.Open {
		if _, err := s.event(tx, j.ID, "checked", detail+", "+j.Open); err != nil {
			return false, err
		}
	}
	return old == nil, tx.Commit()
}

func insert(tx *sql.Tx, j *Job, outside string) (int64, error) {
	r, err := tx.Exec(`INSERT INTO jobs(url, source, company, title, location, same, status, verdict, quick, score, resume, posted_on, deadline, open, text, result, notes, applied_on, checked_on, added_on, outside_id) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		j.URL, j.Source, j.Company, j.Title, j.Location, posting.JobKey(j.Company, j.Title), j.Status, j.Verdict, j.Quick, j.Score, j.Resume, j.PostedOn, j.Deadline, j.Open, j.Text, string(j.Result), j.Notes, j.AppliedOn, j.CheckedOn, j.AddedOn, outside)
	if err != nil {
		return 0, err
	}
	return r.LastInsertId()
}

// Record adds something that the user did for a job to its history.
func (s *Store) Record(job int64, what, detail string) error {
	return s.transact(func(tx *sql.Tx) error {
		_, err := s.event(tx, job, what, detail)
		return err
	})
}

func (s *Store) event(tx *sql.Tx, id int64, what, detail string) (int64, error) {
	r, err := tx.Exec("INSERT INTO history(job, at, what, detail) VALUES(?,?,?,?)", id, s.now().Format(time.RFC3339), what, detail)
	if err != nil {
		return 0, err
	}
	return r.LastInsertId()
}

func Status(text string) (string, error) {
	t := strings.ToLower(strings.TrimSpace(text))
	for _, x := range Statuses {
		if strings.ToLower(x) == t || strings.ReplaceAll(strings.ToLower(x), " ", "-") == t || strings.ReplaceAll(strings.ToLower(x), " ", "_") == t {
			return x, nil
		}
	}
	var hits []string
	for _, x := range Statuses {
		if len(t) > 2 && strings.Contains(strings.ToLower(x), t) {
			hits = append(hits, x)
		}
	}
	if len(hits) == 1 {
		return hits[0], nil
	}
	return "", fmt.Errorf("%q isn't a status; use one of: %s", text, strings.Join(Statuses, ", "))
}

// Change is something that the user did to a job, for as long as it can be taken back.
type Change struct {
	Job    *Job // after it
	New    bool // the job came with the change
	before *Job
	event  int64
}

func (s *Store) SetStatus(id int64, status, note string) (*Change, error) {
	old, err := s.Get(id)
	if err != nil {
		return nil, err
	}
	j := *old
	j.Status = status
	if j.AppliedOn == "" && appliedStatuses[status] {
		j.AppliedOn = s.today()
	}
	detail := status
	if status != old.Status {
		detail = old.Status + " → " + status
	}
	if note != "" {
		j.Notes = strings.TrimSpace(j.Notes + "\n" + s.today() + ": " + note)
		detail += ": " + note
	}
	c := &Change{Job: &j, before: old}
	return c, s.transact(func(tx *sql.Tx) (err error) {
		if err := decide(tx, &j); err != nil || status == old.Status && note == "" {
			return err
		}
		c.event, err = s.event(tx, id, "status", detail)
		return err
	})
}

// AddNote leaves the status as it is.
func (s *Store) AddNote(id int64, note string) (*Change, error) {
	j, err := s.Get(id)
	if err != nil {
		return nil, err
	}
	return s.SetStatus(id, j.Status, note)
}

// decide saves what the user decides about a job.
func decide(tx *sql.Tx, j *Job) error {
	_, err := tx.Exec("UPDATE jobs SET status=?, applied_on=?, notes=? WHERE id=?", j.Status, j.AppliedOn, j.Notes, j.ID)
	return err
}

// ErrMoved protects what the user did to a job after the change.
var ErrMoved = errors.New("something else has changed on this job since then, so I left it as it is")

// Undo takes a change back as if it had never been made.
func (s *Store) Undo(c *Change) error {
	return s.transact(func(tx *sql.Tx) error {
		var untouched bool
		err := tx.QueryRow("SELECT COUNT(*) > 0 FROM jobs WHERE id=? AND status=? AND applied_on=? AND notes=?", c.Job.ID, c.Job.Status, c.Job.AppliedOn, c.Job.Notes).Scan(&untouched)
		if err == nil && untouched && c.New {
			err = tx.QueryRow("SELECT NOT EXISTS (SELECT 1 FROM texts WHERE job=?1) AND NOT EXISTS (SELECT 1 FROM files WHERE job=?1)", c.Job.ID).Scan(&untouched)
		}
		switch {
		case err != nil:
			return err
		case !untouched:
			return ErrMoved
		case c.New:
			_, err = tx.Exec("DELETE FROM jobs WHERE id=?", c.Job.ID)
			return err
		}
		if err := decide(tx, c.before); err != nil {
			return err
		}
		_, err = tx.Exec("DELETE FROM history WHERE id=?", c.event)
		return err
	})
}

func (s *Store) transact(do func(*sql.Tx) error) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := do(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) History(id int64) ([]Event, error) {
	rows, err := s.db.Query("SELECT at, what, detail FROM history WHERE job = ? ORDER BY id", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Event
	for rows.Next() {
		var e Event
		if err := rows.Scan(&e.At, &e.What, &e.Detail); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) Links(id int64) ([]string, error) {
	return s.links("SELECT url FROM links WHERE job = ? ORDER BY rowid", id)
}

func (s *Store) AllLinks() ([]string, error) { return s.links("SELECT url FROM links ORDER BY rowid") }

func (s *Store) links(query string, args ...any) ([]string, error) {
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var u string
		if err := rows.Scan(&u); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// Applied fills only what names a job: its number, company, title, status and date.
func (s *Store) Applied(company string, except int64) ([]*Job, error) {
	key := posting.CompanyKey(company)
	if key == "" {
		return nil, nil
	}
	rows, err := s.db.Query("SELECT id, company, title, status, applied_on FROM jobs WHERE id <> ? ORDER BY score DESC, id DESC", except)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Job
	for rows.Next() {
		var j Job
		if err := rows.Scan(&j.ID, &j.Company, &j.Title, &j.Status, &j.AppliedOn); err != nil {
			return nil, err
		}
		if appliedStatuses[j.Status] && posting.CompanyKey(j.Company) == key {
			out = append(out, &j)
		}
	}
	return out, rows.Err()
}

type Filter struct {
	Status, Verdict, Search string
	MinScore                int
}

func (s *Store) List(f Filter) ([]*Job, error) {
	q, args := "SELECT "+columns+" FROM jobs WHERE score >= ?", []any{f.MinScore}
	if f.Status != "" {
		q, args = q+" AND status = ?", append(args, f.Status)
	}
	if f.Verdict != "" {
		q, args = q+" AND verdict = ?", append(args, f.Verdict)
	}
	if f.Search != "" {
		q, args = q+" AND (company LIKE ? OR title LIKE ? OR location LIKE ?)", append(args, "%"+f.Search+"%", "%"+f.Search+"%", "%"+f.Search+"%")
	}
	rows, err := s.db.Query(q+" ORDER BY score DESC, id DESC", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Job
	for rows.Next() {
		j, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

func ID(s string) (int64, error) {
	n, err := strconv.ParseInt(strings.TrimPrefix(strings.TrimSpace(s), "#"), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%q isn't a job number; see \"jobproof list\"", s)
	}
	return n, nil
}
