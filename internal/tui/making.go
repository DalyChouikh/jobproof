package tui

import (
	"context"
	"errors"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/DalyChouikh/jobproof/internal/application"
	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/resume"
	"github.com/DalyChouikh/jobproof/internal/setup"
	"github.com/DalyChouikh/jobproof/internal/writing"
)

const (
	makeOne  = "make"
	openOwn  = "own"
	removeIt = "remove"
	fromOwn  = "from-own"  // the headline and summary of the user's own file
	fromLast = "from-last" // of the resume made before
	useTop   = "use"
	changeIt = "change"
	another  = "another"
	onePage  = "1"
	twoPages = "2"
)

// making says which resume to send, and makes one for this job when the user wants it.
type making struct {
	env    Env
	look   *look
	file   *application.Case
	choice resume.Choice
	last   resume.Choice // of the resume made before, or the suggestion
	over   bool          // the user's own changes in the last one may go
	topBy  string        // how the user wants the headline and the summary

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
	m := &making{env: env, look: l, file: c, choice: c.Choice(), wait: spinner.New(spinner.WithSpinner(spinner.MiniDot))}
	m.last = m.choice
	take := func([]string) error { return nil }
	m.questions = append([]question{{ask: m.whether, take: take}}, contact(env, l, c.Profile, c.Reach(), true, false)...)
	m.questions = append(m.questions, m.entries(), m.skills(), m.pages(), m.onTop())
	m.begin()
	return m
}

func (m *making) whether() asker {
	n := m.file.Need
	f := &setup.Field{Ask: "Send " + n.Send, Hint: n.Why, Options: []setup.Option{{Value: done, Label: "Good, I send that one"}, {Value: makeOne, Label: "Make one for this job anyway"}}}
	if n.Needed {
		f.Ask = "Make a resume for this job?"
		f.Options = []setup.Option{{Value: makeOne, Label: "Yes, from the lines of my own resume"}, {Value: done, Label: "No, I change my own file"}}
	}
	if len(m.file.Profile.Career) == 0 {
		f.Ask, f.Hint = "I know no job, project or study of yours yet", n.Why+" Add your resume in your profile first. Then I can pick the lines that fit a job."
		f.Options = []setup.Option{{Value: done, Label: "Back"}}
	}
	own := m.file.OwnResume
	if own != nil {
		f.Ask, f.Hint = "You have a resume for this job", resumeNote(m.file)
		if own.Changed {
			f.Hint += ". You changed it yourself since then."
		}
		f.Options = []setup.Option{{Value: done, Label: "Good, I send that one"}}
		if m.env.Show != nil {
			if own.PDF != "" {
				f.Options = append(f.Options, setup.Option{Value: openPDF, Label: "Look at the PDF"})
			}
			f.Options = append(f.Options, setup.Option{Value: openWord, Label: "Change it in Word"})
		}
		f.Options = append(f.Options, setup.Option{Value: makeOne, Label: "Make a new one in its place"}, setup.Option{Value: removeIt, Label: "Remove it"})
	}
	if own == nil && m.env.Show != nil && m.file.ResumePath != "" {
		f.Options = append(f.Options, setup.Option{Value: openOwn, Label: "Open my own file"})
	}
	return newPrompt(m.look, f)
}

func (m *making) start() tea.Cmd { return nil }

func (m *making) entries() question {
	return question{
		ask: func() asker {
			hint := "I picked what fits this job best. Each line stays as you wrote it."
			if n := m.file.Need.Send; n != "" {
				hint = "I keep the order and the headings of " + n + ", and picked what fits this job best. Each line stays as you wrote it."
			}
			return newPrompt(m.look, &setup.Field{Ask: "What goes in?", Hint: hint, Many: true, Options: entries(m.file), Picked: m.choice.Entries})
		},
		take: func(v []string) error {
			m.choice.Entries = v
			return nil
		},
	}
}

func (m *making) skills() question {
	return question{
		ask: func() asker {
			all := m.file.Plan().Skills()
			if len(all) == 0 {
				return nil
			}
			f := &setup.Field{Ask: "Which skills do you show?", Hint: "Leave out what you wouldn't want a question about.", Many: true, Optional: true, Picked: m.choice.Skills}
			for _, s := range all {
				label := s
				if slices.Contains(m.file.Need.Absent, s) {
					label += "  the ad names it, and it isn't in " + m.file.Need.Send
				}
				f.Options = append(f.Options, setup.Option{Value: s, Label: label})
			}
			return newPrompt(m.look, f)
		},
		take: func(v []string) error {
			m.choice.Skills = v
			return nil
		},
	}
}

func (m *making) pages() question {
	return question{
		ask: func() asker {
			picked := twoPages
			if m.choice.Pages == 1 {
				picked = onePage
			}
			return newPrompt(m.look, &setup.Field{Ask: "How long may it be?", Hint: "What fits this job least goes first when there is no room.", Options: []setup.Option{{Value: twoPages, Label: "Two pages at most"}, {Value: onePage, Label: "One page"}}, Picked: []string{picked}})
		},
		take: func(v []string) error {
			m.choice.Pages = resume.MostPages
			if v[0] == onePage {
				m.choice.Pages = 1
			}
			return nil
		},
	}
}

// onTop asks for the headline and the summary, the only words that aren't the user's lines.
func (m *making) onTop() question {
	return question{
		ask: func() asker {
			own := m.file.Plan().Sheet
			f := &setup.Field{Ask: "What stands on top?", Hint: "A headline and two or three lines about you, for this one job."}
			add := func(value, label string) { f.Options = append(f.Options, setup.Option{Value: value, Label: label}) }
			ais := check.Installed(m.env.Agents, m.file.Profile.AI.Models)
			picked, caution := nobody, ""
			for _, a := range ais {
				add(a.ID(), a.Label()+" writes them for this job")
				if a.ID() == m.file.Profile.AI.Use {
					picked, caution = a.ID(), " "+a.Caution()
				}
			}
			if own.Headline+own.Summary != "" {
				add(fromOwn, "Those of "+m.file.Need.Send)
				if picked == nobody {
					picked = fromOwn
				}
			}
			if m.last.Headline+m.last.Summary != "" && (m.last.Headline != own.Headline || m.last.Summary != own.Summary) {
				add(fromLast, "Those of the resume I made before")
				picked = fromLast
			}
			add(byMe, "I write them myself")
			add(nobody, "Nothing")
			if len(ais) > 0 {
				f.Hint += " An AI gets the ad and the facts of what you picked, not your name or your contact. I check what it writes, and you see it before it goes in." + caution
			}
			if m.topBy != "" {
				picked = m.topBy
			}
			f.Picked = []string{picked}
			return newPrompt(m.look, f)
		},
		take: func(v []string) error {
			m.topBy = v[0]
			return nil
		},
	}
}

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
		m.askSure(changedQuestion("Make a new one in its place?"), func() tea.Cmd { return m.make(true) })
		return nil
	}
	if msg.err != nil {
		m.askTop()
		return fail(msg.err)
	}
	title := "Your resume for this job is ready. Every line is your own."
	if m.choice.TopBy != "" {
		title = "Your resume for this job is ready. " + m.choice.TopBy + " wrote the headline and the summary, and every other line is your own."
	}
	m.made = newFiles(m.env, m.look, title, msg.made, writing.UserTips(writing.Summary))
	return nil
}

// askTop goes back to the last question.
func (m *making) askTop() {
	m.review = nil
	m.at = len(m.questions)
	m.step(-1)
}

func (m *making) askSure(f *setup.Field, then func() tea.Cmd) {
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
	case m.at == 0 && !isEscape(msg):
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
	values, picked := []string{no}, isEscape(msg)
	if !picked {
		if values, picked = m.sure.update(msg); !picked {
			return nil
		}
	}
	then := m.then
	m.sure, m.then = nil, nil
	if values[0] == yes {
		return then()
	}
	return nil
}

// begun answers what to do about the resume for this job.
func (m *making) begun(value string) tea.Cmd {
	own := m.file.OwnResume
	switch value {
	case done:
		return leave("")
	case openOwn:
		return m.env.visit(m.file.ResumePath)
	case openPDF:
		return m.env.visit(own.PDF)
	case openWord:
		return m.env.visit(own.Word)
	case removeIt:
		hint := "This deletes " + bothFiles(own) + "."
		if own.Changed {
			hint += " You changed the Word file yourself, and your changes are gone then."
		}
		m.askSure(&setup.Field{Ask: "Remove the resume for this job?", Hint: hint, Options: []setup.Option{{Value: no, Label: "No, keep it"}, {Value: yes, Label: "Yes, delete the files"}}}, func() tea.Cmd {
			if err := m.env.Desk.RemoveResume(m.file, true); err != nil {
				return fail(err)
			}
			return leave("Removed the resume for this job.")
		})
		return nil
	}
	on := func() tea.Cmd {
		m.step(1)
		return nil
	}
	if own != nil && own.Changed && !m.over {
		m.askSure(changedQuestion("Make a new one in its place?"), func() tea.Cmd {
			m.over = true
			return on()
		})
		return nil
	}
	return on()
}

// fillTop gets the headline and the summary the way the user wants them.
func (m *making) fillTop() tea.Cmd {
	own := m.file.Plan().Sheet
	m.choice.Headline, m.choice.Summary, m.choice.TopBy, m.choice.Confirmed = "", "", "", nil
	switch m.topBy {
	case nobody:
	case fromOwn:
		m.choice.Headline, m.choice.Summary = own.Headline, own.Summary
	case fromLast:
		m.choice.Headline, m.choice.Summary, m.choice.TopBy, m.choice.Confirmed = m.last.Headline, m.last.Summary, m.last.TopBy, m.last.Confirmed
	case byMe:
		if m.top == nil {
			start := m.choice
			start.Headline, start.Summary = own.Headline, own.Summary
			m.top = m.file.TopPiece(start)
		}
		m.change()
		return nil
	default:
		return m.draftTop()
	}
	return m.make(m.over)
}

func (m *making) draftTop() tea.Cmd {
	by, err := check.Choose(m.env.Agents, m.topBy, m.file.Profile.AI.Models)
	if err != nil {
		return fail(err)
	}
	file, order := m.file, m.file.Top(m.choice)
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
	use, change := setup.Option{Value: useTop, Label: "Yes, use it"}, setup.Option{Value: changeIt, Label: "Change it"}
	f := &setup.Field{Ask: "Is that right?", Options: []setup.Option{use, change}}
	if writing.ToFix(found) > 0 {
		use.Label = "All of it is true, use it"
		f.Ask, f.Hint = "What now?", "I can't find this in what you told me. Use it only if you could prove it in an interview."
		f.Options = []setup.Option{change, use}
	}
	if m.topBy != byMe {
		f.Options = append(f.Options, setup.Option{Value: another, Label: "Let the AI write it again"})
	}
	f.Options = append(f.Options, setup.Option{Value: nobody, Label: "Leave both out"})
	m.review = newPrompt(m.look, f)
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
	case changeIt:
		m.change()
		return nil
	case another:
		return m.draftTop()
	case nobody:
		m.topBy = nobody
		return m.fillTop()
	}
	for _, f := range writing.Fixes(m.found) {
		m.top.Confirm(f.Words)
	}
	m.choice = m.top.WithTop(m.choice)
	return m.make(m.over)
}

const topHint = "The headline in the first line, then an empty line, then the summary: three lines at most."

func (m *making) change() {
	text := ""
	if m.top != nil {
		text = strings.TrimSpace(m.top.Text)
	}
	m.edit = newBox(m.look, &setup.Field{Ask: "Your headline and your summary", Hint: topHint, Picked: []string{text}}, true)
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
	env, file, choice := m.env, m.file, m.choice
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
