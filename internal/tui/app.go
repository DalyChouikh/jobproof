// Package tui is the full-screen app: every screen reads keys, calls the same
// packages as the commands, and draws the result.
package tui

import (
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/DalyChouikh/jobproof/internal/application"
	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/setup"
	"github.com/DalyChouikh/jobproof/internal/source"
	"github.com/DalyChouikh/jobproof/internal/store"
)

const (
	margin       = 2
	widest       = 100
	headerHeight = 2
	smallestBody = 3
)

// Env is what the screens need from outside.
type Env struct {
	Dir    string
	Now    func() time.Time
	Reader *source.Reader
	Agents []check.Agent
	Show   func(link string) error // opens a link or a file for the user; nil when it can't
	Copy   func(text string) error // to the clipboard; nil leaves it to the terminal
	Desk   *application.Desk
}

func (e Env) copy(text, done string) tea.Cmd {
	return func() tea.Msg {
		if e.Copy != nil && e.Copy(text) == nil {
			return noticeMsg{text: done}
		}
		return tea.BatchMsg{tea.SetClipboard(text), say(done)}
	}
}

func (e Env) tracker() (*store.Store, error) { return store.Open(e.Dir, e.Now) }

func (e Env) setup() (*setup.Session, error) { return setup.Open(e.Dir, e.Now()) }

func (e Env) checker() (*check.Checker, error) { return check.New(e.Dir, e.Reader, e.Now) }

func (e Env) visit(link string) tea.Cmd {
	if e.Show == nil || link == "" {
		return nil
	}
	return func() tea.Msg {
		if e.Show(link) != nil {
			return noticeMsg{"I couldn't start your browser. Open the link there yourself.", true}
		}
		return nil
	}
}

type screen interface {
	start() tea.Cmd // runs when the screen opens, and when the one above it closes
	update(tea.Msg) tea.Cmd
	view(width, height int) string
	keys() []key.Binding
}

type (
	openMsg    struct{ screen }
	replaceMsg struct{ screen }
	closeMsg   struct{ notice string }
	noticeMsg  struct {
		text string
		bad  bool
	}
)

func open(s screen) tea.Cmd    { return func() tea.Msg { return openMsg{s} } }
func replace(s screen) tea.Cmd { return func() tea.Msg { return replaceMsg{s} } }
func leave(notice string) tea.Cmd {
	return func() tea.Msg { return closeMsg{notice} }
}
func say(text string) tea.Cmd { return func() tea.Msg { return noticeMsg{text: text} } }
func fail(err error) tea.Cmd  { return func() tea.Msg { return noticeMsg{sentence(err.Error()), true} } }

type app struct {
	look          *look
	stack         []screen
	notice        noticeMsg
	width, height int
}

// Run opens the app and returns when the user leaves it.
func Run(env Env) error {
	a, err := newApp(env)
	if err != nil {
		return err
	}
	_, err = tea.NewProgram(a).Run()
	for _, s := range a.stack {
		if b, ok := s.(interface{ quit() }); ok {
			b.quit()
		}
	}
	return err
}

func newApp(env Env) (*app, error) {
	a := &app{look: newLook(true), width: 80, height: 24}
	a.stack = []screen{newJobs(env, a.look)}
	s, err := env.setup()
	if err != nil {
		return nil, err
	}
	switch q, _, _ := s.Next(); {
	case q != nil:
		interview, err := newInterview(env, a.look, s)
		if err != nil {
			return nil, err
		}
		a.stack = append(a.stack, interview)
	case len(s.Waiting()) > 0:
		a.stack = append(a.stack, newFound(env, a.look, s))
	case s.Profile().Outdated():
		a.stack = append(a.stack, newAgain(env, a.look, s))
	}
	return a, nil
}

func (a *app) top() screen { return a.stack[len(a.stack)-1] }

func (a *app) Init() tea.Cmd { return tea.Batch(tea.RequestBackgroundColor, a.top().start()) }

func (a *app) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.width, a.height = msg.Width, msg.Height
		return a, nil
	case tea.BackgroundColorMsg:
		*a.look = *newLook(msg.IsDark())
		return a, nil
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			return a, tea.Quit
		}
		a.notice = noticeMsg{}
		return a, a.top().update(msg)
	case tea.PasteMsg:
		return a, a.top().update(msg)
	case noticeMsg:
		a.notice = msg
		return a, nil
	case openMsg:
		a.stack = append(a.stack, msg.screen)
		return a, a.top().start()
	case replaceMsg:
		a.stack[len(a.stack)-1] = msg.screen
		return a, a.top().start()
	case closeMsg:
		if len(a.stack) == 1 {
			return a, tea.Quit
		}
		a.stack = a.stack[:len(a.stack)-1]
		a.notice = noticeMsg{text: msg.notice}
		return a, a.top().start()
	}
	return a, a.tellAll(msg)
}

// tellAll also reaches the screens below, where an AI may still be reading.
func (a *app) tellAll(msg tea.Msg) tea.Cmd {
	cmds := make([]tea.Cmd, len(a.stack))
	for i, s := range a.stack {
		cmds[i] = s.update(msg)
	}
	return tea.Batch(cmds...)
}

func (a *app) View() tea.View {
	v := tea.NewView(a.draw())
	v.AltScreen = true
	v.WindowTitle = "jobproof"
	return v
}

func (a *app) draw() string {
	width := max(1, min(a.width-2*margin, widest))
	footer := a.look.dim.Render(keyLine(a.top().keys(), width))
	if a.notice.text != "" {
		style := a.look.good
		if a.notice.bad {
			style = a.look.bad
		}
		footer = style.Width(width).Render(a.notice.text) + "\n" + footer
	}
	height := max(smallestBody, a.height-headerHeight-lipgloss.Height(footer)-1)
	body := lipgloss.NewStyle().Height(height).MaxHeight(height).Render(a.top().view(width, height))
	lines := strings.Split(a.look.brand.Render("jobproof")+"\n\n"+body+"\n\n"+footer, "\n")
	for i, l := range lines {
		lines[i] = strings.Repeat(" ", margin) + ansi.Truncate(l, width, "…")
	}
	return strings.Join(lines[:min(len(lines), max(1, a.height))], "\n")
}

func keyLine(keys []key.Binding, width int) string {
	const gap = "  ·  "
	var lines []string
	line := ""
	for _, k := range keys {
		if !k.Enabled() {
			continue
		}
		item := k.Help().Key + " " + k.Help().Desc
		switch {
		case line == "":
			line = item
		case lipgloss.Width(line+gap+item) <= width:
			line += gap + item
		default:
			lines = append(lines, line)
			line = item
		}
	}
	return strings.Join(append(lines, line), "\n")
}

func bind(help, does string, keys ...string) key.Binding {
	return key.NewBinding(key.WithKeys(keys...), key.WithHelp(help, does))
}

func sentence(s string) string {
	r := []rune(plain(s))
	if len(r) == 0 {
		return ""
	}
	s = strings.ToUpper(string(r[0])) + string(r[1:])
	if !strings.ContainsAny(s[len(s)-1:], `.?!"`) {
		s += "."
	}
	return s
}
