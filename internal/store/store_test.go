package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

var now = func() time.Time { return time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC) }

func same2(l string) (string, error) { return l, nil }

func open(t *testing.T, dir string) *Store {
	t.Helper()
	s, err := Open(dir, now)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestOneJobIsOneRow(t *testing.T) {
	// A folder name with signs that mean something in a file: address.
	s := open(t, filepath.Join(t.TempDir(), "a b#c%20"))
	first := &Job{URL: "https://a.com/1", Company: "Acme", Title: "Backend Intern (m/f/d)", Verdict: "ask_first", Score: 50}
	if isNew, err := s.Check(first); err != nil || !isNew {
		t.Fatal(isNew, err)
	}
	if _, err := s.SetStatus(first.ID, "Applied", "sent the PDF"); err != nil {
		t.Fatal(err)
	}
	// The same job, seen on another site.
	again := &Job{URL: "https://b.com/9", Company: "ACME", Title: "Backend Intern", Verdict: "can_apply", Score: 70}
	if isNew, err := s.Check(again); err != nil || isNew || again.ID != first.ID {
		t.Fatalf("new %v, id %d, %v", isNew, again.ID, err)
	}
	j, err := s.Get(first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if j.Status != "Applied" || j.AppliedOn != "2026-12-28" || j.Score != 70 || !strings.Contains(j.Notes, "sent the PDF") {
		t.Errorf("a new check must keep the user's own data: %+v", j)
	}
	if l, _ := s.Links(j.ID); len(l) != 2 {
		t.Errorf("links: %v", l)
	}
	if a, _ := s.Applied("acme", 0); len(a) != 1 {
		t.Errorf("applied before: %v", a)
	}
	if a, _ := s.Applied("acme", j.ID); len(a) != 0 {
		t.Errorf("the job itself isn't an earlier application: %v", a)
	}
}

func TestSameJob(t *testing.T) {
	s := open(t, t.TempDir())
	if _, err := s.Check(&Job{URL: "https://a.com/1", Company: "Acme GmbH", Title: "Working Student (m/w/d)", Location: "München"}); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name, link, company, title, location string
		found                                bool
	}{
		{"other site", "https://b.com/1", "ACME", "Working Student", "Munich, Germany", true},
		{"other site, no city", "https://b.com/1", "Acme", "Working student", "", true},
		{"other city", "https://b.com/1", "Acme", "Working Student", "Berlin", false},
		{"two links on one site", "https://a.com/2", "Acme", "Working Student", "Munich", false},
		{"other title", "https://b.com/1", "Acme", "Working Student Backend", "Munich", false},
		{"no title", "https://b.com/1", "Acme", "", "", false},
	} {
		j, err := s.Find(tt.link, tt.company, tt.title, tt.location)
		if err != nil || (j != nil) != tt.found {
			t.Errorf("%s: %v %v", tt.name, j, err)
		}
	}
}

func TestStatus(t *testing.T) {
	for in, want := range map[string]string{"applied": "Applied", "test": "Technical test", "technical-test": "Technical test", "TO_APPLY": "To apply", "reject": "Rejected", "nope": ""} {
		if got, _ := Status(in); got != want {
			t.Errorf("%s: %q, want %q", in, got, want)
		}
	}
}

const backup = `{"exportedAt":"x","facts":[],"jobs":[
 {"id":"a","company":"Acme","role":"Intern","status":"Interview","url":"https://a.com/1","otherLinks":["https://b.com/1"],"cvTrack":"ai","score":70.5,"appliedOn":"2026-11-01","createdAt":"2026-10-30T10:00:00Z","notes":"call on Monday","breakdown":null,
  "history":[{"at":"2026-11-20T09:00:00Z","from":"Applied","to":"Interview","note":"invited"},{"at":"2026-11-01T09:00:00Z","from":"","to":"Applied","note":""}]},
 {"id":"b","company":"Beta","role":"Intern","status":"Weird","url":"","breakdown":{"skills":0.5,"track":1,"start":0,"language":0,"location":1}},
 {"id":"c"}]}`

func TestImport(t *testing.T) {
	s := open(t, t.TempDir())
	r, err := s.Import([]byte(backup), same2)
	if err != nil || r.Added != 2 || r.Skipped != 0 || len(r.Problems) != 2 {
		t.Fatalf("%+v %v", r, err)
	}
	if r, _ = s.Import([]byte(backup), same2); r.Added != 0 || r.Skipped != 2 {
		t.Errorf("second import: %+v", r)
	}
	j, err := s.Find("https://b.com/1", "", "", "")
	if err != nil || j == nil {
		t.Fatal("not found by its other link", err)
	}
	if j.Status != "Interview" || j.AppliedOn != "2026-11-01" || j.AddedOn != "2026-10-30" || j.Resume != "ai" || j.Score != 70 {
		t.Errorf("%+v", j)
	}
	if b, _ := s.Find("", "Beta", "Intern", ""); b == nil || b.Score != 50 {
		t.Errorf("score from the parts: %+v", b)
	}
	h, _ := s.History(j.ID)
	if len(h) != 3 || h[0].Detail != "Applied" || h[1].Detail != "Applied → Interview: invited" || h[2].What != "imported" {
		t.Errorf("history: %+v", h)
	}
}

func TestExportComesBack(t *testing.T) {
	a := open(t, t.TempDir())
	if _, err := a.Import([]byte(backup), same2); err != nil {
		t.Fatal(err)
	}
	first, _ := a.Find("https://a.com/1", "", "", "")
	if err := a.SaveText(first.ID, &Text{Kind: "letter", Text: "Dear Acme,"}, "Cover letter"); err != nil {
		t.Fatal(err)
	}
	jobs, _ := a.List(Filter{})
	for _, j := range jobs {
		j.History, _ = a.History(j.ID)
		j.Texts, _ = a.Texts(j.ID)
	}
	b, _ := json.Marshal(map[string]any{"jobs": jobs})
	c := open(t, t.TempDir())
	if r, err := c.Import(b, same2); err != nil || r.Added != 2 || len(r.Problems) != 0 {
		t.Fatalf("%+v %v", r, err)
	}
	j, _ := c.Find("https://a.com/1", "", "", "")
	if h, _ := c.History(j.ID); len(h) != 5 || j.Notes != "call on Monday" {
		t.Errorf("%+v %+v", h, j)
	}
	if x, _ := c.Texts(j.ID); len(x) != 1 || x[0].Text != "Dear Acme," || x[0].SavedAt == "" {
		t.Errorf("texts: %+v", x)
	}
}

func TestNewerFileIsRefused(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	if _, err := s.db.Exec("PRAGMA user_version = 9"); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if _, err := Open(dir, now); err == nil || !strings.Contains(err.Error(), "update jobproof") {
		t.Error(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "tracker.db")); err != nil {
		t.Error(err)
	}
}

func TestAFileOfTheFirstVersionIsUpdated(t *testing.T) {
	dir := t.TempDir()
	db, err := sql.Open("sqlite3", "file:"+filepath.ToSlash(filepath.Join(dir, "tracker.db")))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(steps[0] + `PRAGMA user_version = 1; INSERT INTO jobs(company, title, same, status, added_on) VALUES('Acme', 'Backend Intern', 'x', 'Applied', '2026-12-01');`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	s := open(t, dir)
	if j, err := s.Get(1); err != nil || j.Status != "Applied" {
		t.Fatalf("%+v %v", j, err)
	}
	if err := s.SaveText(1, &Text{Kind: "letter", Text: "Dear Acme,"}, "Cover letter"); err != nil {
		t.Fatal(err)
	}
}

func TestTextsOfAJob(t *testing.T) {
	s := open(t, t.TempDir())
	j := &Job{URL: "https://a.com/1", Company: "Acme", Title: "Backend Intern"}
	if _, err := s.Check(j); err != nil {
		t.Fatal(err)
	}
	letter := &Text{Kind: "letter", Text: "First", MadeWith: json.RawMessage(`{"why":"x"}`)}
	answer := &Text{Kind: "answer", About: "Why us?", Text: "Because"}
	for _, x := range []*Text{letter, answer} {
		if err := s.SaveText(j.ID, x, "Text"); err != nil {
			t.Fatal(err)
		}
	}
	letter.Text = "Second"
	if err := s.SaveText(j.ID, letter, "Text"); err != nil {
		t.Fatal(err)
	}
	list, err := s.Texts(j.ID)
	if err != nil || len(list) != 2 || list[0].Text != "Second" || string(list[0].MadeWith) != `{"why":"x"}` || list[1].About != "Why us?" {
		t.Fatalf("%+v %v", list, err)
	}
	if h, _ := s.History(j.ID); len(h) != 3 {
		t.Errorf("saving the same text again on one day needs no new line: %+v", h)
	}
	if err := s.RemoveText(letter.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ = s.Texts(j.ID); len(list) != 1 {
		t.Errorf("%+v", list)
	}
	if err := s.SaveText(99, &Text{Kind: "letter", Text: "x"}, "Text"); err == nil {
		t.Error("saved a text for a job that isn't there")
	}
}

func TestFilesOfAJob(t *testing.T) {
	s := open(t, t.TempDir())
	j := &Job{URL: "https://a.com/1", Company: "Acme", Title: "Backend Intern"}
	if _, err := s.Check(j); err != nil {
		t.Fatal(err)
	}
	if f, err := s.FileOf(j.ID, "resume"); f != nil || err != nil {
		t.Errorf("%+v %v", f, err)
	}
	for _, f := range []File{
		{Kind: "letter", Word: "letter.docx"},
		{Kind: "resume", Word: "first.docx"},
		{Kind: "resume", Word: "second.docx", PDF: "second.pdf", Pages: 2, Sum: "abc", MadeWith: json.RawMessage(`{"pages":2}`)},
	} {
		if err := s.SaveFile(j.ID, &f); err != nil {
			t.Fatal(err)
		}
	}
	f, err := s.FileOf(j.ID, "resume")
	if err != nil || f.Word != "second.docx" || f.PDF != "second.pdf" || f.Pages != 2 || f.Sum != "abc" || string(f.MadeWith) != `{"pages":2}` || f.Day() != "2026-12-28" {
		t.Errorf("%+v %v", f, err)
	}
	if err := s.ForgetFile(j.ID, "resume"); err != nil {
		t.Fatal(err)
	}
	if f, _ := s.FileOf(j.ID, "resume"); f != nil {
		t.Errorf("still knows %+v", f)
	}
	if f, _ := s.FileOf(j.ID, "letter"); f == nil {
		t.Error("the letter went too")
	}
}

func TestUndoEveryStatus(t *testing.T) {
	s := open(t, t.TempDir())
	job := &Job{URL: "https://a.example.com/1", Company: "Acme", Title: "Intern", Verdict: "can_apply", Notes: "From a friend"}
	if _, err := s.Check(job); err != nil {
		t.Fatal(err)
	}
	for _, from := range Statuses {
		if _, err := s.SetStatus(job.ID, from, ""); err != nil {
			t.Fatal(err)
		}
		before, _ := s.Get(job.ID)
		history, _ := s.History(job.ID)
		for _, to := range Statuses {
			c, err := s.SetStatus(job.ID, to, "a note")
			if err != nil {
				t.Fatal(err)
			}
			if now, _ := s.Get(job.ID); !reflect.DeepEqual(now, c.Job) || now.Status != to {
				t.Fatalf("%s to %s saved %+v, and says %+v", from, to, now, c.Job)
			}
			if err := s.Undo(c); err != nil {
				t.Fatal(err)
			}
			after, _ := s.Get(job.ID)
			left, _ := s.History(job.ID)
			if !reflect.DeepEqual(after, before) || !reflect.DeepEqual(left, history) {
				t.Errorf("%s to %s and back left %+v with %v", from, to, after, left)
			}
		}
	}
}

func TestUndoLeavesWhatCameAfter(t *testing.T) {
	s := open(t, t.TempDir())
	skip := func(link string) *Change {
		t.Helper()
		j := &Job{URL: link, Company: "Acme", Title: "Intern " + link}
		if _, err := s.Check(j); err != nil {
			t.Fatal(err)
		}
		c, err := s.SetStatus(j.ID, Skipped, "")
		if err != nil {
			t.Fatal(err)
		}
		c.New = true
		return c
	}
	gone := skip("https://a.example.com/1")
	if err := s.Undo(gone); err != nil {
		t.Fatal(err)
	}
	if left, _ := s.Find(gone.Job.URL, "", "", ""); left != nil {
		t.Errorf("a job that came with the change must go with it: %+v", left)
	}
	if err := s.Undo(gone); !errors.Is(err, ErrMoved) {
		t.Errorf("twice: %v", err)
	}

	moved := skip("https://a.example.com/2")
	if _, err := s.SetStatus(moved.Job.ID, "Applied", ""); err != nil {
		t.Fatal(err)
	}
	written := skip("https://a.example.com/3")
	if err := s.SaveText(written.Job.ID, &Text{Kind: "letter", Text: "Dear Acme"}, "letter"); err != nil {
		t.Fatal(err)
	}
	for _, c := range []*Change{moved, written} {
		if err := s.Undo(c); !errors.Is(err, ErrMoved) {
			t.Errorf("%s: %v", c.Job.URL, err)
		}
		if _, err := s.Get(c.Job.ID); err != nil {
			t.Error(err)
		}
	}
}
