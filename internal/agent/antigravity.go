package agent

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/check"
)

const (
	agentWithoutTools = `---
name: jobproof
description: Helps with one job application
tools: []
excludeDefaultComponents: true
subagent: false
---
` + role + `
`
	nothingAllowed = `{"permissions":{"allow":[],"ask":[],"deny":["command(*)","read_file(*)","write_file(*)","read_url(*)","execute_url(*)","download_url(*)","mcp(*)"]}}`
)

var antigravity = &Agent{
	id: "antigravity", name: "Antigravity CLI", program: "agy",
	caution: "Google may use what Antigravity reads to improve its products, and people there may see it. You can turn that off in Antigravity's settings, under telemetry.",
	models:  []check.Model{{ID: check.OwnChoice, Name: "The one set in Antigravity", Usual: true}},
	setup:   check.Setup{Needs: "A Google account, also a free one", Page: "https://antigravity.google/docs/cli/install", SignIn: "agy login"},
	install: map[string]string{
		"windows": "irm https://antigravity.google/cli/install.ps1 | iex",
		"linux":   "curl -fsSL https://antigravity.google/cli/install.sh | bash",
	},
	loginCheck: []string{"login", "--status"},
	listModels: antigravityModels,
	genuine:    isCompiled,
	command: func(q question) (*command, error) {
		agents, settings := filepath.Join(q.dir, ".agents", "agents"), filepath.Join(q.dir, "settings.json")
		if err := os.MkdirAll(agents, 0o700); err != nil {
			return nil, err
		}
		if err := os.WriteFile(filepath.Join(agents, "jobproof.md"), []byte(agentWithoutTools), 0o600); err != nil {
			return nil, err
		}
		if err := os.WriteFile(settings, []byte(nothingAllowed), 0o600); err != nil {
			return nil, err
		}
		message, err := antigravityMessage(withForm(q))
		if err != nil {
			return nil, err
		}
		args := []string{
			"--input-format", "stream-json", "--output-format", "stream-json", "--agent", "jobproof",
			"--settings", settings, "--disable-slash-commands", "--no-server",
		}
		return &command{
			args: withModel(args, q.model), env: []string{"AGY_CLI_DISABLE_AUTO_UPDATE=true"}, prompt: message,
			forget: func(ctx context.Context, out []byte) { deleteConversation(ctx, q.program, out) },
		}, nil
	},
	answer: func(out []byte) ([]byte, string) {
		for line := range bytes.Lines(out) {
			var event struct {
				Result *struct{ Status, Response, Error string }
			}
			if json.Unmarshal(line, &event) != nil || event.Result == nil {
				continue
			}
			if r := event.Result; r.Status != "SUCCESS" {
				return nil, shorten(cmp.Or(r.Error, r.Status))
			}
			return []byte(event.Result.Response), ""
		}
		return nil, ""
	},
	usage: "Usage of agy:",
}

func antigravityMessage(text string) (string, error) {
	var message struct {
		Event   string `json:"event"`
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	}
	message.Event, message.Message.Content = "user", text
	b, err := json.Marshal(message)
	return string(b) + "\n", err
}

// isCompiled tells the CLI from the launcher script of Antigravity's editor, which has
// the same name and would open a window.
func isCompiled(program string) bool {
	if slices.Contains([]string{".cmd", ".bat"}, strings.ToLower(filepath.Ext(program))) {
		return false
	}
	f, err := os.Open(program)
	if err != nil {
		return false
	}
	defer f.Close()
	start := make([]byte, 2)
	_, err = f.Read(start)
	return err == nil && string(start) != "#!"
}

var conversationID = regexp.MustCompile(`"conversation_id":"([0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12})"`)

// deleteConversation is needed because Antigravity saves every run, and its own delete
// command leaves the transcript, with the whole question, in the folder "brain".
func deleteConversation(ctx context.Context, program string, out []byte) {
	found := conversationID.FindSubmatch(out)
	if found == nil {
		return
	}
	id := string(found[1])
	_ = exec.CommandContext(ctx, program, "conversations", "clean", "--yes", id).Run()
	if home, err := os.UserHomeDir(); err == nil {
		_ = os.RemoveAll(filepath.Join(home, ".gemini", "antigravity-cli", "brain", id))
	}
}
