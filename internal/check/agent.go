package check

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/profile"
)

// Model is one that the user can choose for an AI program. Without an ID, the program
// takes the one that it's set to.
type Model struct {
	ID   string
	Name string
}

// Answer names the model when the program tells which one it used.
type Answer struct {
	Text  []byte
	Model string
}

type Agent interface {
	ID() string
	Name() string
	Installed() bool
	Caution() string
	// Models has the usual one first. It's empty when the user picks the model inside the
	// program.
	Models() []Model
	Ask(ctx context.Context, model, prompt, schema string) (*Answer, error)
}

// AI is a program with the model that the user chose for it.
type AI struct {
	Agent
	Model Model
}

// With takes the usual model when the user chose none, and any other name as it is, because
// new models come out faster than new versions of jobproof.
func With(a Agent, model string) AI {
	models := a.Models()
	if len(models) == 0 {
		return AI{Agent: a}
	}
	if model == "" {
		return AI{a, models[0]}
	}
	return AI{a, ModelNamed(a, model)}
}

// OwnChoice is the model of a program that keeps the one it's set to.
const OwnChoice = "own"

// ModelNamed also finds a model by the name people say, such as "Opus 5.6".
func ModelNamed(a Agent, name string) Model {
	i := slices.IndexFunc(a.Models(), func(m Model) bool { return strings.EqualFold(m.ID, name) || strings.EqualFold(m.Name, name) })
	if i < 0 {
		return Model{name, name}
	}
	return a.Models()[i]
}

// Label is the program and its model, such as "Claude Code (Opus 5.6)".
func (a AI) Label() string { return a.with(a.Model.Name) }

func (a AI) with(model string) string {
	if model == "" || a.Model.ID == OwnChoice && model == a.Model.Name {
		return a.Name()
	}
	return a.Name() + " (" + model + ")"
}

// Ask returns the answer, and the program with the model that gave it.
func (a AI) Ask(ctx context.Context, prompt, schema string) (answer []byte, by string, err error) {
	id := a.Model.ID
	if id == OwnChoice {
		id = ""
	}
	said, err := a.Agent.Ask(ctx, id, prompt, schema)
	if err != nil {
		return nil, "", err
	}
	used := a.Model.Name
	if said.Model != "" && said.Model != a.Model.ID {
		used = ModelNamed(a.Agent, said.Model).Name
	}
	return object(said.Text), a.with(used), nil
}

// object leaves out what some models write around their JSON, such as a Markdown fence.
func object(answer []byte) []byte {
	from, to := bytes.IndexByte(answer, '{'), bytes.LastIndexByte(answer, '}')
	if from < 0 || to < from {
		return answer
	}
	return answer[from : to+1]
}

// Remember saves the model of an AI. The usual one isn't written down, because the next
// jobproof can have a newer one.
func Remember(saved profile.AI, by AI) profile.AI {
	id := by.Model.ID
	if models := by.Models(); len(models) > 0 && id == models[0].ID {
		id = ""
	}
	return saved.WithModel(by.ID(), id)
}

// Installed lists the AIs on this computer with the models that the user chose.
func Installed(agents []Agent, models map[string]string) []AI {
	var out []AI
	for _, a := range agents {
		if a.Installed() {
			out = append(out, With(a, models[a.ID()]))
		}
	}
	return out
}

// Choose returns the AI with this id, or the first installed one without an id.
func Choose(agents []Agent, id string, models map[string]string) (*AI, error) {
	var ids, names []string
	for _, a := range agents {
		ids, names = append(ids, a.ID()), append(names, a.Name())
		if id == "" && !a.Installed() || id != "" && a.ID() != id {
			continue
		}
		if !a.Installed() {
			return nil, fmt.Errorf("I can't find %s on this computer. Install it, or choose another AI", a.Name())
		}
		ai := With(a, models[a.ID()])
		return &ai, nil
	}
	if id != "" {
		return nil, fmt.Errorf("I don't know the AI %q; use one of: %s", id, strings.Join(ids, ", "))
	}
	if len(names) == 0 {
		return nil, errors.New("this jobproof can't start an AI")
	}
	return nil, fmt.Errorf("I found no AI on this computer. Install %s, sign in there once, then try again", strings.Join(names, " or "))
}
