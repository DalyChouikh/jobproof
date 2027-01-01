package tui

import (
	"errors"
	"testing"

	"github.com/DalyChouikh/jobproof/internal/check"
)

func TestSetUpAnotherAI(t *testing.T) {
	other := &fakeAgent{id: "two", name: "Second AI", missing: true, answer: `{"works":true}`}
	p := withAgents(t, &fakeAgent{id: "one", name: "First AI", state: check.Untold}, other)
	copied := ""
	p.env.Copy = func(text string) error { copied = text; return nil }
	p.open()
	p.do("p")
	p.pick("AI")
	p.sees("First AI (Big 2)  Installed", "Second AI  Not installed. Needs: An account")
	p.do("down", "enter")
	p.sees("Set up Second AI", "1. Open a terminal.", "get two", "two login", "i copy the install line")
	if p.do("i"); copied != "get two" {
		t.Errorf("copied %q", copied)
	}
	p.do("esc")
	p.sees("Which AI should read the jobs?")
	other.missing, other.state = false, check.SignedOut
	p.do("down", "enter", "enter")
	p.sees("Second AI (Big 2)  Not signed in")
	p.do("down", "enter")
	p.sees("Set up Second AI", "sign in.")
	p.misses("get two")
	if p.do("s"); copied != "two login" {
		t.Errorf("copied %q", copied)
	}
	other.state = check.Ready
	p.do("enter")
	p.sees("Second AI (Big 2)  Ready")

	other.err = errors.New("your plan has no messages left")
	p.do("down", "enter", "enter", "enter")
	p.sees("Shall I test Second AI (Big 2)?")
	p.do("enter")
	p.sees("Your plan has no messages left.", "Which AI should read the jobs?")
	other.err = nil
	p.do("enter", "enter", "enter", "enter")
	p.sees("Second AI (Big 2) works. It answered in 1 second. Saved.", "What you told me")
}
