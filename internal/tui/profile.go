package tui

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/DalyChouikh/jobproof/internal/application"
	"github.com/DalyChouikh/jobproof/internal/setup"
)

const nameColumn = 21

// interview asks the questions of the setup.
type interview struct {
	env     Env
	look    *look
	session *setup.Session
	*setup.Interview
	one, again bool
	*prompt
}

func newInterview(env Env, l *look, s *setup.Session) (*interview, error) {
	x, err := s.Interview()
	i := &interview{env: env, look: l, session: s, Interview: x}
	i.turn()
	return i, err
}

// newReview asks everything once more, with the saved answers picked.
func newReview(env Env, l *look, s *setup.Session) (*interview, error) {
	x, err := s.Review("")
	i := &interview{env: env, look: l, session: s, Interview: x, again: true}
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
	if i.one || i.again && !i.Found() {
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
		return leave(i.Goodbye())
	}
	done := "All set. Press c to check a job."
	if limits := setup.Limits(i.session.Profile()); limits != "" {
		done += " Note: " + limits
	}
	if i.AsksAI() {
		c := newChooser(i.env, i.look, i.session.Profile().AI, done)
		c.tests = true
		return replace(c)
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
		case i.one:
			return leave(i.Goodbye())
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
	if stages := i.Stages(); stages != nil {
		head = append(head, i.stages(stages), "")
	}
	if len(head) == 0 {
		return i.prompt.view(width, height)
	}
	top := strings.Join(head, "\n")
	return top + "\n" + i.prompt.view(width, height-lipgloss.Height(top))
}

// stages shows the whole way, and how far the user is.
func (i *interview) stages(all []setup.Stage) string {
	now := true
	var parts []string
	for _, s := range all {
		switch {
		case s.At == s.Of:
			parts = append(parts, i.look.good.Render("✓ ")+i.look.dim.Render(s.Name))
		case now:
			now = false
			parts = append(parts, i.look.chosen.Render(fmt.Sprintf("▸ %s %d of %d", s.Name, s.At+1, s.Of)))
		default:
			parts = append(parts, i.look.dim.Render(s.Name))
		}
	}
	return strings.Join(parts, "   ")
}

// about shows what the user answered, and opens one answer to change it.
type about struct {
	env      Env
	look     *look
	session  *setup.Session
	sections []application.Section
	rows     []application.Told // of all the sections
	list     scroll             // the chosen row
	lines    scroll             // what the window shows
}

func newProfile(env Env, l *look) *about { return &about{env: env, look: l} }

func (a *about) start() tea.Cmd {
	s, err := a.env.setup()
	if err == nil {
		a.session = s
		a.sections, err = a.env.Desk.Told(s)
	}
	a.rows = nil
	for _, section := range a.sections {
		a.rows = append(a.rows, section.Rows...)
	}
	if err != nil {
		return fail(err)
	}
	return nil
}

func (a *about) chosen() application.Told { return a.rows[min(a.list.at, len(a.rows)-1)] }

func (a *about) change() tea.Cmd {
	id := a.chosen().ID
	if id == application.ToldAI {
		c := newChooser(a.env, a.look, a.session.Profile().AI, "Saved.")
		c.tests = true
		return open(c)
	}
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
	case "g":
		i, err := newReview(a.env, a.look, a.session)
		if err != nil {
			return fail(err)
		}
		return open(i)
	case "esc", "left", "q":
		return leave("")
	}
	return nil
}

func (a *about) keys() []key.Binding {
	return []key.Binding{bind("↑↓", "move", "up", "down"), bind("enter", "change", "enter"), bind("g", "go through the setup again", "g"), bind("esc", "back", "esc")}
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
	lines, at, from := a.drawn(width)
	if len(lines) > room {
		room-- // for "more"
	}
	a.lines.at = from
	a.lines.window(len(lines), room)
	a.lines.at = at
	top, end := a.lines.window(len(lines), room)
	shown := lines[top:end]
	if s := more(a.look, len(lines)-end); s != "" {
		shown = append(slices.Clip(shown), s)
	}
	return head + "\n" + strings.Join(shown, "\n") + "\n" + foot
}

// drawn draws every row under the name of its section. It returns the line of the chosen
// row, and the first line that should be in view with it.
func (a *about) drawn(width int) (lines []string, at, from int) {
	row := 0
	for _, section := range a.sections {
		title := len(lines)
		lines = append(lines, a.look.strong.Render(section.Name))
		for i, x := range section.Rows {
			name := fmt.Sprintf("%-*s", nameColumn, x.Name)
			if row == a.list.at {
				name = a.look.chosen.Render(name)
				at, from = len(lines), len(lines)
				if i == 0 {
					from = title
				}
			}
			lines = append(lines, a.look.row(row == a.list.at, name+short(cmp.Or(oneLine(x.Brief), "Not set"), width-nameColumn-margin)))
			row++
		}
	}
	return lines, at, from
}
