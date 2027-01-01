package agent

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"uuid"

	"github.com/DalyChouikh/jobproof/internal/check"
)

// claudeAlone keeps the user's tools, settings and history out of it.
var claudeAlone = []string{"--safe-mode", "--tools", "", "--strict-mcp-config", "--no-session-persistence"}

var claude = &Agent{
	id: "claude", name: "Claude Code", program: "claude",
	caution: "Anthropic asks other programs to use an API key. It isn't clear from its rules if they may start your Claude Code with a Pro or Max plan, so this choice is yours.",
	models: []check.Model{
		{ID: "claude-opus-5-6", Name: "Opus 5.6", Usual: true}, {ID: "claude-sonnet-5-6", Name: "Sonnet 5.6"}, {ID: "claude-haiku-5-5", Name: "Haiku 5.5"},
		{ID: "claude-fable-5-2", Name: "Fable 5.2"}, {ID: check.OwnChoice, Name: "The one that Claude Code suggests"},
	},
	setup: check.Setup{Needs: "A paid Claude plan", Page: "https://code.claude.com/docs/en/setup", SignIn: "claude auth login"},
	install: map[string]string{
		"windows": "irm https://claude.ai/install.ps1 | iex",
		"linux":   "curl -fsSL https://claude.ai/install.sh | bash",
	},
	loginCheck: []string{"auth", "status"},
	listModels: claudeModels,
	command: func(q question) (*command, error) {
		fewRetries := "CLAUDE_CODE_MAX_RETRIES=2" // it would retry for minutes, with nothing to show
		args := append([]string{"-p", "--output-format", "json", "--json-schema", q.schema, "--system-prompt", role}, claudeAlone...)
		return &command{args: withModel(args, q.model), env: []string{fewRetries}, prompt: q.prompt}, nil
	},
	usedModel: func(out []byte, asked string) string {
		var r struct {
			Models map[string]struct {
				Written int `json:"outputTokens"`
			} `json:"modelUsage"`
		}
		_ = json.Unmarshal(out, &r)
		if _, ok := r.Models[asked]; ok {
			return asked
		}
		used := ""
		for _, id := range slices.Sorted(maps.Keys(r.Models)) {
			if used == "" || r.Models[id].Written > r.Models[used].Written {
				used = id
			}
		}
		return used
	},
	answer: func(out []byte) ([]byte, string) {
		var r struct {
			Failed     bool            `json:"is_error"`
			Result     string          `json:"result"`
			Structured json.RawMessage `json:"structured_output"`
		}
		if json.Unmarshal(out, &r) != nil {
			return nil, ""
		}
		if r.Failed {
			return nil, shorten(r.Result)
		}
		if len(r.Structured) > 0 && string(r.Structured) != "null" {
			return r.Structured, ""
		}
		return []byte(r.Result), ""
	},
}

func withModel(args []string, model string) []string {
	if model == "" {
		return args
	}
	return append(args, "--model", model)
}

var codex = &Agent{
	id: "codex", name: "Codex", program: "codex",
	models: []check.Model{
		{ID: "gpt-6.3-astra", Name: "GPT-6.3 Astra", Usual: true}, {ID: "gpt-6.2-astra", Name: "GPT-6.2 Astra"}, {ID: "gpt-6.2-sol", Name: "GPT-6.2 Sol"},
		{ID: "gpt-6-luna", Name: "GPT-6 Luna"}, {ID: check.OwnChoice, Name: "The one that Codex suggests"},
	},
	setup: check.Setup{Needs: "A ChatGPT account", Page: "https://github.com/openai/codex", SignIn: "codex login"},
	install: map[string]string{
		"windows": `powershell -ExecutionPolicy ByPass -c "irm https://chatgpt.com/codex/install.ps1 | iex"`,
		"linux":   "curl -fsSL https://chatgpt.com/codex/install.sh | sh",
	},
	loginCheck: []string{"login", "status"},
	listModels: codexModels,
	command: func(q question) (*command, error) {
		file := filepath.Join(q.dir, "schema.json")
		if err := os.WriteFile(file, []byte(q.schema), 0o600); err != nil {
			return nil, err
		}
		args := []string{
			"exec", "--ephemeral", "--ignore-user-config", "--ignore-rules", "--skip-git-repo-check",
			"--sandbox", "read-only", "-c", "features.shell_tool=false", "-c", "web_search=disabled",
			"--color", "never", "--output-schema", file,
		}
		return &command{args: append(withModel(args, q.model), "-"), prompt: q.prompt}, nil
	},
	answer: func(out []byte) ([]byte, string) { return out, "" },
}

var opencode = &Agent{
	id: "opencode", name: "OpenCode", program: "opencode",
	caution: "OpenCode sends the text to the model you pick. Some of its free models may use what they read to improve themselves.",
	models:  []check.Model{{ID: check.OwnChoice, Name: "The one set in OpenCode", Usual: true}},
	setup:   check.Setup{Needs: "Nothing for its free models, or your own account", Page: "https://opencode.ai", SignIn: "opencode auth login"},
	install: map[string]string{
		"windows": "npm install -g @opencode/cli@latest",
		"linux":   "curl -fsSL https://opencode.ai/v2/install | bash",
	},
	needsNoLogin: true,
	listModels:   opencodeModels,
	command: func(q question) (*command, error) {
		args := []string{"run", opencodeAlone(q.ctx, q.program), "--agent", "jobproof", "--title", "jobproof", "--format", "json"}
		return &command{args: withModel(args, q.model), env: opencodeEnv(q.dir), prompt: withForm(q)}, nil
	},
	answer: func(out []byte) ([]byte, string) {
		var said strings.Builder
		for line := range bytes.Lines(out) {
			var event struct {
				Type  string
				Part  struct{ Text string }
				Error struct {
					Data struct{ Message string }
				}
			}
			if json.Unmarshal(line, &event) != nil {
				continue
			}
			switch event.Type {
			case "text":
				said.WriteString(event.Part.Text)
			case "error":
				return nil, shorten(cmp.Or(event.Error.Data.Message, "an error without a reason"))
			}
		}
		return []byte(said.String()), ""
	},
	usage: "run opencode with a message",
}

func opencodeEnv(dir string) []string {
	return []string{
		`OPENCODE_CONFIG_CONTENT={"agent":{"jobproof":{"mode":"primary","prompt":"` + role + `","permission":{"*":"deny"}}},"share":"disabled","autoupdate":false}`,
		"OPENCODE_DB=:memory:", "OPENCODE_DISABLE_CLAUDE_CODE=1", "OPENCODE_CONFIG_DIR=" + dir,
	}
}

var firstOpenCode = regexp.MustCompile(`\b1\.\d+\.\d+`)

// opencodeAlone is the option that keeps OpenCode to itself. The first version runs without
// the user's plugins with it, and the second one without leaving a service behind.
func opencodeAlone(ctx context.Context, program string) string {
	if firstOpenCode.Match(printed(ctx, program, &command{args: []string{"--version"}})) {
		return "--pure"
	}
	return "--standalone"
}

var copilot = &Agent{
	id: "copilot", name: "GitHub Copilot CLI", program: "copilot",
	caution: "GitHub may use what Copilot reads to train its models. You can turn that off in your GitHub settings, under Copilot.",
	models:  []check.Model{{ID: check.OwnChoice, Name: "The one that Copilot picks", Usual: true}},
	setup:   check.Setup{Needs: "A GitHub Copilot plan", Page: "https://github.com/github/copilot-cli", SignIn: "copilot login"},
	install: map[string]string{
		"windows": "winget install GitHub.Copilot",
		"darwin":  "brew install copilot-cli",
		"linux":   "npm install -g @github/copilot",
	},
	listModels: copilotModels,
	command: func(q question) (*command, error) {
		session := uuid.NewV4().String()
		args := []string{
			"-s", "--no-color", "--available-tools=", "--disable-builtin-mcps", "--no-custom-instructions",
			"--no-ask-user", "--no-auto-update", "--log-level", "none", "--session-id", session,
		}
		return &command{args: withModel(args, q.model), prompt: withForm(q), forget: func(context.Context, []byte) { forgetCopilot(session) }}, nil
	},
	answer: func(out []byte) ([]byte, string) { return out, "" },
}

func forgetCopilot(session string) {
	home := os.Getenv("COPILOT_HOME")
	if home == "" {
		user, err := os.UserHomeDir()
		if err != nil {
			return
		}
		home = filepath.Join(user, ".copilot")
	}
	_ = os.RemoveAll(filepath.Join(home, "session-state", session))
}

func withForm(q question) string {
	return "Answer with one JSON object that fits this JSON Schema, and nothing else:\n" + q.schema + "\n\n" + q.prompt
}
