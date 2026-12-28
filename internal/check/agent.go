package check

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

type Agent interface {
	ID() string
	Name() string
	Installed() bool
	Caution() string
	Ask(ctx context.Context, prompt, schema string) ([]byte, error)
}

// Choose returns the agent with this id, or the first installed one without an id.
func Choose(agents []Agent, id string) (Agent, error) {
	var ids, names []string
	for _, a := range agents {
		ids, names = append(ids, a.ID()), append(names, a.Name())
		if id == "" && a.Installed() {
			return a, nil
		}
		if id != "" && a.ID() == id {
			if !a.Installed() {
				return nil, fmt.Errorf("I can't find %s on this computer. Install it, or choose another AI", a.Name())
			}
			return a, nil
		}
	}
	if id != "" {
		return nil, fmt.Errorf("I don't know the AI %q; use one of: %s", id, strings.Join(ids, ", "))
	}
	if len(names) == 0 {
		return nil, errors.New("this jobproof can't start an AI")
	}
	return nil, fmt.Errorf("I found no AI on this computer. Install %s, sign in there once, then try again", strings.Join(names, " or "))
}
