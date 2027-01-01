package tui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/DalyChouikh/jobproof/internal/check"
)

func atHome(t *testing.T, files ...string) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	for _, name := range files {
		b, err := os.ReadFile(filepath.Join("..", "document", "testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(home, "Downloads"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, "Downloads", "CV "+name), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return home
}

func TestSetupStartsFromTheResume(t *testing.T) {
	atHome(t, "latex.pdf")
	p := sitDown(t, false)
	p.do("enter")
	p.sees("Which of these are your resumes?", "CV latex.pdf", "Downloads")
	p.do("space", "enter")
	p.sees("Here is what I found", "✓ School", "✓ Languages", "✓ Skills", "✓ Experience", "▌ Everything is right, save it")
	if len(p.profile().Skills) > 0 {
		t.Error("saved before the yes")
	}
	p.do("up", "up")
	p.sees("Jobs: Backend Engineering Intern", "Projects: Queue Watcher")
	p.do("enter")
	p.sees("Which jobs, projects and studies can you show?", "[✓] job: Backend Engineering Intern")
	p.do("space", "enter")
	p.sees("Here is what I found")
	p.misses("Experience")
	p.do("enter")
	p.sees("What are you looking for?")
	u := p.profile()
	if len(u.Career) != 5 || u.Study == nil || len(u.Skills) != 15 || len(u.Links) != 2 {
		t.Errorf("%+v", u)
	}
	p.do("enter", "space", "enter", "space", "enter", "february", "enter", "april", "enter", "enter", "enter", "enter")
	p.sees("Is there anything you never want?")
	p.do("enter")
	p.sees("Where do you live?")
	p.do("tunis", "enter", "enter")
	p.sees("Does your degree require this internship?") // the study is known
}

func TestWhatIsFoundCanBeAskedOneByOne(t *testing.T) {
	atHome(t, "latex.pdf")
	p := sitDown(t, false)
	p.do("enter", "space", "enter", "esc")
	p.sees("What are you looking for?", "Nothing saved yet")
	if len(p.profile().Skills) > 0 {
		t.Error("saved without a yes")
	}
	p.do("enter", "space", "enter")
	p.sees("Where do you want to work?")
}

func TestAFileThatCannotBeRead(t *testing.T) {
	home := atHome(t)
	p := sitDown(t, false)
	p.do("enter")
	p.sees("I found no file that is named like a resume")
	p.do("/nowhere/cv.pdf", "enter", "enter")
	p.sees("There is no file at")
	if _, err := os.Stat(filepath.Join(p.env.Dir, "profile.yaml")); err == nil || home == "" {
		t.Error("saved a file that isn't there")
	}
}

func TestAnAIReadsTheResumeAfterAYes(t *testing.T) {
	atHome(t, "latex.pdf")
	ai := &fakeAgent{id: "one", name: "Test AI", answer: `{"entries":[{"kind":"job","title":"Backend Engineering Intern · Fictive Labs","dates":"June 2026 – August 2026","lines":["Built an API in Go"]},{"kind":"job","title":"Head of Everything","dates":null,"lines":[]}],"skills":["PostgreSQL"],"languages":[]}`}
	p := sitDown(t, false)
	p.env.Desk.Agents = []check.Agent{ai}
	p.open()
	p.do("enter", "space", "enter")
	p.sees("let an AI read it too")
	p.do("down", "enter")
	p.sees("May an AI read your resume?", "No, keep the resume on this computer")
	p.do("enter")
	if ai.asked > 0 {
		t.Fatal("the resume was sent without a yes")
	}
	p.sees("Here is what I found")
	p.do("enter", "down", "enter")
	p.sees("Let Test AI (Big 2) read your resume?", "Read this about Test AI first.")
	if ai.asked > 0 {
		t.Fatal("the resume was sent before the warning")
	}
	p.do("down", "enter")
	p.sees("Test AI (Big 2) read it too. I dropped 1 of its claims", "Head of Everything")
	if ai.asked != 1 {
		t.Errorf("asked %d times", ai.asked)
	}
	p.do("enter")
	if u := p.profile(); len(u.Career) != 1 || u.Career[0].From != "2026-06" {
		t.Errorf("%+v", u.Career)
	}
}

func TestOneBadFileKeepsTheOthersPicked(t *testing.T) {
	home := atHome(t, "latex.pdf")
	if err := os.WriteFile(filepath.Join(home, "Downloads", "CV broken.pdf"), []byte("%PDF-1.7 broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	p := sitDown(t, false)
	p.do("enter", "space", "down", "space", "enter")
	p.sees("Which of these are your resumes?", "“CV broken.pdf” isn't a working PDF file", "[✓] CV latex.pdf")
}

func TestAnEarlierProfileIsKept(t *testing.T) {
	atHome(t, "latex.pdf")
	p := sitDown(t, true)
	s, err := p.env.setup()
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Redo("files"); err != nil {
		t.Fatal(err)
	}
	p.open()
	p.sees("answers and your jobs are kept", "Where is your resume?")
	p.do("enter", "space", "enter")
	p.sees("Here is what I found", "English (B2), French (B1)")
	p.do("enter")
	if u := p.profile(); u.Study.School != "ISSAT Sousse" || u.Start.From == "" || len(u.Skills) < 15 {
		t.Errorf("%+v", u)
	}
}
