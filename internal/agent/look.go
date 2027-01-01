package agent

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"regexp"
	"runtime"
	"slices"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/check"
)

func (a *Agent) Setup() check.Setup { return a.setupOn(runtime.GOOS) }

func (a *Agent) setupOn(system string) check.Setup {
	s := a.setup
	s.Open, s.Install = openTerminal(system), cmp.Or(a.install[system], a.install["linux"])
	return s
}

func openTerminal(system string) string {
	switch system {
	case "windows":
		return "Open PowerShell. You find it in the Start menu."
	case "darwin":
		return "Open Terminal. You find it in Applications, under Utilities."
	}
	return "Open a terminal."
}

// Look asks the program if it's signed in and which models it has. Neither costs anything.
func (a *Agent) Look(ctx context.Context) check.Readiness {
	program, err := a.find()
	if err != nil {
		return check.Missing
	}
	ctx, cancel := context.WithTimeout(ctx, longestLook)
	defer cancel()
	state := a.state(ctx, program)
	if state == check.SignedOut || a.listModels == nil {
		return state
	}
	if named := a.listModels(ctx, program); len(named) > 0 {
		all := a.withUsual(named)
		a.named.Store(&all)
	}
	return state
}

func (a *Agent) state(ctx context.Context, program string) check.Readiness {
	if a.needsNoLogin {
		return check.Ready
	}
	if a.loginCheck == nil {
		return check.Untold
	}
	ctx, cancel := context.WithTimeout(ctx, longestLook)
	defer cancel()
	err := start(ctx, program, &command{args: a.loginCheck}).Run()
	_, refused := errors.AsType[*exec.ExitError](err)
	switch {
	case err == nil:
		return check.Ready
	case refused && ctx.Err() == nil:
		return check.SignedOut
	}
	return check.Untold
}

// withUsual puts the model that jobproof takes first, and the program's own choice where
// the known models have it.
func (a *Agent) withUsual(named []check.Model) []check.Model {
	first, own := a.models[0], a.models[len(a.models)-1]
	if first == own {
		return append([]check.Model{own}, named...)
	}
	if i := slices.IndexFunc(named, func(m check.Model) bool { return m.ID == first.ID }); i >= 0 {
		usual := named[i]
		usual.Usual = true
		named = slices.Insert(slices.Delete(named, i, i+1), 0, usual)
	}
	return append(named, own)
}

func printed(ctx context.Context, program string, c *command) []byte {
	var out bytes.Buffer
	cmd := start(ctx, program, c)
	cmd.Stdout = &out
	_ = cmd.Run()
	return out.Bytes()
}

// claudeModels reads the answer to the first message of a session. It names the account
// too, which jobproof doesn't read.
func claudeModels(ctx context.Context, program string) []check.Model {
	out := printed(ctx, program, &command{
		args:   append([]string{"-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose"}, claudeAlone...),
		prompt: `{"type":"control_request","request_id":"1","request":{"subtype":"initialize"}}` + "\n",
	})
	var models []check.Model
	for line := range bytes.Lines(out) {
		var said struct {
			Response struct {
				Response struct {
					Models []struct{ Value, ResolvedModel, DisplayName, Description string }
				}
			}
		}
		if json.Unmarshal(line, &said) != nil {
			continue
		}
		for _, m := range said.Response.Response.Models {
			id, _, _ := strings.Cut(m.ResolvedModel, "[")
			if m.Value == "default" || id == "" || slices.ContainsFunc(models, func(x check.Model) bool { return x.ID == id }) {
				continue
			}
			name, about, _ := strings.Cut(m.Description, " · ")
			if about == "" {
				name, about = m.DisplayName, m.Description
			}
			models = append(models, check.Model{ID: id, Name: name, About: strings.ReplaceAll(about, " · ", ". ")})
		}
	}
	return models
}

// codexModels leaves out the ones that Codex hides, and those that it replaced.
func codexModels(ctx context.Context, program string) []check.Model {
	type model struct {
		Slug, Description, Visibility string
		Priority                      int
		Upgrade                       json.RawMessage
	}
	var all struct{ Models []model }
	if json.Unmarshal(printed(ctx, program, &command{args: []string{"debug", "models"}}), &all) != nil {
		return nil
	}
	slices.SortStableFunc(all.Models, func(a, b model) int { return cmp.Compare(a.Priority, b.Priority) })
	var models []check.Model
	for _, m := range all.Models {
		if m.Visibility == "list" && (len(m.Upgrade) == 0 || string(m.Upgrade) == "null") {
			models = append(models, check.Model{ID: m.Slug, Name: check.NameOf(m.Slug), About: strings.TrimRight(m.Description, ".")})
		}
	}
	return models
}

var providerModel = regexp.MustCompile(`(?m)^([\w.-]+)/(\S+)\s*$`)

func opencodeModels(ctx context.Context, program string) []check.Model {
	out := printed(ctx, program, &command{args: []string{"models", opencodeAlone(ctx, program)}, env: opencodeEnv("")})
	var models []check.Model
	for _, m := range providerModel.FindAllStringSubmatch(string(out), -1) {
		id := m[1] + "/" + m[2]
		models = append(models, check.Model{ID: id, Name: check.NameOf(id), About: "from " + m[1]})
	}
	return models
}

var slugAndName = regexp.MustCompile(`(?m)^([a-z0-9][a-z0-9.-]+)\s{2,}(\S.*?)\s*$`)

func antigravityModels(ctx context.Context, program string) []check.Model {
	var models []check.Model
	for _, m := range slugAndName.FindAllStringSubmatch(string(printed(ctx, program, &command{args: []string{"models"}})), -1) {
		models = append(models, check.Model{ID: m[1], Name: m[2]})
	}
	return models
}

var (
	modelSetting = regexp.MustCompile("(?s)`model`:.*?\n\n")
	quotedModel  = regexp.MustCompile(`(?m)^\s+- "([a-z0-9.-]+)"\s*$`)
)

// copilotModels reads Copilot's own help, because it has no command that lists them.
func copilotModels(ctx context.Context, program string) []check.Model {
	help := strings.ReplaceAll(string(printed(ctx, program, &command{args: []string{"help", "config"}})), "\r\n", "\n")
	var models []check.Model
	for _, m := range quotedModel.FindAllStringSubmatch(modelSetting.FindString(help), -1) {
		models = append(models, check.Model{ID: m[1], Name: check.NameOf(m[1])})
	}
	return models
}
