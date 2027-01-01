package tui

import (
	"context"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/sentence"
	"github.com/DalyChouikh/jobproof/internal/setup"
)

// found shows on one page what the resumes say, for a yes before it is saved.
type found struct {
	env     Env
	look    *look
	session *setup.Session
	unread  []string
	list    scroll
	consent *asking   // asks which AI may read the resume
	by      *check.AI // the one that may
	cancel  context.CancelFunc
	wait    spinner.Model
	news    string
}

type secondMsg struct {
	from   *found
	second *setup.Second
	err    error
}

type foundRow struct {
	name, text string
	sign       string
	style      lipgloss.Style
	open       func() tea.Cmd
}

func newFound(env Env, l *look, s *setup.Session) *found {
	return &found{env: env, look: l, session: s, unread: s.Unread(), wait: spinner.New(spinner.WithSpinner(spinner.MiniDot))}
}

// start puts the cursor on "save", also after a change.
func (f *found) start() tea.Cmd {
	f.list.at = len(f.session.Waiting())
	return nil
}

func (f *found) rows() []foundRow {
	var out []foundRow
	for _, w := range f.session.Waiting() {
		row := foundRow{name: sentence.Capital(w.ID), text: w.Sentence, sign: "✓", style: f.look.good, open: func() tea.Cmd {
			s, err := newChange(f.env, f.look, f.session, w.ID)
			if err != nil {
				return fail(err)
			}
			return open(s)
		}}
		if w.Missing != "" {
			row.sign, row.style, row.text = "?", f.look.unsure, said(w.Missing)
		}
		out = append(out, row)
	}
	withAI := len(f.env.Desk.Readers(f.session.Profile())) > 0
	for _, o := range f.session.AskFound(withAI).Options {
		out = append(out, foundRow{text: o.Label, open: func() tea.Cmd { return f.settle(o.Value) }})
	}
	return out
}

func (f *found) settle(choice string) tea.Cmd {
	if choice == setup.LetAIRead {
		f.by = nil
		f.consent = new(newAsking(f.look, f.env.Desk.AskToRead(f.session.Profile(), func(ai check.AI) { f.by = &ai })...))
		return nil
	}
	done, err := f.session.Settle(choice)
	if err != nil {
		return fail(err)
	}
	return leave(done)
}

func (f *found) choose(msg tea.Msg) tea.Cmd {
	finished, back, err := f.consent.answer(msg)
	switch {
	case err != nil:
		return fail(err)
	case back:
		f.consent = nil
	case finished:
		f.consent = nil
		if f.by != nil {
			return f.read()
		}
	}
	return nil
}

func (f *found) read() tea.Cmd {
	ctx, cancel := context.WithCancel(context.Background())
	f.cancel = cancel
	return tea.Batch(f.wait.Tick, func() tea.Msg {
		second, err := f.session.ReadWith(ctx, f.by)
		return secondMsg{f, second, err}
	})
}

func (f *found) stop() {
	f.cancel()
	f.cancel = nil
}

func (f *found) finish(msg secondMsg) tea.Cmd {
	f.stop()
	if msg.err != nil {
		return fail(msg.err)
	}
	if err := f.session.Take(msg.second); err != nil {
		return fail(err)
	}
	f.unread, f.list, f.news = nil, scroll{at: len(f.session.Waiting())}, msg.second.News()
	return nil
}

func (f *found) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case secondMsg:
		if msg.from != f || f.cancel == nil {
			return nil
		}
		return f.finish(msg)
	case spinner.TickMsg:
		if f.cancel == nil {
			return nil
		}
		var tick tea.Cmd
		f.wait, tick = f.wait.Update(msg)
		return tick
	}
	if f.cancel != nil {
		if isEscape(msg) {
			f.stop()
		}
		return nil
	}
	if f.consent != nil {
		return f.choose(msg)
	}
	press, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return nil
	}
	rows := f.rows()
	switch press.String() {
	case "up", "k":
		f.list.wrap(-1, len(rows))
	case "down", "j":
		f.list.wrap(1, len(rows))
	case "enter":
		return rows[min(f.list.at, len(rows)-1)].open()
	case "esc":
		return leave(f.session.Postponed())
	}
	return nil
}

func (f *found) keys() []key.Binding {
	switch {
	case f.cancel != nil:
		return []key.Binding{bind("esc", "stop", "esc")}
	case f.consent != nil:
		return f.consent.keys()
	}
	does, out := "change it", "ask me one by one"
	if f.list.at >= len(f.session.Waiting()) {
		does = "choose"
	}
	if f.session.Finished() {
		out = "later"
	}
	return []key.Binding{bind("↑↓", "move", "up", "down"), bind("enter", does, "enter"), bind("esc", out, "esc")}
}

func (f *found) view(width, height int) string {
	switch {
	case f.cancel != nil:
		return f.look.chosen.Render(f.wait.View()) + " " + f.by.Label() + " is reading your resume…\n\n" + f.look.dim.Width(width).Render("This can take a minute. I check every answer against the file.")
	case f.consent != nil:
		return f.consent.view(width, height)
	}
	head := f.look.title.Render("Here is what I found") + "\n" + f.look.hint("All of it comes from your files. Nothing is saved yet.", width) + "\n"
	rows := f.rows()
	at := min(f.list.at, len(rows)-1)
	var lines []string
	for i, r := range rows {
		label := r.text
		if r.name != "" {
			label = fmt.Sprintf("%-*s", nameColumn, r.name)
		} else if i > 0 && rows[i-1].name != "" {
			lines = append(lines, "")
		}
		if i == at {
			label = f.look.chosen.Render(label)
		}
		if r.name != "" {
			label = r.style.Render(r.sign) + " " + label + short(oneLine(r.text), width-nameColumn-2*margin)
		}
		lines = append(lines, f.look.row(i == at, label))
	}
	body := head + "\n" + strings.Join(lines, "\n")
	if foot := f.foot(rows[at], width); foot != "" {
		body += "\n\n" + lipgloss.NewStyle().MaxHeight(max(1, height-lipgloss.Height(body)-1)).Render(foot)
	}
	return body
}

// foot shows the chosen answer in full, or what the user should know before saving.
func (f *found) foot(r foundRow, width int) string {
	if r.name != "" {
		return lipgloss.NewStyle().Width(width).Render(plain(r.text))
	}
	var notes []string
	if f.news != "" {
		notes = append(notes, f.look.hint(plain(f.news), width))
	}
	for _, u := range f.unread {
		notes = append(notes, f.look.unsure.Render("? ")+lipgloss.NewStyle().Width(width-margin).Render(plain(u)))
	}
	return strings.Join(notes, "\n")
}
