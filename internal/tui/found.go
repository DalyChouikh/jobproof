package tui

import (
	"context"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/DalyChouikh/jobproof/internal/ask"
	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/setup"
)

const mostDropped = 3

// found shows on one page what the resumes say, for a yes before it is saved.
type found struct {
	env     Env
	look    *look
	session *setup.Session
	unread  []string
	list    scroll
	*prompt // asks which AI may read the resume
	warned  bool
	cancel  context.CancelFunc
	reading string // the name of the AI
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
	missing := false
	for _, w := range f.session.Waiting() {
		row := foundRow{name: title(w.ID), text: w.Sentence, sign: "✓", style: f.look.good, open: func() tea.Cmd {
			s, err := newChange(f.look, f.session, w.ID)
			if err != nil {
				return fail(err)
			}
			return open(s)
		}}
		if w.Missing != "" {
			row.sign, row.style, row.text = "?", f.look.unsure, sentence(w.Missing)
			missing = true
		}
		out = append(out, row)
	}
	save := "Everything is right, save it"
	if missing {
		save = "The rest is right, save it. Ask me what is missing"
	}
	out = append(out, foundRow{text: save, open: f.save})
	if len(f.installed()) > 0 {
		out = append(out, foundRow{text: "Something is missing or wrong: let an AI read it too", open: f.askWhich})
	}
	if f.finished() {
		out = append(out, foundRow{text: "None of it. Keep what I have", open: f.refuse})
	}
	return out
}

func (f *found) installed() []check.AI {
	return check.Installed(f.env.Desk.Agents, f.session.Profile().AI.Models)
}

// finished says that the setup has nothing left to ask, so what isn't saved here is lost.
func (f *found) finished() bool {
	q, _, _ := f.session.Next()
	return q == nil
}

func (f *found) refuse() tea.Cmd {
	if err := f.session.Refuse(); err != nil {
		return fail(err)
	}
	return leave("Nothing has changed.")
}

func (f *found) save() tea.Cmd {
	if err := f.session.ConfirmAll(); err != nil {
		return fail(err)
	}
	return leave("Saved.")
}

func keepItHere() []ask.Option {
	return []ask.Option{{Value: ask.No, Label: "No, keep the resume on this computer"}}
}

func (f *found) askWhich() tea.Cmd {
	options := keepItHere()
	for _, a := range f.installed() {
		options = append(options, ask.Option{Value: a.ID(), Label: "Yes, " + a.Label()})
	}
	f.prompt = newPrompt(f.look, &ask.Field{
		Ask: "May an AI read your resume?", Options: options,
		Hint: "Its whole text, with your name and contact details, goes to that AI under your own account. I check each answer against the file, and drop what isn't in it word for word.",
	})
	f.warned = false
	return nil
}

func (f *found) read(id string) tea.Cmd {
	agent, err := check.Choose(f.env.Desk.Agents, id, f.session.Profile().AI.Models)
	if err != nil {
		return fail(err)
	}
	if agent.Caution() != "" && !f.warned {
		f.warned = true
		f.prompt = newPrompt(f.look, &ask.Field{
			Ask: "Let " + agent.Label() + " read your resume?", Hint: agent.Caution(),
			Options: append(keepItHere(), ask.Option{Value: id, Label: "Yes, go on"}),
		})
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	f.cancel, f.reading = cancel, agent.Label()
	return tea.Batch(f.wait.Tick, func() tea.Msg {
		second, err := f.session.ReadWith(ctx, agent)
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
	f.unread, f.list = nil, scroll{at: len(f.session.Waiting())}
	f.news = msg.second.By + " read it too."
	if n := len(msg.second.Dropped); n > 0 {
		f.news += fmt.Sprintf(" I dropped %d of its claims, because these words aren't in the file: %s.", n, strings.TrimRight(strings.Join(msg.second.Dropped[:min(n, mostDropped)], "; "), "."))
	}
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
	if f.prompt != nil {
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
		if f.finished() {
			return leave("Nothing saved yet. I show you this again the next time you start jobproof.")
		}
		return leave("Nothing saved yet. I'll ask you, with these answers filled in.")
	}
	return nil
}

func (f *found) choose(msg tea.Msg) tea.Cmd {
	if isEscape(msg) {
		f.prompt = nil
		return nil
	}
	values, done := f.prompt.update(msg)
	if !done {
		return nil
	}
	f.prompt = nil
	if values[0] == ask.No {
		return nil
	}
	return f.read(values[0])
}

func (f *found) keys() []key.Binding {
	switch {
	case f.cancel != nil:
		return []key.Binding{bind("esc", "stop", "esc")}
	case f.prompt != nil:
		return append(f.prompt.keys(), bind("esc", "back", "esc"))
	}
	does, out := "change it", "ask me one by one"
	if f.list.at >= len(f.session.Waiting()) {
		does = "choose"
	}
	if f.finished() {
		out = "later"
	}
	return []key.Binding{bind("↑↓", "move", "up", "down"), bind("enter", does, "enter"), bind("esc", out, "esc")}
}

func (f *found) view(width, height int) string {
	switch {
	case f.cancel != nil:
		return f.look.chosen.Render(f.wait.View()) + " " + f.reading + " is reading your resume…\n\n" + f.look.dim.Width(width).Render("This can take a minute. I check every answer against the file.")
	case f.prompt != nil:
		return f.prompt.view(width, height)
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

func title(id string) string { return strings.ToUpper(id[:1]) + id[1:] }
