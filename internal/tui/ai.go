package tui

import (
	"context"

	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/profile"
)

// reader is an AI at work on something.
type reader struct {
	name string
	stop context.CancelFunc
	done chan struct{}
}

func newReader(name string) (context.Context, *reader) {
	ctx, cancel := context.WithCancel(context.Background())
	return ctx, &reader{name, cancel, make(chan struct{})}
}

// quit waits, because an AI that outlives the app costs the user for nothing.
func (r *reader) quit() {
	if r != nil {
		r.stop()
		<-r.done
	}
}

// newChooser asks which AI reads the jobs, with which model, and when.
func newChooser(env Env, l *look, saved profile.AI) *few {
	return newFew(l, "Saved. You can change it in your profile.", check.AskAI(env.Desk.Agents, saved, env.Desk.SaveAI)...)
}

func aiSentence(agents []check.Agent, ai profile.AI) string {
	switch name := check.LabelOf(agents, ai); {
	case ai.Use == "":
		return "Nobody, only quick checks."
	case ai.Always:
		return name + " reads every job you check."
	default:
		return name + " reads a job when you press a."
	}
}
