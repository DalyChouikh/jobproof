package tui

import (
	"context"
	"slices"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"

	"github.com/DalyChouikh/jobproof/internal/application"
	"github.com/DalyChouikh/jobproof/internal/resume"
	"github.com/DalyChouikh/jobproof/internal/setup"
)

const (
	makeOne = "make"
	openOwn = "own"
)

// making says which resume to send, and makes one for this job when the user wants it.
type making struct {
	env    Env
	look   *look
	file   *application.Case
	choice resume.Choice
	made   *files
	cancel context.CancelFunc
	wait   spinner.Model
	asking
}

type resumeMsg struct {
	file *application.Case
	made *application.Made
	err  error
}

func newMaking(env Env, l *look, c *application.Case) *making {
	m := &making{env: env, look: l, file: c, choice: resume.Suggest(c.Profile, c.Score), wait: spinner.New(spinner.WithSpinner(spinner.MiniDot))}
	m.questions = append([]question{{ask: m.whether, take: func([]string) error { return nil }}}, contact(env, l, c, true)...)
	m.questions = append(m.questions, m.entries(), m.skills())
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
	if m.file.OwnResume != nil {
		f.Ask, f.Hint = "Make another resume for this job?", resumeNote(m.file)
		f.Options = []setup.Option{{Value: done, Label: "No, that one is fine"}, {Value: makeOne, Label: "Yes, and keep the first one"}}
	}
	if len(m.file.Profile.Career) == 0 {
		f.Ask, f.Hint = "I know no job, project or study of yours yet", n.Why+" Add your resume in your profile first. Then I can pick the lines that fit a job."
		f.Options = []setup.Option{{Value: done, Label: "Back"}}
	}
	if m.env.Show != nil && m.file.ResumePath != "" {
		f.Options = append(f.Options, setup.Option{Value: openOwn, Label: "Open my own file"})
	}
	return newPrompt(m.look, f)
}

func (m *making) entries() question {
	return question{
		ask: func() asker {
			return newPrompt(m.look, &setup.Field{Ask: "What goes in?", Hint: "I picked what fits this job best. Each line stays as you wrote it.", Many: true, Options: entries(m.file), Picked: m.choice.Entries})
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
			all := resume.Suggest(m.file.Profile, m.file.Score).Skills
			if len(all) == 0 {
				return nil
			}
			f := &setup.Field{Ask: "Which skills do you show?", Hint: "Those that the ad asks for come first. Leave out what you wouldn't want a question about.", Many: true, Optional: true, Picked: m.choice.Skills}
			for _, s := range all {
				label := s
				if slices.Contains(m.file.Need.Absent, s) {
					label += "  not in " + m.file.Need.Send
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

func (m *making) start() tea.Cmd { return nil }

func (m *making) quit() {
	if m.cancel != nil {
		m.cancel()
	}
}

func (m *making) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case resumeMsg:
		if m.cancel == nil || msg.file != m.file {
			return nil
		}
		m.stop()
		if msg.err != nil {
			return fail(msg.err)
		}
		m.made = newFiles(m.env, m.look, "Your resume for this job is ready. Every line is your own.", msg.made)
		return nil
	case spinner.TickMsg:
		if m.cancel == nil {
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

func (m *making) input(msg tea.Msg) tea.Cmd {
	switch {
	case m.cancel != nil:
		if isEscape(msg) {
			m.stop()
		}
		return nil
	case m.made != nil:
		open, closed := m.made.press(msg)
		if closed {
			return leave("")
		}
		return open
	case m.at == 0 && !isEscape(msg):
		values, picked := m.asker.update(msg)
		if !picked {
			return nil
		}
		switch values[0] {
		case done:
			return leave("")
		case openOwn:
			return m.env.visit(m.file.ResumePath)
		}
		if !m.step(1) {
			return m.make()
		}
		return nil
	}
	finished, back, err := m.answer(msg)
	switch {
	case err != nil:
		return fail(err)
	case back:
		return leave("")
	case finished:
		return m.make()
	}
	return nil
}

func (m *making) make() tea.Cmd {
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	env, file, choice := m.env, m.file, m.choice
	return tea.Batch(m.wait.Tick, func() tea.Msg {
		made, err := env.Desk.Resume(ctx, file, choice)
		return resumeMsg{file, made, err}
	})
}

func (m *making) keys() []key.Binding {
	if m.cancel != nil {
		return []key.Binding{bind("esc", "stop", "esc")}
	}
	if m.made != nil {
		return append(m.made.keys(), bind("esc", "back", "esc"))
	}
	return m.asking.keys()
}

func (m *making) view(width, height int) string {
	switch {
	case m.cancel != nil:
		return m.look.chosen.Render(m.wait.View()) + " Making your resume…"
	case m.made != nil:
		return m.made.view(width, height)
	}
	return m.asker.view(width, height)
}
