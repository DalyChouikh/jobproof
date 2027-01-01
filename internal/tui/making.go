package tui

import (
	"context"
	"errors"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/DalyChouikh/jobproof/internal/application"
	"github.com/DalyChouikh/jobproof/internal/ask"
	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/writing"
)

// making says which resume to send, and makes one for this job when the user wants it.
type making struct {
	env     Env
	file    *application.Case
	answers *application.Tailoring
	over    bool // the user's own changes in the last one may go

	sure   *prompt // a yes or no before something is lost
	then   func() tea.Cmd
	reader *reader            // writes the headline and the summary
	top    *application.Piece // waits for the user's yes
	found  []writing.Finding
	edit   *box
	review *prompt
	cancel context.CancelFunc // makes the files
	made   *files
	wait   spinner.Model
	asking
}

type (
	resumeMsg struct {
		file *application.Case
		made *application.Made
		err  error
	}
	topMsg struct {
		by    *reader
		piece *application.Piece
		err   error
	}
)

func newMaking(env Env, l *look, c *application.Case) *making {
	m := &making{env: env, file: c, answers: env.Desk.Tailor(c, env.Show != nil), wait: spinner.New(spinner.WithSpinner(spinner.MiniDot))}
	m.asking = asking{look: l, questions: m.answers.Questions}
	m.turn()
	return m
}

func (m *making) start() tea.Cmd { return nil }

func (m *making) quit() {
	m.reader.quit()
	if m.cancel != nil {
		m.cancel()
	}
}

func (m *making) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case topMsg:
		if m.reader == nil || msg.by != m.reader {
			return nil
		}
		m.reader.stop()
		m.reader = nil
		if msg.err != nil {
			m.askTop()
			return fail(msg.err)
		}
		return m.show(msg.piece)
	case resumeMsg:
		if m.cancel == nil || msg.file != m.file {
			return nil
		}
		m.stop()
		return m.finish(msg)
	case spinner.TickMsg:
		if m.cancel == nil && m.reader == nil {
			return nil
		}
		var tick tea.Cmd
		m.wait, tick = m.wait.Update(msg)
		return tick
	case tea.KeyPressMsg, tea.PasteMsg:
		return m.input(msg)
	}
	return nil
}

func (m *making) stop() {
	m.cancel()
	m.cancel = nil
}

func (m *making) finish(msg resumeMsg) tea.Cmd {
	if errors.Is(msg.err, application.ErrChanged) {
		m.askSure(application.AskOver("Make a new one in its place?"), func() tea.Cmd { return m.make(true) })
		return nil
	}
	if msg.err != nil {
		m.askTop()
		return fail(msg.err)
	}
	m.made = newFiles(m.env, m.look, m.answers.Ready(), msg.made, writing.UserTips(writing.Summary))
	return nil
}

// askTop goes back to the last question.
func (m *making) askTop() {
	m.review = nil
	m.last()
}

func (m *making) askSure(f *ask.Field, then func() tea.Cmd) {
	m.sure, m.then = newPrompt(m.look, f), then
}

func (m *making) input(msg tea.Msg) tea.Cmd {
	switch {
	case m.cancel != nil:
		if isEscape(msg) {
			m.stop()
			m.askTop()
		}
		return nil
	case m.reader != nil:
		if isEscape(msg) {
			m.reader.stop()
			m.reader = nil
			m.askTop()
		}
		return nil
	case m.made != nil:
		open, closed := m.made.press(msg)
		if closed {
			return leave("")
		}
		return open
	case m.sure != nil:
		return m.answerSure(msg)
	case m.edit != nil:
		return m.editing(msg)
	case m.review != nil:
		return m.reviewed(msg)
	case m.questions.First() && !isEscape(msg):
		values, picked := m.asker.update(msg)
		if !picked {
			return nil
		}
		return m.begun(values[0])
	}
	finished, back, err := m.answer(msg)
	switch {
	case err != nil:
		return fail(err)
	case back:
		return leave("")
	case finished:
		return m.fillTop()
	}
	return nil
}

func (m *making) answerSure(msg tea.Msg) tea.Cmd {
	values, picked := []string{ask.No}, isEscape(msg)
	if !picked {
		if values, picked = m.sure.update(msg); !picked {
			return nil
		}
	}
	then := m.then
	m.sure, m.then = nil, nil
	if values[0] == ask.Yes {
		return then()
	}
	return nil
}

// begun answers what to do about the resume for this job.
func (m *making) begun(value string) tea.Cmd {
	own := m.file.OwnResume
	switch value {
	case application.Done:
		return leave("")
	case application.OpenOwn:
		return m.env.visit(m.file.ResumePath)
	case application.OpenPDF:
		return m.env.visit(own.PDF)
	case application.OpenWord:
		return m.env.visit(own.Word)
	case application.RemoveIt:
		m.askSure(own.AskRemove(), func() tea.Cmd {
			if err := m.env.Desk.RemoveResume(m.file, true); err != nil {
				return fail(err)
			}
			return leave("Removed the resume for this job.")
		})
		return nil
	}
	on := func() tea.Cmd {
		if err := m.questions.Take([]string{value}); err != nil {
			return fail(err)
		}
		m.turn()
		return nil
	}
	if own != nil && own.Changed && !m.over {
		m.askSure(application.AskOver("Make a new one in its place?"), func() tea.Cmd {
			m.over = true
			return on()
		})
		return nil
	}
	return on()
}

// fillTop gets the headline and the summary the way the user wants them.
func (m *making) fillTop() tea.Cmd {
	switch {
	case m.answers.Fill():
		return m.make(m.over)
	case m.answers.By != application.ByMe:
		return m.draftTop()
	}
	if m.top == nil {
		m.top = m.answers.OwnTop()
	}
	m.change()
	return nil
}

func (m *making) draftTop() tea.Cmd {
	by, err := check.Choose(m.env.Desk.Agents, m.answers.By, m.file.Profile.AI.Models)
	if err != nil {
		return fail(err)
	}
	file, order := m.file, m.file.Top(m.answers.Choice)
	ctx, r := newReader(by.Label())
	m.reader, m.review = r, nil
	return tea.Batch(m.wait.Tick, func() tea.Msg {
		defer close(r.done)
		p, err := file.Draft(ctx, order, by)
		return topMsg{r, p, err}
	})
}

// show shows the headline and the summary, and what the check found in them.
func (m *making) show(p *application.Piece) tea.Cmd {
	m.top = p
	found, err := m.file.Check(p)
	if err != nil {
		return fail(err)
	}
	m.found = found
	m.review = newPrompt(m.look, m.answers.AskTop(found))
	return nil
}

func (m *making) reviewed(msg tea.Msg) tea.Cmd {
	if isEscape(msg) {
		m.askTop()
		return nil
	}
	values, picked := m.review.update(msg)
	if !picked {
		return nil
	}
	switch values[0] {
	case application.ChangeTop:
		m.change()
		return nil
	case application.WriteAgain:
		return m.draftTop()
	case application.LeaveTopOut:
		m.answers.By = application.Nobody
		return m.fillTop()
	}
	m.answers.UseTop(m.top, m.found)
	return m.make(m.over)
}

const topHint = "The headline in the first line, then an empty line, then the summary: three lines at most."

func (m *making) change() {
	text := ""
	if m.top != nil {
		text = strings.TrimSpace(m.top.Text)
	}
	m.edit = newBox(m.look, &ask.Field{Ask: "Your headline and your summary", Hint: topHint, Input: ask.Pages, Picked: []string{text}})
}

func (m *making) editing(msg tea.Msg) tea.Cmd {
	if isEscape(msg) {
		before, text := m.edit.field.Picked[0], strings.TrimSpace(m.edit.area.Value())
		if m.edit = nil; m.review == nil {
			m.askTop()
		}
		if text != before {
			m.askSure(keepChanges(), func() tea.Cmd { return m.changed(text) })
		}
		return nil
	}
	values, picked := m.edit.update(msg)
	if !picked {
		return nil
	}
	m.edit = nil
	return m.changed(values[0])
}

func (m *making) changed(text string) tea.Cmd {
	p := *m.top
	p.Text = text
	return m.show(&p)
}

func (m *making) make(over bool) tea.Cmd {
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	env, file, choice := m.env, m.file, m.answers.Choice
	return tea.Batch(m.wait.Tick, func() tea.Msg {
		made, err := env.Desk.Resume(ctx, file, choice, over)
		return resumeMsg{file, made, err}
	})
}

func (m *making) keys() []key.Binding {
	back := bind("esc", "back", "esc")
	switch {
	case m.cancel != nil, m.reader != nil:
		return []key.Binding{bind("esc", "stop", "esc")}
	case m.made != nil:
		return append(m.made.keys(), back)
	case m.sure != nil:
		return append(m.sure.keys(), back)
	case m.edit != nil:
		return []key.Binding{bind("tab", "check it", "tab"), back}
	case m.review != nil:
		return append(m.review.keys(), back)
	}
	return m.asking.keys()
}

func (m *making) view(width, height int) string {
	switch {
	case m.cancel != nil:
		return m.look.chosen.Render(m.wait.View()) + " Making your resume…"
	case m.reader != nil:
		return m.look.chosen.Render(m.wait.View()) + " " + m.reader.name + " is writing a headline and a summary…\n\n" + m.look.hint(aiNeedsAWhile, width)
	case m.made != nil:
		return m.made.view(width, height)
	case m.sure != nil:
		return m.sure.view(width, height)
	case m.edit != nil:
		return m.edit.view(width, height)
	case m.review != nil:
		return m.reviewView(width, height)
	}
	return m.asker.view(width, height)
}

func (m *making) reviewView(width, height int) string {
	text := lipgloss.NewStyle().Width(width)
	headline, summary := writing.Top(m.top.Text)
	parts := []string{m.look.title.Render("On top of your resume")}
	if m.top.By != "" {
		parts[0] += "\n" + m.look.dim.Render("Written by "+m.top.By)
	}
	if headline != "" {
		parts = append(parts, m.look.strong.Width(width).Render(oneLine(headline)))
	}
	if summary != "" {
		parts = append(parts, text.Render(oneLine(summary)))
	}
	var list []string
	for _, f := range m.found {
		sign := m.look.unsure.Render("·")
		if f.Fix {
			sign = m.look.bad.Render("!")
		}
		list = append(list, m.look.item(sign, f.Line(), width))
	}
	ask := m.review.view(width, height)
	room := height - lipgloss.Height(ask) - 1
	body := strings.Join(parts, "\n\n")
	if len(list) > 0 {
		body += "\n\n" + strings.Join(list, "\n")
	}
	return lipgloss.NewStyle().MaxHeight(max(smallestBody, room)).Render(body) + "\n\n" + ask
}
