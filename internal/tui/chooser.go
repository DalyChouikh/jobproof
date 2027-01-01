package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/profile"
)

// chooser asks which AI reads the jobs. It looks at the programs on this computer first,
// shows how to get another one, and can test the chosen one.
type chooser struct {
	env      Env
	look     *look
	saved    profile.AI
	notice   string // says that the answers are saved
	tests    bool
	programs []check.Program
	asking   *asking
	missing  *check.Program // the one whose steps are on the screen
	trial    *check.AI
	reader   *reader
	wait     spinner.Model
}

type (
	lookedMsg struct {
		from     *reader
		programs []check.Program
	}
	testedMsg struct {
		from *reader
		by   string
		took time.Duration
		err  error
	}
)

func newChooser(env Env, l *look, saved profile.AI, notice string) *chooser {
	return &chooser{env: env, look: l, saved: saved, notice: notice, wait: spinner.New(spinner.WithSpinner(spinner.MiniDot))}
}

func (c *chooser) start() tea.Cmd {
	agents, models := c.env.Desk.Agents, c.saved.Models
	return c.begin("Looking for AI programs on this computer", func(ctx context.Context, r *reader) tea.Msg {
		return lookedMsg{r, check.Look(ctx, agents, models)}
	})
}

func (c *chooser) begin(name string, do func(context.Context, *reader) tea.Msg) tea.Cmd {
	ctx, r := newReader(name)
	c.reader = r
	return tea.Batch(c.wait.Tick, func() tea.Msg {
		defer close(r.done)
		return do(ctx, r)
	})
}

func (c *chooser) stop() {
	c.reader.stop()
	c.reader = nil
}

func (c *chooser) quit() { c.reader.quit() }

// ask starts at the first question, with what is saved by now.
func (c *chooser) ask() {
	c.missing, c.trial = nil, nil
	choosing := check.Choosing{
		Programs: c.programs, Saved: c.saved,
		Save: func(ai profile.AI) error {
			c.saved = ai
			return c.env.Desk.SaveAI(ai)
		},
		SetUp: func(p check.Program) { c.missing = &p },
	}
	if c.tests {
		choosing.Try = func(ai check.AI) { c.trial = &ai }
	}
	c.asking = new(newAsking(c.look, check.AskAI(choosing)...))
}

func (c *chooser) try() tea.Cmd {
	ai := *c.trial
	return c.begin("Waiting for the answer of "+ai.Label(), func(ctx context.Context, r *reader) tea.Msg {
		began := time.Now()
		by, err := ai.Try(ctx)
		return testedMsg{r, by, time.Since(began), err}
	})
}

func (c *chooser) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case lookedMsg:
		if msg.from != c.reader {
			return nil
		}
		c.stop()
		c.programs = msg.programs
		c.ask()
		return nil
	case testedMsg:
		if msg.from != c.reader {
			return nil
		}
		c.stop()
		if msg.err != nil {
			c.ask()
			return fail(msg.err)
		}
		return leave(strings.TrimSpace(check.Worked(msg.by, msg.took) + " " + c.notice))
	case spinner.TickMsg:
		if c.reader == nil {
			return nil
		}
		var tick tea.Cmd
		c.wait, tick = c.wait.Update(msg)
		return tick
	case tea.KeyPressMsg, tea.PasteMsg:
	default:
		return nil
	}
	switch {
	case c.reader != nil:
		return c.interrupt(msg)
	case c.missing != nil:
		return c.press(msg)
	}
	finished, back, err := c.asking.answer(msg)
	switch {
	case err != nil:
		return fail(err)
	case back:
		return leave(c.notice)
	case !finished || c.missing != nil:
		return nil
	case c.trial != nil:
		return c.try()
	}
	return leave(c.notice)
}

func (c *chooser) interrupt(msg tea.Msg) tea.Cmd {
	if !isEscape(msg) {
		return nil
	}
	c.stop()
	if c.trial == nil {
		return leave(c.notice)
	}
	c.ask()
	return nil
}

// press is for the steps of a program that isn't ready.
func (c *chooser) press(msg tea.Msg) tea.Cmd {
	press, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return nil
	}
	how := c.missing.Setup()
	switch press.String() {
	case "enter":
		c.missing = nil
		return c.start()
	case "i":
		if c.missing.State == check.Missing {
			return c.env.copy(how.Install, "Copied the line that installs it.")
		}
	case "s":
		return c.env.copy(how.SignIn, "Copied the line that signs you in.")
	case "o":
		return c.env.visit(how.Page)
	case "esc":
		c.ask()
	}
	return nil
}

func (c *chooser) keys() []key.Binding {
	switch {
	case c.reader != nil:
		return []key.Binding{bind("esc", "stop", "esc")}
	case c.missing != nil:
		install, page := bind("i", "copy the install line", "i"), bind("o", "its page", "o")
		install.SetEnabled(c.missing.State == check.Missing)
		page.SetEnabled(c.env.Show != nil)
		return []key.Binding{install, bind("s", "copy the sign-in line", "s"), page, bind("enter", "look again", "enter"), bind("esc", "back", "esc")}
	}
	return c.asking.keys()
}

func (c *chooser) view(width, height int) string {
	switch {
	case c.reader != nil:
		return c.look.chosen.Render(c.wait.View()) + " " + c.reader.name + "…"
	case c.missing != nil:
		return c.steps(width)
	}
	return c.asking.view(width, height)
}

func (c *chooser) steps(width int) string {
	how := c.missing.Setup()
	lines := []string{c.look.title.Render("Set up " + c.missing.Name()), c.look.dim.Render("Needs: " + how.Needs), ""}
	for i, step := range how.Steps(c.missing.State) {
		lines = append(lines, c.look.item(fmt.Sprintf("%d.", i+1), step.Do, width-1))
		if step.Line != "" {
			lines = append(lines, lipgloss.NewStyle().Width(width).PaddingLeft(margin+1).Render(c.look.strong.Render(step.Line)))
		}
		lines = append(lines, "")
	}
	return strings.Join(append(lines, c.look.hint("Then come back here and press enter.", width)), "\n")
}
