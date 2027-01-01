package setup

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/DalyChouikh/jobproof/internal/career"
	"github.com/DalyChouikh/jobproof/internal/profile"
)

const latex = "../document/testdata/latex.pdf"

func waiting(s *Session) map[string]Waiting {
	out := map[string]Waiting{}
	for _, w := range s.Waiting() {
		out[w.ID] = w
	}
	return out
}

func TestResumeFillsTheProfileAfterAYes(t *testing.T) {
	s := open(t)
	if _, err := s.AnswerText("files", latex); err != nil {
		t.Fatal(err)
	}
	if p := s.Profile(); len(p.Skills)+len(p.Career)+len(p.Languages) > 0 || p.Degree != "" || p.Study != nil {
		t.Fatalf("saved before the yes: %+v", p)
	}
	got := waiting(s)
	for id, want := range map[string]string{
		"study":     "You study at Institut Supérieur d’Informatique Tunis in Tunisia, until 2027.",
		"languages": "You speak Arabic (native), English (C1), French (B2) and German (A2).",
		"degree":    "Master or engineering degree",
		"links":     "You show https://github.com/sami-exemple and https://sami.example.org.",
	} {
		if got[id].Sentence != want {
			t.Errorf("%s: %+v, want %q", id, got[id], want)
		}
	}
	if err := s.ConfirmAll(); err != nil {
		t.Fatal(err)
	}
	p, err := profile.Load(s.dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Career) != 6 || len(p.Skills) != 15 || p.Degree != "master" || len(p.Languages) != 4 || p.Study.Until != "2027" || len(s.Waiting()) > 0 {
		t.Errorf("%+v", p)
	}
	if r := p.Resumes; len(r) != 1 || r[0].Name != "latex.pdf" || !filepath.IsAbs(r[0].Path) || !slices.Contains(r[0].Skills, "Go") {
		t.Errorf("resumes: %+v", r)
	}
	for _, id := range []string{"files", "study", "languages", "skills", "career", "links", "degree"} {
		if !s.done(id) {
			t.Errorf("%s is asked again", id)
		}
	}
}

func resumeWith(t *testing.T, name, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestWhatAResumeLeavesOutIsAsked(t *testing.T) {
	s := open(t)
	if _, err := s.AnswerText("files", resumeWith(t, "cv.txt", "Sami Exemple, Tunis\nLanguages: Arabic, English B2\nSkills: Go, Docker and PostgreSQL")); err != nil {
		t.Fatal(err)
	}
	got := waiting(s)
	if !strings.Contains(got["languages"].Missing, "how well do you speak Arabic") || !strings.Contains(got["home"].Missing, "without a permit") {
		t.Errorf("%+v", got)
	}
	if err := s.ConfirmAll(); err != nil {
		t.Fatal(err)
	}
	if s.done("languages") || s.done("home") || !s.done("skills") {
		t.Errorf("done: %v", s.state.Done)
	}
	g, err := s.Guide("languages")
	if err != nil {
		t.Fatal(err)
	}
	if f := g.Field(); !slices.Equal(f.Picked, []string{"Arabic", "English"}) {
		t.Errorf("not picked yet: %v", f.Picked)
	}
}

// keep saves what a test changed in the profile, as an earlier jobproof would have.
func keep(t *testing.T, s *Session) {
	t.Helper()
	if err := s.Profile().Save(s.Dir()); err != nil {
		t.Fatal(err)
	}
}

func TestReadingAgainKeepsWhatTheUserSaid(t *testing.T) {
	s := open(t)
	p := s.Profile()
	p.Skills, p.Degree, p.Country = []string{"Go", "Rust"}, "phd", "FR"
	p.Languages = []profile.Language{{Name: "English", Level: "B1"}}
	p.Career = []career.Entry{{Kind: career.Project, Title: "Told by hand"}, {Kind: career.Job, Title: "Old line of the same file", File: "latex.pdf"}}
	keep(t, s)
	if _, err := s.AnswerText("files", latex); err != nil {
		t.Fatal(err)
	}
	if err := s.ConfirmAll(); err != nil {
		t.Fatal(err)
	}
	if p.Skills[0] != "Go" || p.Skills[1] != "Rust" || len(p.Skills) != 16 || p.Degree != "phd" || p.Country != "FR" || p.Languages[0].Level != "B1" {
		t.Errorf("%+v", p)
	}
	if p.Career[0].Title != "Told by hand" || len(p.Career) != 7 || slices.ContainsFunc(p.Career, func(e career.Entry) bool { return strings.HasPrefix(e.Title, "Old line") }) {
		t.Errorf("career: %+v", p.Career)
	}
	if _, err := s.AnswerText("files", latex); err != nil || len(s.Waiting()) > 0 {
		t.Errorf("the same file again: %+v %v", s.Waiting(), err)
	}
}

func TestSeveralResumes(t *testing.T) {
	const text = "\nSkills: Go, Docker, PostgreSQL, Kubernetes and Terraform"
	s := open(t)
	a, b, c := resumeWith(t, "Sami_Backend_CV.txt", "Sami"+text), resumeWith(t, "CV.txt", "Sami"+text), resumeWith(t, "CV.txt", "Sami E."+text)
	if _, err := s.AnswerValues("files", []byte(`{"paths":["`+filepath.ToSlash(a)+`","`+filepath.ToSlash(b)+`","`+filepath.ToSlash(c)+`"]}`)); err != nil {
		t.Fatal(err)
	}
	r := s.Profile().Resumes
	if len(r) != 3 || r[0].Area != "backend" || r[1].Area != "general" || r[1].Name == r[2].Name {
		t.Fatalf("%+v", r)
	}
	if w := waiting(s)["resumes"]; !strings.HasPrefix(w.Sentence, "You send Sami_Backend_CV.txt for Backend, CV.txt for any job and ") {
		t.Errorf("%+v", w)
	}
	i := change(t, s, eachResume)
	asks(t, i, "Which kind of work is each resume for?")
	take(t, i, r[0].Path, "ai", r[2].Path, "cloud", done)
	if _, waits := waiting(s)["resumes"]; waits || i.Field() != nil {
		t.Errorf("%+v", i.Field())
	}
	if r := s.Profile().Resumes; r[0].Area != "ai" || r[0].Path == "" || r[2].Area != "cloud" {
		t.Errorf("%+v", r)
	}
}

func TestEntriesFromAnAgentMustBeInTheFile(t *testing.T) {
	s := open(t)
	if _, err := s.AnswerText("files", latex); err != nil {
		t.Fatal(err)
	}
	good := `{"entries":[{"kind":"job","title":"Backend Engineering Intern · Fictive Labs","from":"2026-06","to":"2026-08","lines":["Built an API in Go"],"file":"latex.pdf"},{"kind":"project","title":"Only told in the chat"}]}`
	if u, err := s.AnswerValues("career", []byte(good)); err != nil {
		t.Error(u, err)
	}
	for _, bad := range []string{
		`{"entries":[{"kind":"job","title":"Backend Engineering Intern","lines":["Led a team of 12"],"file":"latex.pdf"}]}`,
		`{"entries":[{"kind":"job","title":"Backend Intern","from":"2026-08","to":"2026-06"}]}`,
		`{"entries":[{"kind":"job","title":"Backend Intern","from":"summer"}]}`,
		`{"entries":[{"kind":"job","title":" "}]}`,
	} {
		if u, err := s.AnswerValues("career", []byte(bad)); err == nil {
			t.Errorf("accepted %s as %q", bad, u.Sentence)
		}
	}
}

type reader struct{ answer string }

func (r reader) Ask(_ context.Context, prompt, _ string) ([]byte, string, error) {
	if !strings.Contains(prompt, "Fictive Labs") {
		return nil, "", os.ErrInvalid
	}
	return []byte(r.answer), "Test AI (Two)", nil
}

func TestAnAIReadsTheResumeToo(t *testing.T) {
	s := open(t)
	if _, err := s.ReadWith(context.Background(), reader{}); err == nil {
		t.Error("read without a file")
	}
	if _, err := s.AnswerText("files", latex); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ReadWith(context.Background(), reader{"no"}); err == nil || len(s.Waiting()) == 0 {
		t.Errorf("a bad answer: %v", err)
	}
	second, err := s.ReadWith(context.Background(), reader{`{"entries":[{"kind":"job","title":"Backend Engineering Intern · Fictive Labs","dates":"June 2026 – August 2026","lines":["Built an API in Go"]}],"skills":["PostgreSQL","Cobol"],"languages":[]}`})
	if err != nil {
		t.Fatal(err)
	}
	if second.By != "Test AI (Two)" {
		t.Errorf("read by %q", second.By)
	}
	if err := s.Take(second); err != nil {
		t.Fatal(err)
	}
	if want := "Jobs: Backend Engineering Intern · Fictive Labs (June 2026 to August 2026)."; waiting(s)["career"].Sentence != want || !slices.Equal(second.Dropped, []string{"Cobol"}) {
		t.Errorf("%q, dropped %q", waiting(s)["career"].Sentence, second.Dropped)
	}
}

func TestChatFindsTheResume(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	b, err := os.ReadFile(latex)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "Sami CV.pdf"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	s := open(t)
	var out bytes.Buffer
	if _, err := s.Chat(strings.NewReader("find\n1\nyes\nyes\nyes\nno\nyes\nyes\nquit\n"), &out, Style{}); err != nil {
		t.Fatal(err)
	}
	p := s.Profile()
	if len(p.Resumes) != 1 || p.Study == nil || len(p.Languages) == 0 || p.Degree == "" || len(p.Skills) != 0 || len(p.Career) == 0 || len(p.Links) == 0 {
		t.Errorf("%+v\n%s", p, out.String())
	}
}

func TestReadTheSameFilesAgain(t *testing.T) {
	s := open(t)
	if err := s.ReadAgain(); err == nil {
		t.Error("read again without a file")
	}
	if _, err := s.AnswerText("files", latex); err != nil {
		t.Fatal(err)
	}
	if err := s.ConfirmAll(); err != nil {
		t.Fatal(err)
	}
	p := s.Profile()
	if p.Outdated() {
		t.Error("just read, and already outdated")
	}
	good := slices.Clone(p.Career)
	p.Career = append([]career.Entry{{Kind: career.Job, Title: "Cut in the middl", File: good[0].File}}, career.Entry{Kind: career.Project, Title: "Told in the chat"})
	p.Resumes[0].Reader = 0
	p.Skills = append(p.Skills, "Actions", "Juggling")
	p.Resumes = append(p.Resumes, profile.Resume{Name: "gone.pdf", Path: filepath.Join(t.TempDir(), "gone.pdf"), Area: "ai"})
	if !p.Outdated() {
		t.Fatal("an older jobproof read it")
	}
	keep(t, s)
	if err := s.ReadAgain(); err != nil {
		t.Fatal(err)
	}
	if p.Outdated() || len(p.Resumes) != 2 || p.Resumes[1].Name != "gone.pdf" {
		t.Errorf("%+v", p.Resumes)
	}
	if err := s.Refuse(); err != nil || len(s.Waiting()) != 0 || p.Career[0].Title != "Cut in the middl" {
		t.Errorf("%v, %+v", err, p.Career)
	}
	p.Resumes[0].Reader, p.Resumes[0].Skills = 0, []string{"Actions"}
	keep(t, s)
	if err := s.ReadAgain(); err != nil {
		t.Fatal(err)
	}
	if err := s.ConfirmAll(); err != nil {
		t.Fatal(err)
	}
	if n := len(p.Career); n != len(good)+1 || slices.ContainsFunc(p.Career, func(e career.Entry) bool { return e.Title == "Cut in the middl" }) {
		t.Errorf("%d entries: %+v", n, p.Career)
	}
	if slices.Contains(p.Skills, "Actions") || !slices.Contains(p.Skills, "Juggling") {
		t.Errorf("%q", p.Skills)
	}
	p.Resumes[0].Reader = 0
	keep(t, s)
	if err := s.KeepReading(); err != nil || p.Outdated() {
		t.Error(err)
	}
}
