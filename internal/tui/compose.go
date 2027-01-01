package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/DalyChouikh/jobproof/internal/application"
	"github.com/DalyChouikh/jobproof/internal/writing"
)

// compose asks what only the user knows, then opens the text.
type compose struct {
	env     Env
	file    *application.Case
	answers *application.Compose
	asking
}

func newCompose(env Env, l *look, c *application.Case, o writing.Order) *compose {
	x := &compose{env: env, file: c, answers: env.Desk.Compose(c, o)}
	x.asking = asking{look: l, questions: x.answers.Questions}
	x.turn()
	return x
}

func (x *compose) start() tea.Cmd { return nil }

func (x *compose) update(msg tea.Msg) tea.Cmd {
	switch msg.(type) {
	case tea.KeyPressMsg, tea.PasteMsg:
	default:
		return nil
	}
	finished, back, err := x.answer(msg)
	switch {
	case err != nil:
		return fail(err)
	case back:
		return leave("")
	case finished:
		return replace(newOrder(x.env, x.look, x.file, x.answers.Order, x.answers.By))
	}
	return nil
}
