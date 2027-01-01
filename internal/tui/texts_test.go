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
	p.env.Desk.Agents = agents
	own := filepath.Join(t.TempDir(), "backend.txt")
	if err := os.WriteFile(own, []byte("Sami Ben Ali\nsami@example.com, Tunis\n\nExperience\nBackend intern, Contoso, June 2026 - August 2026\n- Built an API in Go for 12 warehouses on PostgreSQL\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	u := p.profile()
	u.Skills = []string{"Go", "PostgreSQL", "Docker"}
	u.Career = []career.Entry{{Kind: career.Job, Title: "Backend intern, Contoso", From: "2026-06", To: "2026-08", Lines: []string{"Built an API in Go for 12 warehouses on PostgreSQL", "Packed it with Docker"}}}
	u.Resumes = []profile.Resume{{Name: "backend.txt", Area: "general", Path: own, Skills: []string{"Go", "PostgreSQL"}, Reader: career.Version}}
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
	p.do("enter", "enter", "enter")
	p.sees("Who reads it?", "“Dear Acme Hiring Team,”", "I know the name")
	p.do("down", "enter")
	p.sees("What is their name?")
	p.do("Ms Weber", "enter")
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
	p.sees("How can they reach you?", "[✓] sami@example.com", "[✓] Tunis")
	p.do("enter")
	p.sees("The letter still has a gap")
	if got := p.profile().Contact; got.Reach != "sami@example.com · Tunis" {
		t.Errorf("%+v", got)
	}
	p.do("c")
	p.sees("Copied, but there is still something to fix")
	if !strings.HasPrefix(copied, "Dear Ms Weber,\n\nI take the bus every day.") {
		t.Errorf("copied %q", copied)
	}
	p.do("n", "enter", "enter", "enter", "enter", "enter")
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
	p.sees("Codex (Big 2), from what I said here")
	p.do("down", "enter")
	p.sees("Dear Acme Hiring Team,", "At Contoso I built an API in Go for 12 warehouses", "Sami Ben Ali", "First draft by Codex (Big 2).")
	p.do("p")
	p.sees("Where each sentence comes from", "As Codex (Big 2) wrote it")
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

const topOfAnAI = `{"sentences":[{"text":"Backend Intern | Go, PostgreSQL","paragraph":1,"from":["F2"],"quote":null},{"text":"Built an API in Go for 12 warehouses.","paragraph":2,"from":["F2"],"quote":null}]}`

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
	p.sees("What goes in?", "headings of backend.txt", "[✓] Backend intern, Contoso  shows Go, Docker, PostgreSQL")
	p.do("enter")
	p.sees("Which skills do you show?", "Docker  the ad names it, and it isn't in backend.txt")
	p.do("enter")
	p.sees("How long may it be?", "Two pages at most", "One page")
	p.do("down", "enter")
	p.sees("What stands on top?", "I write them myself", "▌ Nothing")
	p.misses("An AI gets")
	p.do("enter")
	p.sees("Your resume for this job is ready", "Every line is your own", "Change it in Word", "send the Word file")
	p.do("enter")
	if !strings.HasSuffix(shown, "Sami Ben Ali - Resume - Acme.docx") {
		t.Errorf("showed %q", shown)
	}
	p.do("down", "enter")
	p.sees("What do you need for this job?", "✓ Resume to send", "made 28 Dec 2026", "Sami Ben Ali - Resume -")

	if err := os.WriteFile(shown, []byte("changed in Word"), 0o600); err != nil {
		t.Fatal(err)
	}
	p.do("esc", "w", "enter")
	p.sees("You have a resume for this job", "You changed it yourself since then", "Make a new one in its place", "Remove it")
	p.do("down", "down", "enter")
	p.sees("You changed the Word file yourself", "No, keep my file")
	p.do("enter")
	p.sees("You have a resume for this job")
	p.do("enter", "down", "enter")
	p.sees("What goes in?")
	p.do("enter", "enter")
	p.sees("▌ One page")
	p.do("enter", "enter")
	p.sees("Your resume for this job is ready")
	p.do("esc", "enter", "down", "down", "down", "enter")
	p.sees("Remove the resume for this job?", "This deletes Sami Ben Ali - Resume - Acme.docx.")
	p.do("down", "enter")
	p.sees("Removed the resume for this job", "one for this job helps")
	if left, _ := os.ReadDir(p.env.Desk.Files); len(left) != 0 {
		t.Errorf("the files stay: %v", left)
	}
}

func TestAnAIWritesTheTopOfAResume(t *testing.T) {
	ai := &fakeAgent{id: "codex", name: "Codex", answer: strings.ReplaceAll(topOfAnAI, "PostgreSQL", "Kubernetes")}
	p := applicant(t, ai)
	p.do("enter", "enter", "enter", "enter", "enter", "enter", "enter")
	p.sees("What stands on top?", "Codex (Big 2) writes them for this job", "not your name or your contact")
	p.do("up", "up", "enter")
	p.sees("On top of your resume", "Written by Codex (Big 2)", "“Kubernetes”", "I can't find this in what you told me", "▌ Change it", "All of it is true, use it")
	ai.answer = topOfAnAI
	p.do("down", "down", "enter")
	p.sees("Backend Intern | Go, PostgreSQL", "Is that right?", "▌ Yes, use it")
	p.do("down", "enter")
	p.sees("Your headline and your summary", "tab check it")
	p.do("end")
	p.send(tea.PasteMsg{Content: " Packed it with Docker."})
	p.do("esc")
	p.sees("Keep your changes?")
	p.do("down", "enter")
	p.sees("Is that right?")
	p.misses("Packed it")
	p.do("up", "enter")
	p.sees("Your resume for this job is ready. Codex (Big 2) wrote the headline and")
	p.do("esc", "enter", "down", "enter", "enter", "enter", "enter")
	p.sees("What stands on top?", "▌ Those of the resume I made before")
	p.do("esc", "esc", "esc", "esc", "esc")
	p.sees("What do you need for this job?")
}

func TestTheUserWritesTheTopOfAResume(t *testing.T) {
	p := applicant(t)
	p.do("enter", "enter", "enter", "enter", "enter", "enter", "enter", "up", "enter")
	p.sees("Your headline and your summary")
	p.send(tea.PasteMsg{Content: "Backend Intern\n\nLed a team of 40 people."})
	p.do("tab")
	p.sees("“40”", "What now?")
	p.do("esc")
	p.sees("What stands on top?")
	p.do("enter")
	p.sees("Your headline and your summary")
	p.do("tab")
	p.do("down", "enter")
	p.sees("Your resume for this job is ready")
}

func TestTheContactInTheAd(t *testing.T) {
	p := applicant(t)
	p.track(check.Pasted{Text: vans + "\nYour contact: Ms Clara Weber, HR", Title: "Data Intern", Company: "Fabrikam", Location: "Leipzig, Germany", SeenOpen: true})
	p.open()
	p.do("down", "enter", "w", "down", "enter", "enter", "I take the bus every day", "enter", "enter", "enter")
	p.sees("Who reads it?", "The ad names this contact", "▌ Ms Weber", "“Dear Fabrikam Hiring Team,”")
	p.do("enter")
	p.sees("Dear Ms Weber,")
}

func TestThingsForLettersInTheProfile(t *testing.T) {
	p := applicant(t, &fakeAgent{id: "one", name: "First AI"})
	long := strings.Repeat("long", 20)
	p.env.Desk.Files, p.env.Desk.Spare = filepath.Join(p.env.Dir, long, "usual"), filepath.Join(p.env.Dir, long, "spare")
	p.open()
	p.do("p", "up")
	p.sees("▌ Folder", "Own text", "With a text of your own", "Contact")
	p.do("enter")
	p.sees("Where do your letters and resumes go?", "The usual one", filepath.Join("long", "usual"), "In your home", filepath.Join("long", "spare"))
	p.do("down", "enter")
	p.sees("Saved.")
	if got := p.profile().Folder; got != p.env.Desk.Spare {
		t.Errorf("%q", got)
	}
	mine := filepath.Join(p.env.Dir, "mine")
	p.do("enter", "down", "enter")
	p.sees("Which folder?")
	p.do(mine, "enter")
	if got := p.profile().Folder; got != mine {
		t.Errorf("%q", got)
	}

	p.do("up", "enter")
	p.sees("Do you have a text that you wrote yourself?", "It takes no fact from it")
	p.do("enter", "Too short", "tab")
	p.sees("This is too short to show how you write")
	p.send(tea.PasteMsg{Content: strings.Repeat(" I count the buses every day.", 10)})
	p.do("tab")
	p.sees("Saved.", "“Too short I count the buses")
	p.do("enter", "down", "down", "enter")
	p.sees("None. With a text of your own")

	p.do("up", "enter")
	p.sees("What is your name?", "Sami Ben Ali")
	p.do("enter")
	p.sees("How can they reach you?", "[✓] sami@example.com", "[✓] Tunis")
	p.do("down", "space", "+49 30 1234567", "enter", "enter")
	p.sees("Sami Ben Ali · sami@example.com · +49 30 1234567")
}

func TestAnOlderReadingIsOfferedAgain(t *testing.T) {
	p := applicant(t)
	u := p.profile()
	u.Resumes[0].Reader = 0
	u.Career[0].Title, u.Career[0].File = "Backend", "backend.txt"
	if err := u.Save(p.env.Dir); err != nil {
		t.Fatal(err)
	}
	p.open()
	p.sees("Shall I read your resume files again?", "esc later")
	p.do("esc")
	p.open()
	p.do("enter")
	p.sees("Here is what I found", "None of it. Keep what I have", "esc later")
	p.do("esc")
	p.open()
	p.sees("Here is what I found")
	p.do("down", "enter")
	p.sees("Nothing has changed.")
	p.open()
	p.misses("Here is what I found")
	p.misses("Shall I read")
}

func TestATinyScreenStillFits(t *testing.T) {
	p := applicant(t)
	p.send(tea.WindowSizeMsg{Width: 60, Height: 16})
	p.do("down", "enter", "enter", "Because", "enter", "enter", "enter", "enter", "end", "e", "esc", "t", "esc", "p")
}
