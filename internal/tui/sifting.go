package tui

import (
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/DalyChouikh/jobproof/internal/ask"
	"github.com/DalyChouikh/jobproof/internal/sift"
)

type siftedMsg struct{ picked []sift.Tag }

// sifting lets the user choose which jobs of a list to see.
type sifting struct{ *prompt }

func openSifting(l *jobList) tea.Cmd {
	tags := make([][]sift.Tag, len(l.all))
	for i, x := range l.all {
		tags[i] = x.tags
	}
	var options []ask.Option
	for _, f := range sift.Facets(tags) {
		options = append(options, ask.Option{Value: string(f.Tag), Label: f.String()})
	}
	if len(options) == 0 {
		return say("These jobs have nothing that tells them apart.")
	}
	var picked []string
	for _, t := range l.picked {
		picked = append(picked, string(t))
	}
	return open(sifting{newPrompt(l.look, &ask.Field{Ask: "Which jobs do you want to see?", Options: options, Picked: picked, Many: true, Optional: true})})
}

func (s sifting) start() tea.Cmd { return nil }

func (s sifting) keys() []key.Binding {
	return append(s.prompt.keys(), bind("esc", "back", "esc"))
}

func (s sifting) update(msg tea.Msg) tea.Cmd {
	if isEscape(msg) && !s.escape() {
		return leave("")
	}
	values, done := s.prompt.update(msg)
	if !done {
		return nil
	}
	var picked []sift.Tag
	for _, v := range values {
		picked = append(picked, sift.Tag(v))
	}
	return tea.Sequence(leave(""), func() tea.Msg { return siftedMsg{picked} })
}

func siftKey() key.Binding { return bind("f", "filter", "f") }

func isEscape(msg tea.Msg) bool {
	press, ok := msg.(tea.KeyPressMsg)
	return ok && press.String() == "esc"
}
