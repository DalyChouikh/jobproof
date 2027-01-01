package tui

import (
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/DalyChouikh/jobproof/internal/ask"
)

// asker is a prompt or a box.
type asker interface {
	update(tea.Msg) (values []string, done bool)
	escape() bool
	view(width, height int) string
	keys() []key.Binding
}

func newAsker(l *look, f *ask.Field) asker {
	if f.Input == ask.Box || f.Input == ask.Pages {
		return newBox(l, f)
	}
	return newPrompt(l, f)
}

// asking draws questions one by one, and goes back with esc.
type asking struct {
	asker
	look      *look
	questions *ask.Questions
}

func newAsking(l *look, questions ...ask.Question) asking {
	a := asking{look: l, questions: ask.InOrder(questions...)}
	a.turn()
	return a
}

// turn draws the question whose turn it is. It returns false when there is none.
func (a *asking) turn() bool {
	f := a.questions.Field()
	if f == nil {
		return false
	}
	a.asker = newAsker(a.look, f)
	return true
}

func (a *asking) last() {
	a.questions.Last()
	a.turn()
}

// answer returns finished after the last question, and back before the first one.
func (a *asking) answer(msg tea.Msg) (finished, back bool, err error) {
	if isEscape(msg) {
		if a.asker.escape() {
			return false, false, nil
		}
		if !a.questions.Back() {
			return false, true, nil
		}
		a.turn()
		return false, false, nil
	}
	values, done := a.asker.update(msg)
	if !done {
		return false, false, nil
	}
	if err := a.questions.Take(values); err != nil {
		return false, false, err
	}
	return !a.turn(), false, nil
}

func (a *asking) keys() []key.Binding { return append(a.asker.keys(), bind("esc", "back", "esc")) }
