package tui

import (
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/DalyChouikh/jobproof/internal/setup"
)

// again offers to read the resumes once more.
type again struct {
	env     Env
	session *setup.Session
	*few
}

func newAgain(env Env, l *look, s *setup.Session) *again {
	a := &again{env: env, session: s}
	a.few = newFew(l, "", s.AskToReadAgain(func(news string) { a.notice = news }))
	return a
}

func (a *again) keys() []key.Binding { return append(a.asker.keys(), bind("esc", "later", "esc")) }

func (a *again) update(msg tea.Msg) tea.Cmd {
	finished, back, err := a.answer(msg)
	switch {
	case err != nil:
		return tea.Sequence(leave(""), fail(err))
	case finished && len(a.session.Waiting()) > 0:
		return replace(newFound(a.env, a.look, a.session))
	case finished, back:
		return leave(a.notice)
	}
	return nil
}
