package setup

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DalyChouikh/jobproof/internal/ask"
	"github.com/DalyChouikh/jobproof/internal/profile"
)

const listedSkills = "\nSkills: Go, Docker, PostgreSQL, Kubernetes and Terraform"

// shelf is a setup with three resumes, and with a kind of work that only this user has.
func shelf(t *testing.T) (*Session, []string) {
	t.Helper()
	s := open(t)
	paths := []string{resumeWith(t, "CV Backend.txt", "Sami"+listedSkills), resumeWith(t, "CV.txt", "Sami Ben Ali"+listedSkills), resumeWith(t, "CV Data.txt", "Sami B."+listedSkills)}
	if err := errors.Join(s.Save(walk(t, s, "files", []string{giveFile}, paths)), s.Save(walk(t, s, "areas", []string{"backend", "Robotics"})), s.Refuse()); err != nil {
		t.Fatal(err)
	}
	return s, paths
}

func change(t *testing.T, s *Session, id string) *Interview {
	t.Helper()
	i, err := s.Change(id)
	if err != nil {
		t.Fatal(err)
	}
	return i
}

func labels(f *ask.Field) string {
	var out []string
	for _, o := range f.Options {
		out = append(out, strings.Join(strings.Fields(o.Label), " "))
	}
	return strings.Join(out, " | ")
}

func TestChangesOneResumeAndLeavesTheOthers(t *testing.T) {
	s, paths := shelf(t)
	i := change(t, s, "files")
	asks(t, i, "Your resumes")
	if got := labels(i.Field()); got != "CV Backend.txt Backend | CV.txt Any job | CV Data.txt Data | Find more on this computer | Add a file | Done" {
		t.Error(got)
	}
	take(t, i, paths[1])
	asks(t, i, "Which kind of work is CV.txt for?")
	if got := labels(i.Field()); !strings.HasPrefix(got, "Any job | Backend | Robotics | Data | Frontend | ") || !strings.HasSuffix(got, " | Security | Remove") {
		t.Error(got)
	}
	take(t, i, "Robotics")
	asks(t, i, "Your resumes")
	if r := s.Profile().Resumes; i.Saves() != 1 || r[0].Area != "backend" || r[1].Area != "Robotics" || r[2].Area != "data" || len(r[1].Skills) == 0 {
		t.Errorf("%+v", r)
	}
	take(t, i, paths[0], remove, ask.No, paths[0], remove, ask.Yes, done)
	if r := s.Profile().Resumes; i.Field() != nil || i.Goodbye() != "Saved." || len(r) != 2 || r[0].Path != paths[1] {
		t.Errorf("%+v, %+v", i.Field(), r)
	}
	if _, err := os.Stat(paths[0]); err != nil {
		t.Error("the user's own file is gone:", err)
	}
	again := change(t, s, "files")
	take(t, again, done)
	if again.Goodbye() != "" {
		t.Error("nothing was changed")
	}
}

func TestAddsAResumeBesideTheOthers(t *testing.T) {
	s, _ := shelf(t)
	s.p.Resumes[1].Path = filepath.Join(t.TempDir(), "CV.txt")
	if err := s.p.Save(s.dir); err != nil {
		t.Fatal(err)
	}
	i := change(t, s, "files")
	if got := labels(i.Field()); !strings.Contains(got, "CV.txt Any job, I can't find it any more") {
		t.Error(got)
	}
	more := resumeWith(t, "CV.txt", "Sami Ben Ali"+listedSkills+" and Rust")
	take(t, i, giveFile, more)
	r := s.Profile().Resumes
	if !i.Found() || len(r) != 4 || r[1].Name != "CV.txt" || r[1].Area != generalArea || r[3].Path != more || r[3].Name == "CV.txt" {
		t.Errorf("%+v", r)
	}
	if err := s.Refuse(); err != nil || !s.done(eachResume) {
		t.Error("the setup asks again what each resume is for", err)
	}
}

func TestReadsAChangedResumeAgain(t *testing.T) {
	s, paths := shelf(t)
	later := time.Now().Add(time.Hour)
	if err := errors.Join(os.WriteFile(paths[2], []byte("Sami"+listedSkills+", Kafka"), 0o600), os.Chtimes(paths[2], later, later)); err != nil {
		t.Fatal(err)
	}
	i := change(t, s, "files")
	if got := labels(i.Field()); !strings.Contains(got, "CV Data.txt Data, changed since I read it") {
		t.Error(got)
	}
	take(t, i, paths[2], readAgain)
	if r := s.Profile().Resumes; len(r) != 3 || r[2].Area != "data" || !slices.Contains(r[2].Skills, "Kafka") || !i.Found() {
		t.Errorf("%+v", r)
	}
}

func TestTheLastResumeCanGo(t *testing.T) {
	s, paths := shelf(t)
	i := change(t, s, "files")
	for _, path := range paths {
		take(t, i, path, remove, ask.Yes)
	}
	asks(t, i, "Where is your resume?")
	if len(s.Profile().Resumes) != 0 || i.Goodbye() != "Saved." {
		t.Errorf("%+v", s.Profile().Resumes)
	}
	i = change(t, s, "files")
	asks(t, i, "Where is your resume?")
}

func TestStopsAskingWhenOneResumeIsLeft(t *testing.T) {
	s, paths := shelf(t)
	i := change(t, s, eachResume)
	take(t, i, paths[0], remove, ask.Yes)
	asks(t, i, "Which kind of work is each resume for?")
	take(t, i, paths[1], remove, ask.Yes)
	if i.Field() != nil || len(s.Profile().Resumes) != 1 {
		t.Errorf("%+v", i.Field())
	}
}

func TestRemovesItsOwnCopyOfAResume(t *testing.T) {
	s := open(t)
	path := filepath.Join(CopiesIn(s.dir), "CV.txt")
	if err := errors.Join(os.MkdirAll(CopiesIn(s.dir), 0o700), os.WriteFile(path, []byte("Sami"+listedSkills), 0o600), s.Save(walk(t, s, "files", []string{noFile}))); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(walk(t, s, "files", []string{giveFile}, []string{path})); err != nil {
		t.Fatal(err)
	}
	take(t, change(t, s, "files"), path, remove, ask.Yes)
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Error("the copy is still there", err)
	}
}

func TestKeepsTheResumeThatWasMoved(t *testing.T) {
	s := open(t)
	s.p.Resumes = []profile.Resume{{Name: "CV Backend.pdf", Area: generalArea, Path: filepath.Join(t.TempDir(), "CV Backend.pdf"), Skills: []string{"Go"}}}
	if err := s.p.Save(s.dir); err != nil {
		t.Fatal(err)
	}
	i, err := s.Review("")
	if err != nil {
		t.Fatal(err)
	}
	asks(t, i, "Your resumes")
	if f := i.Field(); !slices.Equal(f.Picked, []string{done}) {
		t.Errorf("%+v", f)
	}
	take(t, i, done)
	asks(t, i, "What are you looking for?")
	if kept := s.Profile().Resumes; len(kept) != 1 || !slices.Equal(kept[0].Skills, []string{"Go"}) {
		t.Errorf("%+v", kept)
	}
}

func TestOffersTheKindsOfWorkOfTheUserFirst(t *testing.T) {
	s, _ := shelf(t)
	i := change(t, s, "areas")
	if got := labels(i.Field()); !strings.HasPrefix(got, "Robotics | Backend In your resume | Data In your resume | Frontend | ") || !i.Field().Add {
		t.Error(got)
	}
	take(t, i, "back-end,Game   Design,game design,Any software engineering")
	if got := s.Profile().Areas; !slices.Equal(got, []string{"backend", "Game Design", generalArea}) {
		t.Errorf("%q", got)
	}
	never := change(t, s, "never")
	if got := labels(never.Field()); strings.Contains(got, "Backend") || !strings.Contains(got, "Data jobs") {
		t.Error(got)
	}
	take(t, never, "Backend,Game design")
	if p := s.Profile(); !slices.Equal(p.Areas, []string{generalArea}) || !slices.Equal(p.Rules.NeverAreas, []string{"backend"}) || !slices.Equal(p.Rules.Never, []string{"Game design"}) {
		t.Errorf("%q, %+v", p.Areas, p.Rules)
	}
	for _, bad := range []string{"x", strings.Repeat("work ", 9)} {
		if err := change(t, s, "areas").Take([]string{bad}); err == nil {
			t.Errorf("%q is a kind of work", bad)
		}
	}
}
