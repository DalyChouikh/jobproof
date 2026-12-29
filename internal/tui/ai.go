package tui

import (
	"context"
	"slices"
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

// chooser asks which AI reads the jobs, with which model, and when.
type chooser struct {
	env      Env
	look     *look
	saved    profile.AI
	by       *check.AI
	hasModel bool // the model is settled
	*prompt
}

func newChooser(env Env, l *look, saved profile.AI) *chooser {
	c := &chooser{env: env, look: l, saved: saved}
	c.askWhich()
	return c
}

func (c *chooser) askWhich() {
	c.by, c.hasModel = nil, false
	var options []setup.Option
	var missing []string
	for _, a := range c.env.Agents {
		if !a.Installed() {
			missing = append(missing, a.Name())
		}
	}
	for _, x := range check.Installed(c.env.Agents, c.saved.Models) {
		options = append(options, setup.Option{Value: x.ID(), Label: x.Label()})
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

func (c *chooser) askModel() {
	c.hasModel = false
	f := &setup.Field{
		Ask: "Which model should " + c.by.Name() + " use?", Picked: []string{c.by.Model.ID},
		Hint: "The first one is what I suggest. If your plan or your version of " + c.by.Name() + " doesn't have it, I tell you, and you can choose another one here.",
	}
	for _, m := range c.by.Models() {
		f.Options = append(f.Options, setup.Option{Value: m.ID, Label: m.Name})
	}
	if !slices.ContainsFunc(f.Options, func(o setup.Option) bool { return o.Value == c.by.Model.ID }) {
		f.Options = append(f.Options, setup.Option{Value: c.by.Model.ID, Label: c.by.Model.Name})
	}
	c.prompt = newPrompt(c.look, f)
}

func (c *chooser) askWhen() {
	c.hasModel = true
	when := whenAsked
	if c.saved.Always {
		when = everyCheck
	}
	c.prompt = newPrompt(c.look, &setup.Field{
		Ask: "When should " + c.by.Label() + " read a job?", Hint: c.by.Caution(), Picked: []string{when},
		Options: []setup.Option{{Value: whenAsked, Label: "Only when I press a"}, {Value: everyCheck, Label: "After every check"}},
	})
}

func (c *chooser) start() tea.Cmd { return nil }

func (c *chooser) keys() []key.Binding { return append(c.prompt.keys(), bind("esc", "back", "esc")) }

func (c *chooser) back() tea.Cmd {
	switch {
	case c.by == nil:
		return leave("")
	case c.hasModel && len(c.by.Models()) > 0:
		c.askModel()
	default:
		c.askWhich()
	}
	return nil
}

func (c *chooser) update(msg tea.Msg) tea.Cmd {
	if isEscape(msg) {
		return c.back()
	}
	values, done := c.prompt.update(msg)
	switch {
	case !done:
		return nil
	case c.by == nil && values[0] == nobody:
		return c.save(profile.AI{Models: c.saved.Models})
	case c.by == nil:
		by, err := check.Choose(c.env.Agents, values[0], c.saved.Models)
		if err != nil {
			return fail(err)
		}
		if c.by = by; len(by.Models()) > 0 {
			c.askModel()
		} else {
			c.askWhen()
		}
		return nil
	case !c.hasModel:
		c.by.Model = check.ModelNamed(c.by.Agent, values[0])
		c.askWhen()
		return nil
	}
	ai := check.Remember(c.saved, *c.by)
	ai.Use, ai.Always = c.by.ID(), values[0] == everyCheck
	return c.save(ai)
}

func (c *chooser) save(ai profile.AI) tea.Cmd {
	if err := c.env.Desk.SaveAI(ai); err != nil {
		return fail(err)
	}
	return leave("Saved. You can change it in your profile.")
}

// labelOf names the AI that the user chose, also when it's gone from this computer.
func labelOf(agents []check.Agent, ai profile.AI) string {
	for _, a := range agents {
		if a.ID() == ai.Use {
			return check.With(a, ai.Models[a.ID()]).Label()
		}
	}
	return ai.Use
}

func aiSentence(agents []check.Agent, ai profile.AI) string {
	switch name := labelOf(agents, ai); {
	case ai.Use == "":
		return "Nobody, only quick checks."
	case ai.Always:
		return name + " reads every job you check."
	default:
		return name + " reads a job when you press a."
	}
}
