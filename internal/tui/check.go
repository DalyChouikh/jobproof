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

	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/search"
	"github.com/DalyChouikh/jobproof/internal/setup"
	"github.com/DalyChouikh/jobproof/internal/source"
)

const (
	showPage    = "show"
	pasteText   = "paste"
	sameLink    = "again"
	anotherLink = "link"
	searchSite  = "site"
	seenOpen    = "open"
	notSure     = "unsure"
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
	details       []string // title, company, location, open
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
	c.prompt = newPrompt(c.look, &setup.Field{Ask: "Which job?", Hint: "Paste its link. You can also paste the whole text of the ad.", Example: "https://…", Picked: []string{typed}})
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
	if c.pasting && c.details == nil {
		return c.updateAd(msg)
	}
	if isEscape(msg) {
		return c.back()
	}
	if m, ok := msg.(tea.PasteMsg); ok && !c.pasting && c.trouble == "" {
		c.paste(m.Content)
		return nil
	}
	if press, ok := msg.(tea.KeyPressMsg); ok && press.String() == "tab" && !c.pasting && c.trouble == "" {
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
	if options := c.waysOn(msg.err); options != nil {
		c.prompt = newPrompt(c.look, &setup.Field{Ask: "How do you want to go on?", Options: options})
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

// waysOn explains why a link gave no job, and returns what to do about it. It returns
// nil for a fault that has nothing to do with the page.
func (c *checking) waysOn(err error) []setup.Option {
	paste := setup.Option{Value: pasteText, Label: "Paste the text of the job"}
	another := setup.Option{Value: anotherLink, Label: "Try another link"}
	c.trouble = sentence(err.Error())
	var unreadable *check.UnreadableError
	switch {
	case errors.Is(err, source.ErrNeverOpened):
		return []setup.Option{paste, another}
	case errors.Is(err, source.ErrGeneralPage):
		if c.isNew(c.link) {
			return []setup.Option{another, {Value: searchSite, Label: "Look for jobs on this site"}, paste}
		}
		return []setup.Option{another, paste}
	case errors.As(err, &unreadable):
		c.trouble += " The job may still be open."
		ways := []setup.Option{paste, {Value: sameLink, Label: "Try the same link again"}, another}
		if c.env.Show != nil {
			ways = append([]setup.Option{{Value: showPage, Label: "Open it in my browser, to copy its text"}}, ways...)
		}
		return ways
	}
	c.trouble = ""
	return nil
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
	switch {
	case c.trouble != "" && !c.again:
		c.askLink(c.link)
		return nil
	case len(c.details) > 0:
		last := c.details[len(c.details)-1]
		c.details = c.details[:len(c.details)-1]
		c.askDetail(last)
		return nil
	case c.pasting && c.details != nil:
		c.details = nil
		return nil
	}
	return leave("")
}

func (c *checking) take(value string) tea.Cmd {
	switch {
	case c.pasting:
		c.details = append(c.details, value)
		if c.askDetail("") {
			return nil
		}
		return c.read(check.Pasted{Link: c.link, Text: c.ad.Value(), Title: c.details[0], Company: c.details[1], Location: c.details[2], SeenOpen: c.details[3] == seenOpen})
	case c.trouble != "" && value == showPage:
		return c.show()
	case c.trouble != "" && value == pasteText:
		c.askText("")
		return nil
	case c.trouble != "" && value == searchSite:
		return replace(newTrial(c.env, c.look, c.link))
	case c.trouble != "" && value == sameLink:
		return c.open(c.link)
	case c.trouble != "":
		c.again = false
		c.askLink("")
		return nil
	}
	return c.open(value)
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
			c.details = []string{}
			c.askDetail("")
			return nil
		}
	}
	c.ad, _ = c.ad.Update(msg)
	return nil
}

// askDetail asks what the text alone doesn't tell for sure. It returns false when
// nothing is left to ask.
func (c *checking) askDetail(before string) bool {
	title, _, _ := strings.Cut(strings.TrimSpace(c.ad.Value()), "\n")
	fields := []setup.Field{
		{Ask: "What is the job title?", Picked: []string{short(oneLine(title), widest)}},
		{Ask: "Which company is it?", Example: "Northwind Labs"},
		{Ask: "Where is it?", Hint: "Leave it empty if you don't know.", Example: "Hamburg, Germany", Optional: true},
		{Ask: "Does it still take applications?", Options: []setup.Option{{Value: seenOpen, Label: "Yes, I saw it open"}, {Value: notSure, Label: "I'm not sure"}}},
	}
	if len(c.details) == len(fields) {
		return false
	}
	f := fields[len(c.details)]
	if before != "" {
		f.Picked = []string{before}
	}
	c.prompt = newPrompt(c.look, &f)
	return true
}

func (c *checking) keys() []key.Binding {
	back := bind("esc", "back", "esc")
	switch {
	case c.running():
		return []key.Binding{bind("esc", "stop", "esc")}
	case c.pasting && c.details == nil:
		return []key.Binding{bind("tab", "continue", "tab"), back}
	case c.pasting || c.trouble != "":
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
	case c.pasting && c.details == nil:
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
