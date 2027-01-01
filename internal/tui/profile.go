package tui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/DalyChouikh/jobproof/internal/application"
	"github.com/DalyChouikh/jobproof/internal/setup"
)

const (
	progressWidth = 22
	nameColumn    = 12
)

// interview asks the questions of the setup.
type interview struct {
	env     Env
	look    *look
	session *setup.Session
	*setup.Interview
	one bool
	*prompt
}

func newInterview(env Env, l *look, s *setup.Session) (*interview, error) {
	x, err := s.Interview()
	i := &interview{env: env, look: l, session: s, Interview: x}
	i.turn()
	return i, err
}

func newChange(env Env, l *look, s *setup.Session, id string) (*interview, error) {
	x, err := s.Change(id)
	i := &interview{env: env, look: l, session: s, Interview: x, one: true}
	i.turn()
	return i, err
}

// turn draws the question whose turn it is. It returns false when there is none.
func (i *interview) turn() bool {
	f := i.Field()
	if f != nil {
		i.prompt = newPrompt(i.look, f)
	}
	return f != nil
}

// start also runs when the user comes back from what their resume says, which can
// have answered the question on the screen.
func (i *interview) start() tea.Cmd {
	if i.one {
		return nil
	}
	if err := i.Continue(); err != nil {
		return fail(err)
	}
	return i.goOn()
}

func (i *interview) goOn() tea.Cmd {
	switch {
	case i.turn():
		return nil
	case i.Found() && i.one:
		return replace(newFound(i.env, i.look, i.session))
	case i.Found():
		return open(newFound(i.env, i.look, i.session))
	case i.one:
		return leave("Saved.")
	}
	done := "All set. Press c to check a job."
	if limits := setup.Limits(i.session.Profile()); limits != "" {
		done += " Note: " + limits
	}
	return leave(done)
}

func (i *interview) update(msg tea.Msg) tea.Cmd {
	if isEscape(msg) {
		switch {
		case i.prompt.escape():
			return nil
		case i.Back():
			return i.goOn()
		}
		return leave("")
	}
	values, done := i.prompt.update(msg)
	if !done {
		return nil
	}
	if err := i.Take(values); err != nil {
		i.turn()
		return fail(err)
	}
	return i.goOn()
}

func (i *interview) keys() []key.Binding {
	keys := i.prompt.keys()
	if !i.prompt.canEscape() {
		keys = append(keys, bind("esc", "back", "esc"))
	}
	if !i.one {
		keys = append(keys, bind("ctrl+c", "stop, answers stay saved", "ctrl+c"))
	}
	return keys
}

func (i *interview) view(width, height int) string {
	var head []string
	if greeting := i.Greeting(); greeting != "" {
		head = append(head, i.look.dim.Width(width).Render(greeting), "")
	}
	if at, of := i.Step(); of > 0 {
		head = append(head, i.look.bar(at, of, progressWidth)+i.look.dim.Render(fmt.Sprintf("  %d of %d", at, of)), "")
	}
	if s := i.Understood(); s != "" {
		head = append(head, i.look.dim.Render("I understood:"), i.look.strong.Width(width).Render(s), "")
	}
	if len(head) == 0 {
		return i.prompt.view(width, height)
	}
	top := strings.Join(head, "\n")
	return top + "\n" + i.prompt.view(width, height-lipgloss.Height(top))
}

// about shows what the user answered, and opens one answer to change it.
type about struct {
	env     Env
	look    *look
	session *setup.Session
	rows    []application.Told
	list    scroll
}

func newProfile(env Env, l *look) *about { return &about{env: env, look: l} }

func (a *about) start() tea.Cmd {
	s, err := a.env.setup()
	if err == nil {
		a.session = s
		a.rows, err = a.env.Desk.Told(s)
	}
	if err != nil {
		return fail(err)
	}
	return nil
}

func (a *about) chosen() application.Told { return a.rows[min(a.list.at, len(a.rows)-1)] }

func (a *about) change() tea.Cmd {
	id := a.chosen().ID
	more, err := a.env.Desk.AskAgain(id, a.session.Profile())
	switch {
	case err != nil:
		return fail(err)
	case more != nil:
		return open(newFew(a.look, "Saved.", more...))
	}
	i, err := newChange(a.env, a.look, a.session, id)
	if err != nil {
		return fail(err)
	}
	return open(i)
}

func (a *about) update(msg tea.Msg) tea.Cmd {
	press, ok := msg.(tea.KeyPressMsg)
	if !ok || a.rows == nil {
		return nil
	}
	switch press.String() {
	case "up", "k":
		a.list.wrap(-1, len(a.rows))
	case "down", "j":
		a.list.wrap(1, len(a.rows))
	case "enter":
		return a.change()
	case "esc", "left", "q":
		return leave("")
	}
	return nil
}

func (a *about) keys() []key.Binding {
	return []key.Binding{bind("↑↓", "move", "up", "down"), bind("enter", "change", "enter"), bind("esc", "back", "esc")}
}

func (a *about) view(width, height int) string {
	if a.rows == nil {
		return ""
	}
	chosen := a.chosen()
	head := a.look.title.Render("What you told me") + "\n"
	foot := "\n" + a.look.dim.Width(width).Render(chosen.Ask) + "\n" + lipgloss.NewStyle().Width(width).Render(oneLine(chosen.Answer)) +
		"\n\n" + a.look.dim.Width(width).Render("Your files: "+a.session.Dir())
	room := height - lipgloss.Height(head) - lipgloss.Height(foot)
	if len(a.rows) > room {
		room-- // for "more"
	}
	from, to := a.list.window(len(a.rows), room)
	var lines []string
	for i := from; i < to; i++ {
		name := fmt.Sprintf("%-*s", nameColumn, a.rows[i].Name)
		if i == a.list.at {
			name = a.look.chosen.Render(name)
		}
		lines = append(lines, a.look.row(i == a.list.at, name+short(oneLine(a.rows[i].Answer), width-nameColumn-margin)))
	}
	if s := more(a.look, len(a.rows)-to); s != "" {
		lines = append(lines, s)
	}
	return head + "\n" + strings.Join(lines, "\n") + "\n" + foot
}
