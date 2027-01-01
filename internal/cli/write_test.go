package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DalyChouikh/jobproof/internal/check"
)

const vans = `At Acme we plan the routes of 4,000 delivery vans a day.
You write services in Go that calculate routes for our drivers.
You need Go, Docker and Kubernetes.
Our office is in Leipzig and we speak English. The internship takes 6 months.`

type helper struct{ answer, prompt string }

func (h *helper) ID() string      { return "codex" }
func (h *helper) Name() string    { return "Codex" }
func (h *helper) Installed() bool { return true }
func (h *helper) Caution() string { return "" }
func (h *helper) Models() []check.Model {
	return []check.Model{{ID: "gpt-6.3-astra", Name: "GPT-6.3 Astra", Usual: true}}
}

func (h *helper) Look(context.Context) check.Readiness { return check.Ready }
func (h *helper) Setup() check.Setup {
	return check.Setup{Needs: "An account", Install: "get it", SignIn: "sign in"}
}
func (h *helper) Ask(_ context.Context, _, prompt, _ string) (*check.Answer, error) {
	h.prompt = prompt
	return &check.Answer{Text: []byte(h.answer)}, nil
}

// apply has one checked job, number 1.
func apply(t *testing.T) *run {
	t.Helper()
	r := start(t)
	r.setup()
	r.app.Files = filepath.Join(t.TempDir(), "files")
	r.data(vans, "check", "--text", "-", "--title", "Backend Intern", "--company", "Acme", "--location", "Leipzig, Germany", "--open")
	return r
}

func has(t *testing.T, got string, wanted ...string) {
	t.Helper()
	for _, w := range wanted {
		if !strings.Contains(got, w) {
			t.Errorf("%q isn't in:\n%s", w, got)
		}
	}
}

func TestAnAgentWritesALetterFromFacts(t *testing.T) {
	r := apply(t)
	first := r.data("", "write", "1", "letter")
	if first["ask_user"] == nil || first["skills_the_user_lacks"] == nil {
		t.Errorf("%v", first)
	}
	asked := r.data("", "write", "1", "letter", "--why", "I take the bus every day", "--use", "Queue Watcher")
	next := asked["next_step"].(map[string]any)
	if asked["ask_user"] != nil || next["send"] != "jobproof write 1 letter --draft - --json" || !strings.Contains(next["ad"].(string), "delivery vans") {
		t.Errorf("%v", asked)
	}
	bad := r.data(`{"sentences":[{"text":"I take the bus every day.","paragraph":1,"from":["W1"],"quote":null},{"text":"I know Kubernetes well.","paragraph":2,"from":[],"quote":null}]}`, "write", "1", "letter", "--draft", "-")
	if len(bad["to_fix"].([]any)) == 0 || bad["next_step"] != nil {
		t.Errorf("%v", bad)
	}
	const good = `{"sentences":[{"text":"I take the bus every day.","paragraph":1,"from":["W1"],"quote":null},{"text":"Queue Watcher is a command-line tool that I wrote in Go.","paragraph":2,"from":["F2"],"quote":null}]}`
	has(t, r.do(good, 1, "write", "1", "letter", "--draft", "-"), "Add --new to replace it")
	fixed := r.data(good, "write", "1", "letter", "--draft", "-", "--new")
	if n := len(fixed["to_fix"].([]any)); n != 1 { // the name
		t.Errorf("%d findings: %v", n, fixed["to_fix"])
	}
	has(t, r.do("", 1, "write", "1", "letter", "--file"), "Tell me once", "--name")
	has(t, r.do("", 1, "write", "1", "letter", "--file", "--name", "Sami Ben Ali", "--reach", "sami@example.com"), "still has a gap")
	mine := strings.Replace(fixed["text"].(string), "[Your name]", "Sami Ben Ali", 1)
	made := r.data(mine, "write", "1", "letter", "--text", "-", "--file")
	if len(made["to_fix"].([]any)) != 0 || !strings.HasSuffix(made["files"].(map[string]any)["word"].(string), "Sami Ben Ali - Cover letter - Acme.docx") {
		t.Errorf("%v", made)
	}
	list := r.data("", "write", "1")
	if texts := list["texts"].([]any); len(texts) != 1 {
		t.Errorf("%v", texts)
	}
	has(t, r.do("", 0, "write", "1", "letter", "--remove"), "Removed.")
	if left, _ := os.ReadDir(r.app.Files); len(left) != 0 {
		t.Errorf("the files stay: %v", left)
	}
}

func TestWriteForPeople(t *testing.T) {
	r := apply(t)
	has(t, r.do("", 0, "write", "1"), "Backend Intern · Acme", "Resume: ", "jobproof write 1 letter", "Email to withdraw your application")
	has(t, r.do("", 2, "write", "1", "thanks"), "I need a sentence about something you talked about: add --say")
	has(t, r.do("", 2, "write", "1", "answer"), "add --question")
	has(t, r.do("", 2, "write", "1", "poem"), "use one of: letter")
	has(t, r.do("", 2, "write", "1", "letter", "--in", "Dutch"), "English, French, German, Spanish")
	has(t, r.do("", 2, "write"), "Which job?")
	has(t, r.do("", 0, "write", "1", "thanks", "--say", "I liked how you test new routes at night", "--to", "Ms Weber", "--name", "Sami Ben Ali"),
		"Subject:", "Dear Ms Weber", "I liked how you test new routes at night.", "Sami Ben Ali", "Tips:", "I never send anything")
	has(t, r.do("", 0, "write", "1", "thanks", "--in", "de"), "Ms Weber", "I liked how you test new routes at night.")
	has(t, r.do("I led a team of 40 people.", 0, "write", "1", "answer", "--question", "What are you proud of?", "--limit", "5 words", "--text", "-"), "Fix this before it goes out", "“40”")
	r.do("", 0, "write", "1", "answer", "--true", "40")
	has(t, r.do("", 0, "write", "1"), "You have:", "✓ answer “What are you proud of?”, 28 Dec 2026", "✓ thanks")
}

func TestTheirOwnAIWritesADraft(t *testing.T) {
	r := apply(t)
	h := &helper{answer: `{"sentences":[{"text":"I take the bus every day.","paragraph":1,"from":["W1"],"quote":null}]}`}
	r.app.Agents = []check.Agent{h}
	r.do("", 0, "write", "1", "letter", "--name", "Sami Ben Ali", "--reach", "sami@example.com")
	has(t, r.do("", 0, "write", "1", "letter", "--why", "I take the bus every day", "--ai=codex"), "Dear Acme Hiring Team,", "I take the bus every day.", "Kind regards", "First draft by Codex (GPT-6.3 Astra).")
	for _, secret := range []string{"Sami", "sami@example.com"} {
		if strings.Contains(h.prompt, secret) {
			t.Errorf("the AI got %q", secret)
		}
	}
	has(t, r.do("", 2, "write", "1", "decline", "--ai"), "needs no AI")
}

func TestAnswersAsData(t *testing.T) {
	r := apply(t)
	got := r.data(`{"why":"I can't say \"no\" to maps","use":["Queue Watcher"],"to":"Ms Weber","language":"english","confirmed":["Kubernetes"]}`, "write", "1", "letter", "--order", "-", "--to", "Mr Weber")
	has(t, got["text"].(string), `I can't say "no" to maps.`, "Dear Mr Weber", "[Queue Watcher:")
	r.do("I know Kubernetes.", 0, "write", "1", "letter", "--text", "-")
	has(t, r.do("", 0, "write", "1", "letter"), "“Kubernetes”: The ad names it")
	has(t, r.do(`{"reason":"x"}`, 2, "write", "1", "letter", "--order", "-"), "I can't read these answers")
}

func TestResumeForOneJob(t *testing.T) {
	r := apply(t)
	has(t, r.do("", 0, "resume", "1"), "A resume for this job would have, in the order of word.docx:", "Queue Watcher", "jobproof resume 1 --make")
	has(t, r.do("", 1, "resume", "1", "--make"), "Tell me once", "--reach")
	made := r.data("", "resume", "1", "--make", "--name", "Sami Ben Ali", "--reach", "sami@example.com", "--use", "Queue Watcher", "--skill", "Go")
	word := made["files"].(map[string]any)["word"].(string)
	if _, err := os.Stat(word); err != nil || filepath.Base(word) != "Sami Ben Ali - Resume - Acme.docx" {
		t.Errorf("%s: %v", word, err)
	}
	about := r.data("", "resume", "1")["resume"].(map[string]any)
	if m, _ := about["made_for_this_job"].(map[string]any); m["file"] != filepath.Base(word) || about["new_one_helps"] != false {
		t.Errorf("%v", about)
	}
	has(t, r.do("", 0, "write", "1"), "You made one for this job on 28 Dec 2026")
	has(t, r.do("", 1, "resume", "1", "--make"), "You have a resume for this job from 28 Dec 2026", "Add --replace")
	has(t, r.do("", 1, "resume", "1", "--make", "--replace", "--skill", "Rust"), "isn't in your profile")
	has(t, r.do("", 1, "resume", "1", "--make", "--replace", "--use", "Moon landing"), "There is no")
	has(t, r.do("", 2, "resume", "1", "--make", "--pages", "3"), "one page or two")
	if err := os.WriteFile(word, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	has(t, r.do("", 1, "resume", "1", "--make"), "you changed it yourself")
	r.data("", "resume", "1", "--make", "--replace")
	if err := os.WriteFile(filepath.Join(r.app.Files, filepath.Base(word)), []byte("mine again"), 0o600); err != nil {
		t.Fatal(err)
	}
	has(t, r.do("", 1, "resume", "1", "--remove"), "You changed the Word file yourself", "--yes")
	has(t, r.do("", 0, "resume", "1", "--remove", "--yes"), "Removed.")
	if left, _ := os.ReadDir(r.app.Files); len(left) != 0 {
		t.Errorf("the files stay: %v", left)
	}
	has(t, r.do("", 1, "resume", "1", "--remove"), "There is no file for this job")
}

func TestTheTopOfAResume(t *testing.T) {
	r := apply(t)
	h := &helper{answer: `{"sentences":[{"text":"Backend Developer | Go","paragraph":1,"from":["F1"],"quote":null},{"text":"Wrote a command-line tool in Go.","paragraph":2,"from":["F2"],"quote":null}]}`}
	r.app.Agents = []check.Agent{h}
	r.do("", 0, "write", "1", "letter", "--name", "Sami Ben Ali", "--reach", "sami@example.com")
	plan := r.data("", "resume", "1")["headline_and_summary"].(map[string]any)
	if len(plan["facts"].([]any)) == 0 || len(plan["rules"].([]any)) == 0 || !strings.Contains(plan["send"].(string), "--headline") {
		t.Errorf("%v", plan)
	}
	has(t, r.do("", 1, "resume", "1", "--make", "--headline", "Kubernetes Expert", "--summary", "Wrote a tool in Go."), "can't prove", "“Kubernetes”", "“Expert”", "--true")
	made := r.data("", "resume", "1", "--make", "--headline", "Kubernetes Fan", "--summary", "Wrote a tool in Go.", "--true", "Kubernetes")
	if used := made["used"].(map[string]any); used["headline"] != "Kubernetes Fan" {
		t.Errorf("%v", made)
	}
	has(t, r.do("", 0, "resume", "1", "--make", "--replace", "--ai"), "Codex (GPT-6.3 Astra) wrote this from your facts", "Backend Developer | Go")
	h.answer = strings.ReplaceAll(h.answer, "Go", "Kubernetes")
	has(t, r.do("", 0, "resume", "1", "--make", "--replace", "--ai"), "and I didn't use them, because the headline or the summary says something I can't prove", "“Kubernetes”")
}
