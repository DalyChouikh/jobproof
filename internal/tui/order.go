package tui

import (
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/DalyChouikh/jobproof/internal/order"
	"github.com/DalyChouikh/jobproof/internal/setup"
)

type orderMsg struct{ by order.By }

// ordering lets the user choose how both lists of jobs are sorted.
type ordering struct {
	*prompt
	env Env
}

func newOrdering(env Env, l *look, now order.By) ordering {
	var options []setup.Option
	for _, by := range order.All {
		options = append(options, setup.Option{Value: string(by), Label: by.Label()})
	}
	return ordering{newPrompt(l, &setup.Field{
		Ask: "How do you want to sort jobs?", Hint: "I remember it. “Can't apply” always comes last.", Options: options, Picked: []string{string(now)},
	}), env}
}

func (o ordering) start() tea.Cmd { return nil }

func (o ordering) keys() []key.Binding {
	return append(o.prompt.keys(), bind("esc", "back", "esc"))
}

func (o ordering) update(msg tea.Msg) tea.Cmd {
	if isEscape(msg) {
		return leave("")
	}
	values, done := o.prompt.update(msg)
	if !done {
		return nil
	}
	by := order.By(values[0])
	if err := o.env.Desk.SaveOrder(by); err != nil {
		return tea.Sequence(leave(""), fail(err))
	}
	return tea.Sequence(leave(""), func() tea.Msg { return orderMsg{by} })
}

func orderKey() key.Binding { return bind("b", "sort by", "b") }
