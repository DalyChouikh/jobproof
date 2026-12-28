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
	"regexp"
	"strconv"
	"strings"
	"time"

	_ "github.com/ncruces/go-sqlite3/driver" // SQLite in pure Go
)

// Statuses in the order a job moves through them.
var Statuses = []string{"To apply", "Applied", "Screening", "Interview", "Technical test", "Offer", "Accepted", "Rejected", "Withdrawn", "Skipped", "Closed"}

// sent are the statuses that mean the user did apply.
var sent = map[string]bool{"Applied": true, "Screening": true, "Interview": true, "Technical test": true, "Offer": true, "Accepted": true, "Rejected": true, "Withdrawn": true}

// Job is one tracked job.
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
}

// Event is one line of a job's history.
type Event struct {
	At     string `json:"at"`
	What   string `json:"what"`
	Detail string `json:"detail,omitempty"`
}

// Store is an open tracker.
type Store struct {
	db  *sql.DB
	now func() time.Time
}

const schema = `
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
CREATE INDEX history_job ON history(job);
PRAGMA user_version = 1;`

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
	switch {
	case v == 0:
		if _, err := db.Exec("BEGIN;" + schema + "COMMIT;"); err != nil {
			db.Close()
			return nil, err
		}
	case v > 1:
		db.Close()
		return nil, errors.New("tracker.db was made by a newer jobproof: update jobproof first")
	}
	return &Store{db, now}, nil
}

// Close closes the file.
func (s *Store) Close() error { return s.db.Close() }

func (s *Store) today() string { return s.now().Format("2006-01-02") }

var (
	genders = regexp.MustCompile(`(?i)\((?:[mfwdxhi]|div|gn|all genders)(?:\s*[/|,*:]\s*(?:[mfwdxhi]|div|gn|all))*\)`)
	legal   = regexp.MustCompile(`(?i)\b(gmbh|ag|se|inc|ltd|llc|sas|sarl|sa|group|technologies|labs?)\b`)
	other   = regexp.MustCompile(`[^\pL\pN]+`)
)

func plain(s string) string {
	return strings.TrimSpace(other.ReplaceAllString(strings.ToLower(s), " "))
}

func companyKey(s string) string { return plain(legal.ReplaceAllString(s, " ")) }

// same is the key that finds a job again when another site lists it.
func same(company, title string) string {
	c, t := companyKey(company), plain(genders.ReplaceAllString(title, " "))
	if c == "" || t == "" {
		return ""
	}
	return c + "|" + t
}

func host(link string) string {
	u, err := url.Parse(link)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(u.Hostname(), "www.")
}

// Cities that job sites write in two ways.
var cities = strings.NewReplacer("münchen", "munich", "muenchen", "munich", "köln", "cologne", "koeln", "cologne", "nürnberg", "nuremberg", "wien", "vienna", "milano", "milan", "lisboa", "lisbon", "zürich", "zurich")

// elsewhere reports whether two locations name different cities.
func elsewhere(a, b string) bool {
	a, b = cities.Replace(strings.ToLower(a)), cities.Replace(strings.ToLower(b))
	first := func(s string) string {
		if p := strings.FieldsFunc(s, func(r rune) bool { return strings.ContainsRune(",;/(", r) }); len(p) > 0 {
			return strings.TrimSpace(p[0])
		}
		return ""
	}
	return first(a) != "" && first(b) != "" && !strings.Contains(a, first(b)) && !strings.Contains(b, first(a))
}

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
	k := same(company, title)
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
		if !elsewhere(at, location) {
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

// Get returns one job.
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
			j.Status = "To apply"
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
			j.Source, j.Company, j.Title, j.Location, same(j.Company, j.Title), j.Verdict, j.Quick, j.Score, j.Resume, j.PostedOn, j.Deadline, j.Open, j.Text, string(j.Result), j.CheckedOn, j.ID)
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
		if err := s.event(tx, j.ID, "checked", detail+", "+j.Open); err != nil {
			return false, err
		}
	}
	return old == nil, tx.Commit()
}

func insert(tx *sql.Tx, j *Job, outside string) (int64, error) {
	r, err := tx.Exec(`INSERT INTO jobs(url, source, company, title, location, same, status, verdict, quick, score, resume, posted_on, deadline, open, text, result, notes, applied_on, checked_on, added_on, outside_id) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		j.URL, j.Source, j.Company, j.Title, j.Location, same(j.Company, j.Title), j.Status, j.Verdict, j.Quick, j.Score, j.Resume, j.PostedOn, j.Deadline, j.Open, j.Text, string(j.Result), j.Notes, j.AppliedOn, j.CheckedOn, j.AddedOn, outside)
	if err != nil {
		return 0, err
	}
	return r.LastInsertId()
}

func (s *Store) event(tx *sql.Tx, id int64, what, detail string) error {
	_, err := tx.Exec("INSERT INTO history(job, at, what, detail) VALUES(?,?,?,?)", id, s.now().Format(time.RFC3339), what, detail)
	return err
}

// Status finds the status a person means: "applied", "test", "rejected".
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

// SetStatus moves a job and keeps the change in its history.
func (s *Store) SetStatus(id int64, status, note string) (*Job, error) {
	old, err := s.Get(id)
	if err != nil {
		return nil, err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	applied := old.AppliedOn
	if applied == "" && sent[status] {
		applied = s.today()
	}
	notes := old.Notes
	if note != "" {
		notes = strings.TrimSpace(notes + "\n" + s.today() + ": " + note)
	}
	if _, err := tx.Exec("UPDATE jobs SET status=?, applied_on=?, notes=? WHERE id=?", status, applied, notes, id); err != nil {
		return nil, err
	}
	detail := old.Status + " → " + status
	if note != "" {
		detail += ": " + note
	}
	if err := s.event(tx, id, "status", detail); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.Get(id)
}

// History returns what happened to a job, oldest first.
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

// Links returns every address of a job.
func (s *Store) Links(id int64) ([]string, error) {
	rows, err := s.db.Query("SELECT url FROM links WHERE job = ? ORDER BY rowid", id)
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

// Applied returns the other jobs at the same company that the user applied to.
func (s *Store) Applied(company string, except int64) ([]*Job, error) {
	all, err := s.List(Filter{})
	if err != nil {
		return nil, err
	}
	key := companyKey(company)
	var out []*Job
	for _, j := range all {
		if j.ID != except && sent[j.Status] && key != "" && companyKey(j.Company) == key {
			out = append(out, j)
		}
	}
	return out, nil
}

// Filter chooses jobs for List. Empty fields don't filter.
type Filter struct {
	Status, Verdict, Search string
	MinScore                int
}

// List returns jobs, best score first.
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

// ID reads a job number, with or without a "#".
func ID(s string) (int64, error) {
	n, err := strconv.ParseInt(strings.TrimPrefix(strings.TrimSpace(s), "#"), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%q isn't a job number; see \"jobproof list\"", s)
	}
	return n, nil
}

// Imported says what an import did.
type Imported struct {
	Added, Skipped int
	Problems       []string
}

// hubJob is one job in a Career hub backup.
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
		if err := json.Unmarshal(raw, &h); err != nil && own.Title == "" {
			out.Problems = append(out.Problems, fmt.Sprintf("job %d can't be read", i+1))
			continue
		}
		j := own
		if own.Title == "" { // a hub job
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
		if outside == "" || own.Title != "" {
			outside = same(j.Company, j.Title) + "|" + j.URL + "|" + j.AppliedOn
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
		if k := same(j.Company, j.Title); n == 0 && own.Title != "" && j.URL == "" && k != "" {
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
		if err := s.event(tx, id, "imported", j.Status); err != nil {
			return out, err
		}
		out.Added++
	}
	return out, tx.Commit()
}

// oldHistory keeps what happened to a job before it was imported.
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
