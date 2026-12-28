package agent

import (
	"encoding/json"
	"os"
	"path/filepath"
)

var claude = &Agent{
	id: "claude", name: "Claude Code", program: "claude",
	caution:    "Anthropic asks other programs to use an API key. It isn't clear from its rules if they may start your Claude Code with a Pro or Max plan, so this choice is yours.",
	env:        []string{"CLAUDE_CODE_MAX_RETRIES=2"}, // it would retry for minutes, with nothing to show
	loginCheck: []string{"auth", "status"},
	args: func(_, schema string) ([]string, error) {
		return []string{
			"-p", "--output-format", "json", "--json-schema", schema,
			"--system-prompt", "You read job ads and fill a form.",
			"--safe-mode", "--tools", "", "--strict-mcp-config",
			"--no-session-persistence", "--model", "sonnet",
		}, nil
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
	loginCheck: []string{"login", "status"},
	args: func(dir, schema string) ([]string, error) {
		file := filepath.Join(dir, "schema.json")
		if err := os.WriteFile(file, []byte(schema), 0o600); err != nil {
			return nil, err
		}
		return []string{
			"exec", "--ephemeral", "--ignore-user-config", "--ignore-rules", "--skip-git-repo-check",
			"--sandbox", "read-only", "-c", "features.shell_tool=false", "-c", "web_search=disabled",
			"--color", "never", "--output-schema", file, "-",
		}, nil
	},
	answer: func(out []byte) ([]byte, string) { return out, "" },
}
