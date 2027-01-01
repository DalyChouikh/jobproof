package tui

import (
	"context"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/DalyChouikh/jobproof/internal/ask"
	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/search"
	"github.com/DalyChouikh/jobproof/internal/source"
)

const (
	tryIt     = "try"
	notNow    = "no"
	neverAsk  = "never"
	aBoard    = string(source.JobBoard)
	aCompany  = string(source.OneCompany)
	exampleOf = "https://jobs.example.com/jobs"
)

// adding tries a site that jobproof doesn't know, and saves it as a place to look for
// jobs when the user wants that.
type adding struct {
	env     Env
	look    *look
	site    string // the user pasted a job from there; empty when they came to add one
	link    string
	atOnce  bool
	trouble string
	trial   *source.Trial
	*prompt
	cancel context.CancelFunc
	wait   spinner.Model
}

type (
	triedMsg struct {
		link  string
		trial *source.Trial
		err   error
	}
	// placesMsg says that the places to look in are others now.
	placesMsg struct{ notice string }
)

func newAdding(env Env, l *look) *adding {
	a := &adding{env: env, look: l, wait: spinner.New(spinner.WithSpinner(spinner.MiniDot))}
	a.askLink("")
	return a
}

func newOffer(env Env, l *look, site, link string) *adding {
	a := newAdding(env, l)
	a.site, a.link = site, link
	a.prompt = newPrompt(l, &ask.Field{
		Ask:  "Look for jobs on " + site + " too?",
		Hint: "This job is from there, and I don't search it yet. I try it first and show you what I find.",
		Options: []ask.Option{
			{Value: tryIt, Label: "Yes, try it"},
			{Value: notNow, Label: "Not now"},
			{Value: neverAsk, Label: "No, and don't ask again about this site"},
		},
	})
	return a
}

// newTrial starts right away, for a user who chose to search the site of a link.
func newTrial(env Env, l *look, link string) *adding {
	a := newAdding(env, l)
	a.link, a.atOnce = link, true
	return a
}

func (a *adding) askLink(typed string) {
	a.site, a.trouble, a.trial = "", "", nil
	a.prompt = newPrompt(a.look, &ask.Field{Ask: "Which site?", Hint: "Paste the link of its list of jobs, of a search you made there, or of one job.", Example: exampleOf, Picked: []string{typed}})
}

func (a *adding) start() tea.Cmd {
	if !a.atOnce {
		return nil
	}
	a.atOnce = false
	return a.try()
}

func (a *adding) running() bool { return a.cancel != nil }

func (a *adding) try() tea.Cmd {
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel, a.trouble = cancel, ""
	env, link := a.env, a.link
	return tea.Batch(a.wait.Tick, func() tea.Msg {
		t, err := env.Reader.Try(ctx, link)
		return triedMsg{link, t, err}
	})
}

func (a *adding) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case triedMsg:
		if a.running() && msg.link == a.link {
			a.stop()
			a.show(msg)
		}
		return nil
	case placesMsg:
		return leave(msg.notice)
	case spinner.TickMsg:
		if !a.running() {
			return nil
		}
		var tick tea.Cmd
		a.wait, tick = a.wait.Update(msg)
		return tick
	}
	if a.running() {
		if isEscape(msg) {
			a.stop()
			return leave("")
		}
		return nil
	}
	if isEscape(msg) {
		return leave("")
	}
	if m, ok := msg.(tea.PasteMsg); ok {
		msg = tea.PasteMsg{Content: strings.TrimSpace(m.Content)}
	}
	values, done := a.prompt.update(msg)
	if !done {
		return nil
	}
	return a.take(values[0])
}

func (a *adding) stop() {
	a.cancel()
	a.cancel = nil
}

func (a *adding) show(tried triedMsg) {
	if tried.err != nil {
		a.trouble = sentence(tried.err.Error())
		options := []ask.Option{{Value: check.OtherLink, Label: "Try another link of the site"}, {Value: notNow, Label: "Leave it"}}
		if a.site != "" {
			options = append(options, ask.Option{Value: neverAsk, Label: "Leave it, and don't ask again about this site"})
		}
		a.prompt = newPrompt(a.look, &ask.Field{Ask: "I can't look for jobs there. What now?", Options: options})
		return
	}
	a.trial = tried.trial
	site := a.trial.Site
	f := &ask.Field{Ask: "What is this site?", Options: []ask.Option{
		{Value: aBoard, Label: "A job board, with jobs of many companies"},
		{Value: aCompany, Label: "The website of one company"},
		{Value: notNow, Label: "Don't add it"},
	}, Picked: []string{string(site.Kind)}}
	if site.Way == source.BySystem {
		f = &ask.Field{Ask: "Look for jobs at " + site.Name + " too?", Options: []ask.Option{{Value: aCompany, Label: "Yes, add it"}, {Value: notNow, Label: "Don't add it"}}}
	}
	a.prompt = newPrompt(a.look, f)
}

func (a *adding) take(value string) tea.Cmd {
	switch {
	case value == tryIt:
		return a.try()
	case value == notNow:
		return leave("")
	case value == neverAsk:
		return change(a.env, func(s *search.Sources) (string, error) {
			return "I won't ask about " + a.site + " again.", s.DontAsk(a.site)
		})
	case a.trouble != "":
		a.askLink("")
		return nil
	case a.trial != nil:
		site := a.trial.Site.As(source.Kind(value))
		return change(a.env, func(s *search.Sources) (string, error) {
			name, err := s.Add(site)
			return "Added. I look for jobs on " + name + " from now on.", err
		})
	}
	a.link = value
	return a.try()
}

func change(env Env, do func(*search.Sources) (string, error)) tea.Cmd {
	return func() tea.Msg {
		s, err := search.LoadSources(env.Dir)
		if err != nil {
			return fail(err)()
		}
		notice, err := do(s)
		if err != nil {
			return fail(err)()
		}
		return placesMsg{notice}
	}
}

func (a *adding) keys() []key.Binding {
	if a.running() {
		return []key.Binding{bind("esc", "stop", "esc")}
	}
	return append(a.prompt.keys(), bind("esc", "back", "esc"))
}

func (a *adding) view(width, height int) string {
	var note string
	switch {
	case a.running():
		return a.look.chosen.Render(a.wait.View()) + " Finding out how to look for jobs there…\n\n" + a.look.dim.Render(short(oneLine(a.link), width)) +
			"\n\n" + a.look.hint("I read what the site allows, find its list of jobs, and open a few of them to be sure.", width)
	case a.trouble != "":
		note = a.look.item(a.look.unsure.Render("!"), a.trouble, width)
	case a.trial != nil:
		note = a.found(width)
	default:
		return a.prompt.view(width, height)
	}
	return note + "\n\n" + a.prompt.view(width, height-lipgloss.Height(note)-1)
}

func (a *adding) found(width int) string {
	t := a.trial
	lines := []string{a.look.item(a.look.good.Render("✓"), t.String(), width)}
	for _, p := range t.Read {
		lines = append(lines, "  "+a.look.dim.Render(short("· "+joined(p.Title, p.Company, p.Location), width-margin)))
	}
	if c := t.Caution(); c != "" {
		lines = append(lines, "", a.look.hint(c, width))
	}
	return strings.Join(lines, "\n")
}
