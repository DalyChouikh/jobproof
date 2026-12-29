package tui

import (
	"context"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/setup"
)

const (
	nobody     = "nobody"
	everyCheck = "always"
	whenAsked  = "asked"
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

type chooser struct {
	env   Env
	look  *look
	saved profile.AI
	agent check.Agent
	*prompt
}

func newChooser(env Env, l *look, saved profile.AI) *chooser {
	c := &chooser{env: env, look: l, saved: saved}
	c.askWhich()
	return c
}

func (c *chooser) askWhich() {
	c.agent = nil
	var options []setup.Option
	var missing []string
	for _, a := range c.env.Agents {
		if a.Installed() {
			options = append(options, setup.Option{Value: a.ID(), Label: a.Name()})
		} else {
			missing = append(missing, a.Name())
		}
	}
	f := &setup.Field{Ask: "Which AI should read the jobs?", Picked: []string{c.saved.Use}}
	f.Hint = "I start the program you already use, under your own account. For a check I send it the text of the ad and nothing about you. Fixed rules still make the decision."
	if len(options) == 0 {
		f.Ask, f.Hint = "I found no AI on this computer", "Quick checks work without one. For full checks, install one of these and sign in there once."
	}
	if len(missing) > 0 {
		f.Hint += " Not found: " + strings.Join(missing, ", ") + "."
	}
	f.Options = append(options, setup.Option{Value: nobody, Label: "No AI, only quick checks"})
	c.prompt = newPrompt(c.look, f)
}

func (c *chooser) askWhen() {
	when := whenAsked
	if c.saved.Always {
		when = everyCheck
	}
	c.prompt = newPrompt(c.look, &setup.Field{
		Ask: "When should " + c.agent.Name() + " read a job?", Hint: c.agent.Caution(), Picked: []string{when},
		Options: []setup.Option{{Value: whenAsked, Label: "Only when I press a"}, {Value: everyCheck, Label: "After every check"}},
	})
}

func (c *chooser) start() tea.Cmd { return nil }

func (c *chooser) keys() []key.Binding { return append(c.prompt.keys(), bind("esc", "back", "esc")) }

func (c *chooser) update(msg tea.Msg) tea.Cmd {
	if isEscape(msg) {
		if c.agent != nil {
			c.askWhich()
			return nil
		}
		return leave("")
	}
	values, done := c.prompt.update(msg)
	switch {
	case !done:
		return nil
	case c.agent != nil:
		return c.save(profile.AI{Use: c.agent.ID(), Always: values[0] == everyCheck})
	case values[0] == nobody:
		return c.save(profile.AI{})
	}
	agent, err := check.Choose(c.env.Agents, values[0])
	if err != nil {
		return fail(err)
	}
	c.agent = agent
	c.askWhen()
	return nil
}

func (c *chooser) save(ai profile.AI) tea.Cmd {
	p, err := profile.Load(c.env.Dir)
	if err != nil {
		return fail(err)
	}
	p.AI = ai
	if err := p.Save(c.env.Dir); err != nil {
		return fail(err)
	}
	return leave("Saved. You can change it in your profile.")
}

func aiSentence(agents []check.Agent, ai profile.AI) string {
	if ai.Use == "" {
		return "Nobody, only quick checks."
	}
	name := ai.Use
	for _, a := range agents {
		if a.ID() == ai.Use {
			name = a.Name()
		}
	}
	if ai.Always {
		return name + " reads every job you check."
	}
	return name + " reads a job when you press a."
}
