package agent

import (
	"bytes"
	"cmp"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/check"
)

var claude = &Agent{
	id: "claude", name: "Claude Code", program: "claude",
	caution: "Anthropic asks other programs to use an API key. It isn't clear from its rules if they may start your Claude Code with a Pro or Max plan, so this choice is yours.",
	models: []check.Model{
		{ID: "claude-opus-5-6", Name: "Opus 5.6"}, {ID: "claude-sonnet-5-6", Name: "Sonnet 5.6"}, {ID: "claude-haiku-5-5", Name: "Haiku 5.5"},
		{ID: "claude-fable-5-2", Name: "Fable 5.2"}, {ID: check.OwnChoice, Name: "The one that Claude Code suggests"},
	},
	loginCheck: []string{"auth", "status"},
	command: func(_, model, schema string) (args, env []string, err error) {
		fewRetries := "CLAUDE_CODE_MAX_RETRIES=2" // it would retry for minutes, with nothing to show
		args = []string{
			"-p", "--output-format", "json", "--json-schema", schema, "--system-prompt", role,
			"--safe-mode", "--tools", "", "--strict-mcp-config", "--no-session-persistence",
		}
		if model != "" {
			args = append(args, "--model", model)
		}
		return args, []string{fewRetries}, nil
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

var codex = &Agent{
	id: "codex", name: "Codex", program: "codex",
	models: []check.Model{
		{ID: "gpt-6.3-astra", Name: "GPT-6.3 Astra"}, {ID: "gpt-6.2-astra", Name: "GPT-6.2 Astra"}, {ID: "gpt-6.2-sol", Name: "GPT-6.2 Sol"},
		{ID: "gpt-6-luna", Name: "GPT-6 Luna"}, {ID: check.OwnChoice, Name: "The one that Codex suggests"},
	},
	loginCheck: []string{"login", "status"},
	command: func(dir, model, schema string) (args, env []string, err error) {
		file := filepath.Join(dir, "schema.json")
		if err := os.WriteFile(file, []byte(schema), 0o600); err != nil {
			return nil, nil, err
		}
		args = []string{
			"exec", "--ephemeral", "--ignore-user-config", "--ignore-rules", "--skip-git-repo-check",
			"--sandbox", "read-only", "-c", "features.shell_tool=false", "-c", "web_search=disabled",
			"--color", "never", "--output-schema", file,
		}
		if model != "" {
			args = append(args, "--model", model)
		}
		return append(args, "-"), nil, nil
	},
	answer: func(out []byte) ([]byte, string) { return out, "" },
}

var opencode = &Agent{
	id: "opencode", name: "OpenCode", program: "opencode",
	caution: "OpenCode sends the text to the model you picked there. Some of its free models may use what they read to improve themselves.",
	command: func(dir, _, _ string) (args, env []string, err error) {
		const (
			noTools    = `OPENCODE_CONFIG_CONTENT={"agent":{"jobproof":{"mode":"primary","prompt":"` + role + `","permission":{"*":"deny"}}},"share":"disabled","autoupdate":false}`
			noHistory  = "OPENCODE_DB=:memory:"
			noClaudeMD = "OPENCODE_DISABLE_CLAUDE_CODE=1"
		)
		noUserRules := "OPENCODE_CONFIG_DIR=" + dir
		return []string{"run", "--pure", "--agent", "jobproof", "--title", "jobproof", "--format", "json"},
			[]string{noTools, noHistory, noClaudeMD, noUserRules}, nil
	},
	question: withForm,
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

func withForm(prompt, schema string) string {
	return "Answer with one JSON object that fits this JSON Schema, and nothing else:\n" + schema + "\n\n" + prompt
}
