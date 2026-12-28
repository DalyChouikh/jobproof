package tui

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/DalyChouikh/jobproof/internal/setup"
)

const (
	yes           = "yes"
	no            = "no"
	progressWidth = 22
	nameColumn    = 12
	nothing       = "Nothing"
)

// interview asks the setup questions. With one set, it asks only that question,
// and goes on only if its answer opened new ones.
type interview struct {
	look     *look
	session  *setup.Session
	guide    *setup.Guide
	one      bool
	sentence string // waits for a yes
	*prompt
}

func newInterview(l *look, s *setup.Session) (*interview, error) {
	q, _, _ := s.Next()
	i := &interview{look: l, session: s}
	return i, i.ask(q.ID)
}

func newChange(l *look, s *setup.Session, id string) (*interview, error) {
	i := &interview{look: l, session: s, one: true}
	return i, i.ask(id)
}

func (i *interview) ask(id string) error {
	g, err := i.session.Guide(id)
	if err != nil {
		return err
	}
	i.guide = g
	i.next()
	return nil
}

// next returns false when the question has no field left.
func (i *interview) next() bool {
	i.sentence = ""
	f := i.guide.Field()
	if f == nil {
		return false
	}
	i.prompt = newPrompt(i.look, f)
	return true
}

func (i *interview) start() tea.Cmd { return nil }

func (i *interview) update(msg tea.Msg) tea.Cmd {
	if isEscape(msg) {
		return i.back()
	}
	values, done := i.prompt.update(msg)
	if !done {
		return nil
	}
	if i.sentence != "" {
		if values[0] == yes {
			return i.save()
		}
		return i.reopen()
	}
	i.guide.Take(values)
	if i.next() {
		return nil
	}
	if !i.guide.NeedsYes() {
		return i.save()
	}
	understood, err := i.guide.Sentence()
	if err != nil {
		return tea.Batch(i.reopen(), fail(err))
	}
	i.sentence = understood
	i.prompt = newPrompt(i.look, &setup.Field{Ask: "Is that right?", Options: []setup.Option{{Value: yes, Label: "Yes, save it"}, {Value: no, Label: "No, change it"}}})
	return nil
}

func (i *interview) reopen() tea.Cmd {
	for i.guide.Back() {
	}
	i.next()
	return nil
}

func (i *interview) back() tea.Cmd {
	if i.prompt.escape() {
		return nil
	}
	if i.guide.Back() {
		i.next()
		return nil
	}
	if i.one {
		return leave("")
	}
	list := i.session.Questions()
	at := i.at(list)
	if at == 0 {
		return leave("")
	}
	if err := i.ask(list[at-1].ID); err != nil {
		return fail(err)
	}
	return nil
}

func (i *interview) at(list []*setup.Question) int {
	return slices.IndexFunc(list, func(q *setup.Question) bool { return q.ID == i.guide.Question().ID })
}

func (i *interview) save() tea.Cmd {
	if err := i.session.Save(i.guide); err != nil {
		return fail(err)
	}
	if q, _, _ := i.session.Next(); q != nil {
		if err := i.ask(q.ID); err != nil {
			return fail(err)
		}
		return nil
	}
	if i.one {
		return leave("Saved.")
	}
	done := "All set. Press c to check your first job."
	if limits := setup.Limits(i.session.Profile()); limits != "" {
		done += " Note: " + limits
	}
	return leave(done)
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
	if !i.one {
		list := i.session.Questions()
		at := i.at(list)
		of := len(list)
		if at == 0 { // the first answer decides which questions follow
			of = len(setup.Questions())
			head = append(head, i.look.dim.Width(width).Render("Hello! A few questions about you, then I can check any job. Everything stays on this computer."), "")
		}
		head = append(head, i.look.bar(at+1, of, progressWidth)+i.look.dim.Render(fmt.Sprintf("  %d of %d", at+1, of)), "")
	}
	if i.sentence != "" {
		head = append(head, i.look.dim.Render("I understood:"), i.look.strong.Width(width).Render(i.sentence), "")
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
	list    scroll
}

func newProfile(env Env, l *look) *about { return &about{env: env, look: l} }

func (a *about) start() tea.Cmd {
	s, err := a.env.setup()
	if err != nil {
		return fail(err)
	}
	a.session = s
	return nil
}

func (a *about) update(msg tea.Msg) tea.Cmd {
	press, ok := msg.(tea.KeyPressMsg)
	if !ok || a.session == nil {
		return nil
	}
	questions := a.session.Questions()
	switch press.String() {
	case "up", "k":
		a.list.wrap(-1, len(questions))
	case "down", "j":
		a.list.wrap(1, len(questions))
	case "enter":
		i, err := newChange(a.look, a.session, questions[a.list.at].ID)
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
	return []key.Binding{bind("↑↓", "move", "up", "down"), bind("enter", "change", "enter"), bind("esc", "back", "esc")}
}

func (a *about) view(width, height int) string {
	if a.session == nil {
		return ""
	}
	answers := map[string]string{}
	for _, line := range setup.Summary(a.session.Profile()) {
		answers[line[0]] = oneLine(line[1])
	}
	head := a.look.title.Render("What you told me") + "\n"
	questions := a.session.Questions()
	chosen := questions[min(a.list.at, len(questions)-1)]
	foot := "\n" + a.look.dim.Width(width).Render(chosen.Ask) + "\n" + lipgloss.NewStyle().Width(width).Render(orNothing(answers[chosen.ID])) +
		"\n\n" + a.look.dim.Width(width).Render("Your files: "+a.session.Dir())
	from, to := a.list.window(len(questions), height-lipgloss.Height(head)-lipgloss.Height(foot))
	var rows []string
	for i := from; i < to; i++ {
		id := questions[i].ID
		name := fmt.Sprintf("%-*s", nameColumn, strings.ToUpper(id[:1])+id[1:])
		if i == a.list.at {
			name = a.look.chosen.Render(name)
		}
		rows = append(rows, a.look.row(i == a.list.at, name+short(orNothing(answers[id]), width-nameColumn-margin)))
	}
	return head + "\n" + strings.Join(rows, "\n") + "\n" + foot
}

func orNothing(s string) string {
	if s == "" {
		return nothing
	}
	return s
}
