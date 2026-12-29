package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/DalyChouikh/jobproof/internal/career"
	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/profile"
)

const vans = `At Acme we plan the routes of 4,000 delivery vans a day.
You write services in Go that calculate routes for our drivers.
You need Go, Docker and PostgreSQL. Kubernetes is a must.
Our office is in Leipzig and we speak English. The internship takes 6 months.`

const letterOfAnAI = `{"sentences":[{"text":"I take the bus every day.","paragraph":1,"from":["W1"],"quote":null},{"text":"At Contoso I built an API in Go for 12 warehouses.","paragraph":2,"from":["F2"],"quote":null}]}`

// applicant has a job that fits, and one resume that leaves out Docker.
func applicant(t *testing.T, agents ...check.Agent) *person {
	t.Helper()
	p := sitDown(t, true)
	p.env.Agents = agents
	own := filepath.Join(t.TempDir(), "backend.txt")
	if err := os.WriteFile(own, []byte("Sami Ben Ali\nsami@example.com, Tunis\n\nExperience\nBackend intern, Contoso, June 2026 - August 2026\n- Built an API in Go for 12 warehouses on PostgreSQL\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	u := p.profile()
	u.Skills = []string{"Go", "PostgreSQL", "Docker"}
	u.Career = []career.Entry{{Kind: career.Job, Title: "Backend intern, Contoso", From: "2026-06", To: "2026-08", Lines: []string{"Built an API in Go for 12 warehouses on PostgreSQL", "Packed it with Docker"}}}
	u.Resumes = []profile.Resume{{Name: "backend.txt", Area: "general", Path: own, Skills: []string{"Go", "PostgreSQL"}}}
	if err := u.Save(p.env.Dir); err != nil {
		t.Fatal(err)
	}
	p.track(check.Pasted{Text: vans, Title: "Backend Intern", Company: "Acme", Location: "Leipzig, Germany", SeenOpen: true})
	p.do("enter", "w")
	return p
}

func TestWriteALetterYourself(t *testing.T) {
	var copied string
	p := applicant(t)
	p.env.Copy = func(s string) error { copied = s; return nil }
	p.open()
	p.do("enter", "w")
	p.sees("What do you need for this job?", "Resume to send", "one for this job helps", "Cover letter", "Answer to a question in the form")
	p.do("down", "enter")
	p.sees("What is your name?", "Sami Ben Ali", "give it to no AI")
	p.do("enter")
	p.sees("Why do you want this job?")
	p.do("I take the bus every day", "enter")
	p.sees("What do you want to talk about?", "[✓] Backend intern, Contoso")
	p.do("enter")
	p.sees("What should they know that your resume doesn't say?")
	p.do("esc", "esc")
	p.sees("Why do you want this job?", "I take the bus every day")
	p.do("enter", "enter", "enter", "Ms Weber", "enter")
	p.sees("Cover letter", "to fix", "Dear Ms Weber", "I take the bus every day")
	p.do("e")
	p.sees("Dear Ms Weber", "tab save and check")
	p.do("end")
	p.send(tea.PasteMsg{Content: "\n\nI led a team of 40 people."})
	p.do("esc")
	p.sees("Keep your changes?")
	p.do("enter")
	p.sees("Saved and checked again")
	p.do("t")
	p.sees("Which of these are true?")
	p.do("esc", "f")
	p.sees("How can they reach you?", "sami@example.com")
	p.do("enter")
	p.sees("The letter still has a gap")
	p.do("c")
	p.sees("Copied, but there is still something to fix")
	if !strings.HasPrefix(copied, "Dear Ms Weber,\n\nI take the bus every day.") {
		t.Errorf("copied %q", copied)
	}
	p.do("n", "enter", "enter", "enter", "enter")
	p.sees("You have this text already. Replace it?")
	p.do("enter", "pgdown")
	p.sees("I led a team of 40 people")
	p.do("esc")
	p.sees("✓ Cover letter")
	p.do("enter", "x", "down", "enter")
	p.sees("Removed")
	p.misses("✓ Cover letter")
}

func TestAnAIWritesTheFirstDraft(t *testing.T) {
	ai := &fakeAgent{id: "codex", name: "Codex", answer: letterOfAnAI}
	p := applicant(t, ai)
	p.do("down", "enter", "enter", "I take the bus every day", "enter", "enter", "enter", "enter")
	p.sees("Who writes the first draft?", "It doesn't get your name or your", "I do. Show me my facts")
	p.do("down", "enter")
	p.sees("At Contoso I built an API in Go for 12 warehouses", "Sami Ben Ali")
	p.do("p")
	p.sees("Where each sentence comes from", "As Codex wrote it")
	p.do("esc", "f", "enter")
	p.sees("Your letter is ready", "Sami Ben Ali - Cover letter - Acme.docx", "I found no Chrome or Edge that can make a PDF")
	p.do("enter", "n")
	p.sees("Why do you want this job?", "I take the bus every day")
}

func TestAnAIThatFailsLeavesTheAnswers(t *testing.T) {
	p := applicant(t, &fakeAgent{id: "codex", name: "Codex", answer: "{}"})
	p.do("down", "enter", "enter", "I take the bus every day", "enter", "enter", "enter", "enter", "down", "enter")
	p.sees("Who writes the first draft?")
	p.do("esc", "esc", "esc", "esc")
	p.sees("I take the bus every day")
}

func TestAnswerAFormQuestion(t *testing.T) {
	p := applicant(t)
	p.do("down", "down", "enter", "enter")
	p.sees("What does the form ask?")
	p.send(tea.PasteMsg{Content: "Tell us about a project\nyou are proud of."})
	p.do("enter")
	p.sees("How long may the answer be?")
	p.do("a page", "enter")
	p.sees("write 250 words or 1000 characters")
	p.do("backspace", "backspace", "backspace", "backspace", "backspace", "backspace", "50 words", "enter", "enter", "The bus never came on time", "enter")
	p.sees("“Tell us about a project you are proud", "The bus never came on time")
	p.do("esc")
	p.sees("✓ “Tell us about a project", "  Answer to a question in the form")
}

func TestAResumeForOneJob(t *testing.T) {
	p := applicant(t)
	var shown string
	p.env.Show = func(link string) error { shown = link; return nil }
	p.open()
	p.do("enter", "w", "enter")
	p.sees("Make a resume for this job?", "Docker", "Yes, from the lines of my own resume", "Open my own file")
	p.do("enter", "enter")
	p.sees("How can they reach you?")
	p.do("enter")
	p.sees("What goes in?", "[✓] Backend intern, Contoso  shows Go, Docker, PostgreSQL")
	p.do("enter")
	p.sees("Which skills do you show?", "Docker  not in backend.txt")
	p.do("enter")
	p.sees("Your resume for this job is ready", "Every line is your own", "Change it in Word")
	p.do("enter")
	if !strings.HasSuffix(shown, "Sami Ben Ali - Resume - Acme.docx") {
		t.Errorf("showed %q", shown)
	}
	p.do("down", "enter")
	p.sees("What do you need for this job?", "✓ Resume to send", "made 28 Dec 2026", "Sami Ben Ali - Resume -")
	p.do("enter")
	p.sees("Make another resume for this job?")
}

func TestATinyScreenStillFits(t *testing.T) {
	p := applicant(t)
	p.send(tea.WindowSizeMsg{Width: 60, Height: 16})
	p.do("down", "enter", "enter", "Because", "enter", "enter", "enter", "enter", "end", "e", "esc", "t", "esc", "p")
}
