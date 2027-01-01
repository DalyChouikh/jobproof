package tui

import (
	"context"
	"errors"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/DalyChouikh/jobproof/internal/ask"
	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/search"
	"github.com/DalyChouikh/jobproof/internal/source"
)

const soon = 4 * time.Second

// checking asks for a link, or for the text of a job that can't be read from its
// link, and opens the result.
type checking struct {
	env           Env
	look          *look
	again         bool // opened from the job itself
	link          string
	trouble       string
	pasting       bool
	openInBrowser bool
	since         time.Time
	ad            textarea.Model
	details       *asking
	pasted        check.Pasted
	*prompt
	cancel context.CancelFunc
	wait   spinner.Model
}

type checkedMsg struct {
	link    string
	outcome *check.Outcome
	err     error
}

func newCheck(env Env, l *look, pasted string) *checking {
	c := &checking{env: env, look: l, wait: spinner.New(spinner.WithSpinner(spinner.MiniDot))}
	c.askLink("")
	if pasted != "" {
		c.paste(pasted)
	}
	return c
}

func newRecheck(env Env, l *look, link string) *checking {
	c := newCheck(env, l, "")
	c.again, c.link = true, link
	return c
}

func (c *checking) askLink(typed string) {
	c.pasting, c.openInBrowser, c.trouble, c.details = false, false, "", nil
	c.prompt = newPrompt(c.look, &ask.Field{Ask: "Which job?", Hint: "Paste its link. You can also paste the whole text of the ad.", Example: "https://…", Picked: []string{typed}})
}

func (c *checking) askText(text string) {
	c.pasting, c.trouble, c.details = true, "", nil
	c.ad = c.look.area()
	c.ad.Placeholder = "Paste the whole ad here"
	c.ad.SetValue(text)
}

func (c *checking) paste(text string) {
	if strings.Contains(strings.TrimSpace(text), "\n") {
		c.askText(text)
		return
	}
	c.prompt.edit(tea.PasteMsg{Content: strings.TrimSpace(text)})
}

func (c *checking) start() tea.Cmd {
	if c.again && c.cancel == nil {
		return c.open(c.link)
	}
	return nil
}

func (c *checking) running() bool { return c.cancel != nil }

func (c *checking) open(link string) tea.Cmd {
	ctx, cancel := context.WithCancel(context.Background())
	c.link, c.cancel, c.since, c.trouble = link, cancel, c.env.Now(), ""
	env := c.env
	return tea.Batch(c.wait.Tick, func() tea.Msg {
		checker, err := env.checker()
		if err != nil {
			return checkedMsg{link: link, err: err}
		}
		o, err := checker.Link(ctx, link)
		return checkedMsg{link, o, err}
	})
}

func (c *checking) read(p check.Pasted) tea.Cmd {
	c.cancel = func() {}
	env := c.env
	return func() tea.Msg {
		checker, err := env.checker()
		if err != nil {
			return checkedMsg{link: p.Link, err: err}
		}
		o, err := checker.Text(p)
		return checkedMsg{p.Link, o, err}
	}
}

func (c *checking) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case checkedMsg:
		if !c.running() || msg.link != c.link {
			return nil
		}
		return c.finish(msg)
	case spinner.TickMsg:
		if !c.running() {
			return nil
		}
		var tick tea.Cmd
		c.wait, tick = c.wait.Update(msg)
		return tick
	}
	if c.running() {
		if isEscape(msg) {
			c.stop()
			if c.again {
				return leave("")
			}
		}
		return nil
	}
	switch {
	case c.details != nil:
		return c.updateDetails(msg)
	case c.pasting:
		return c.updateAd(msg)
	}
	if isEscape(msg) {
		return c.back()
	}
	if m, ok := msg.(tea.PasteMsg); ok && c.trouble == "" {
		c.paste(m.Content)
		return nil
	}
	if press, ok := msg.(tea.KeyPressMsg); ok && press.String() == "tab" && c.trouble == "" {
		c.link = ""
		c.askText("")
		return nil
	}
	values, done := c.prompt.update(msg)
	if !done {
		return nil
	}
	return c.take(values[0])
}

func (c *checking) stop() {
	c.cancel()
	c.cancel = nil
}

func (c *checking) finish(msg checkedMsg) tea.Cmd {
	c.stop()
	if msg.err == nil {
		if c.again {
			return leave("Checked again.")
		}
		j := newJob(c.env, c.look, msg.outcome.Job.ID)
		j.justChecked, j.newLink = true, !c.pasting
		return replace(j)
	}
	if why, ways := check.WaysOn(msg.err, c.isNew(c.link), c.env.Show != nil); ways != nil {
		c.trouble, c.prompt = sentence(why), newPrompt(c.look, ways)
		return nil
	}
	if c.pasting {
		text := c.ad.Value()
		c.askText(text)
	} else {
		c.askLink(c.link)
	}
	return fail(msg.err)
}

func (c *checking) isNew(link string) bool {
	clean, err := source.Clean(link)
	if err != nil {
		return false
	}
	s, err := search.LoadSources(c.env.Dir)
	return err == nil && s.NewSite(clean) != ""
}

func (c *checking) show() tea.Cmd {
	c.askText("")
	c.openInBrowser = true
	return c.env.visit(c.link)
}

func (c *checking) back() tea.Cmd {
	if c.trouble != "" && !c.again {
		c.askLink(c.link)
		return nil
	}
	return leave("")
}

func (c *checking) take(value string) tea.Cmd {
	if c.trouble == "" {
		return c.open(value)
	}
	switch value {
	case check.OpenPage:
		return c.show()
	case check.PasteText:
		c.askText("")
	case check.SearchSite:
		return replace(newTrial(c.env, c.look, c.link))
	case check.SameLink:
		return c.open(c.link)
	default:
		c.again = false
		c.askLink("")
	}
	return nil
}

func (c *checking) updateAd(msg tea.Msg) tea.Cmd {
	if press, ok := msg.(tea.KeyPressMsg); ok {
		switch press.String() {
		case "esc":
			c.askLink("")
			return nil
		case "tab":
			if strings.TrimSpace(c.ad.Value()) == "" {
				return fail(errors.New("paste the text of the job first"))
			}
			c.askDetails()
			return nil
		}
	}
	c.ad, _ = c.ad.Update(msg)
	return nil
}

func (c *checking) askDetails() {
	c.pasted = check.Pasted{Link: c.link, Text: c.ad.Value()}
	details := newAsking(c.look, c.pasted.Details()...)
	c.details = &details
}

func (c *checking) updateDetails(msg tea.Msg) tea.Cmd {
	finished, back, err := c.details.answer(msg)
	switch {
	case err != nil:
		return fail(err)
	case back:
		c.details = nil
	case finished:
		return c.read(c.pasted)
	}
	return nil
}

func (c *checking) keys() []key.Binding {
	back := bind("esc", "back", "esc")
	switch {
	case c.running():
		return []key.Binding{bind("esc", "stop", "esc")}
	case c.details != nil:
		return c.details.keys()
	case c.pasting:
		return []key.Binding{bind("tab", "continue", "tab"), back}
	case c.trouble != "":
		return append(c.prompt.keys(), back)
	}
	return []key.Binding{bind("enter", "check", "enter"), bind("tab", "use the text instead", "tab"), back}
}

func (c *checking) view(width, height int) string {
	switch {
	case c.running():
		reading := c.look.chosen.Render(c.wait.View()) + " Reading the job…\n\n" + c.look.dim.Render(short(oneLine(c.link), width))
		if c.env.Now().Sub(c.since) > soon {
			reading += "\n\n" + c.look.hint("This page is slow, or needs a browser. It can take up to a minute.", width)
		}
		return reading
	case c.details != nil:
		return c.details.view(width, height)
	case c.pasting:
		how := "Copy the whole ad from its page and paste it here."
		if c.openInBrowser {
			how = "The page opens in your browser. Select everything there, copy it, and paste it here."
		}
		head := c.look.title.Render("What does the job say?") + "\n" + c.look.hint(how, width) + "\n"
		c.ad.SetWidth(width)
		c.ad.SetHeight(max(1, height-lipgloss.Height(head)-1))
		return head + "\n" + c.ad.View()
	case c.trouble != "":
		note := c.look.item(c.look.unsure.Render("!"), c.trouble, width)
		return note + "\n\n" + c.prompt.view(width, height-lipgloss.Height(note)-1)
	}
	return c.prompt.view(width, height)
}
