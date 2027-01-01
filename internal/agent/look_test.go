package agent

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/DalyChouikh/jobproof/internal/check"
)

const (
	claudeNames = `{"type":"system"}
{"type":"control_response","response":{"response":{"account":{"email":"sami@example.com"},"models":[{"value":"default","resolvedModel":"claude-opus-5-6","displayName":"Default","description":"Opus 5.6 · For complex work"},{"value":"sonnet","resolvedModel":"claude-sonnet-5-6","displayName":"Sonnet","description":"Sonnet 5.6 · Most efficient for simpler tasks"},{"value":"opus","resolvedModel":"claude-opus-5-6[1m]","displayName":"Opus","description":"Opus 5.6 · For complex work · Uses credits"}]}}}
`
	codexNames = `{"models":[
		{"slug":"gpt-6.2-sol","description":"Fast, go-to model.","visibility":"list","priority":2,"upgrade":null},
		{"slug":"gpt-6.3-astra","description":"Our most capable model.","visibility":"list","priority":1},
		{"slug":"gpt-5-old","description":"Old.","visibility":"list","priority":9,"upgrade":{"model":"gpt-6.3-astra"}},
		{"slug":"gpt-inner","description":"Hidden.","visibility":"hide","priority":3}]}`
	copilotHelp = "`logLevel`:\n\n    - \"none\"\n\n`model`: the model to use\n    - \"claude-sonnet-5.5\"\n    - \"gpt-6.1-sol\"\n\n`theme`:\n    - \"dark\"\n"
)

func TestTheProgramNamesItsModels(t *testing.T) {
	for name, c := range map[string]struct {
		agent *Agent
		env   map[string]string
		want  []string // the first one is the usual one
	}{
		"claude":               {claude, map[string]string{"FAKE_OUT": claudeNames}, []string{"Opus 5.6: For complex work. Uses credits", "Sonnet 5.6: Most efficient for simpler tasks", "The one that Claude Code suggests:"}},
		"codex":                {codex, map[string]string{"FAKE_DEBUG": codexNames, "FAKE_ERR": "WARNING: x"}, []string{"GPT-6.3 Astra: Our most capable model", "GPT-6.2 Sol: Fast, go-to model", "The one that Codex suggests:"}},
		"opencode":             {opencode, map[string]string{"FAKE_MODELS": "opencode/big-pickle\nanthropic/claude-sonnet-5-6\n"}, []string{"The one set in OpenCode:", "Big Pickle: from opencode", "Claude Sonnet 5.6: from anthropic"}},
		"antigravity":          {antigravity, map[string]string{"FAKE_MODELS": "gemini-4-neon-high  Gemini Neon (High)\n"}, []string{"The one set in Antigravity:", "Gemini Neon (High):"}},
		"copilot":              {copilot, map[string]string{"FAKE_HELP": copilotHelp}, []string{"The one that Copilot picks:", "Claude Sonnet 5.5:", "GPT-6.1 Sol:"}},
		"copilot on Windows":   {copilot, map[string]string{"FAKE_HELP": strings.ReplaceAll(copilotHelp, "\n", "\r\n")}, []string{"The one that Copilot picks:", "Claude Sonnet 5.5:", "GPT-6.1 Sol:"}},
		"a program that fails": {codex, map[string]string{"FAKE_DEBUG": "oops"}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			defer c.agent.named.Store(nil)
			before := c.agent.Models()
			installAlone(t, c.agent, c.env)
			state := c.agent.Look(context.Background())
			if want := map[*Agent]check.Readiness{copilot: check.Untold}[c.agent]; want == "" && state != check.Ready || want != "" && state != want {
				t.Errorf("it is %q", state)
			}
			got := c.agent.Models()
			if c.want == nil {
				if !slices.Equal(got, before) {
					t.Errorf("%+v, want what jobproof knew", got)
				}
				return
			}
			var names []string
			for i, m := range got {
				names = append(names, strings.TrimSpace(m.Name+": "+m.About))
				if m.Usual != (i == 0) {
					t.Errorf("%+v at %d", m, i)
				}
			}
			if !slices.Equal(names, c.want) {
				t.Errorf("%q, want %q", names, c.want)
			}
		})
	}
}

func TestSignedOutProgramsAreNotAskedForModels(t *testing.T) {
	log := installAlone(t, claude, map[string]string{"FAKE_STATUS": "1", "FAKE_OUT": claudeNames})
	if state := claude.Look(context.Background()); state != check.SignedOut || claude.named.Load() != nil {
		t.Errorf("%q, %+v", state, claude.Models())
	}
	if _, err := os.Stat(log); err == nil {
		t.Error("it was asked for its models")
	}
}

func TestSetupForEverySystem(t *testing.T) {
	for _, a := range All() {
		for _, system := range []string{"windows", "darwin", "linux"} {
			how := a.setupOn(system)
			if how.Needs == "" || how.Open == "" || how.Install == "" || how.SignIn == "" || !strings.HasPrefix(how.Page, "https://") {
				t.Errorf("%s on %s: %+v", a.Name(), system, how)
			}
			if steps := how.Steps(check.Missing); len(steps) != 3 || steps[1].Line != how.Install || steps[2].Line != how.SignIn {
				t.Errorf("%+v", steps)
			}
		}
	}
}
