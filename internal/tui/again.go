package tui

import (
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/DalyChouikh/jobproof/internal/ask"
	"github.com/DalyChouikh/jobproof/internal/setup"
)

// again offers to read the resumes once more, because this jobproof finds more in them.
type again struct {
	env     Env
	look    *look
	session *setup.Session
	*prompt
}

func newAgain(env Env, l *look, s *setup.Session) *again {
	return &again{env, l, s, newPrompt(l, &ask.Field{
		Ask:     "Shall I read your resume files again?",
		Hint:    "This jobproof finds more in them: the place, the tools and the links of each job and project, your certificates, your headline and your summary. A resume for a job needs that. You see everything before I save it.",
		Options: []ask.Option{{Value: ask.Yes, Label: "Yes, show me what you find"}, {Value: ask.No, Label: "No, keep what I have"}},
	})}
}

func (a *again) start() tea.Cmd { return nil }

func (a *again) keys() []key.Binding { return append(a.prompt.keys(), bind("esc", "later", "esc")) }

func (a *again) update(msg tea.Msg) tea.Cmd {
	if isEscape(msg) {
		return leave("")
	}
	values, picked := a.prompt.update(msg)
	switch {
	case !picked:
		return nil
	case values[0] == ask.No:
		if err := a.session.KeepReading(); err != nil {
			return fail(err)
		}
		return leave("")
	}
	if err := a.session.ReadAgain(); err != nil {
		return tea.Sequence(leave(""), fail(err))
	}
	if len(a.session.Waiting()) == 0 {
		return leave("I found nothing new.")
	}
	return replace(newFound(a.env, a.look, a.session))
}
