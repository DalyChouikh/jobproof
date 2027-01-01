package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/DalyChouikh/jobproof/internal/ask"
	"github.com/DalyChouikh/jobproof/internal/profile"
)

// few asks one or two things on a screen of their own.
type few struct {
	asking
	notice string // says that the answers are saved
}

func newFew(l *look, notice string, questions ...ask.Question) *few {
	return &few{newAsking(l, questions...), notice}
}

func (f *few) start() tea.Cmd { return nil }

func (f *few) update(msg tea.Msg) tea.Cmd {
	switch msg.(type) {
	case tea.KeyPressMsg, tea.PasteMsg:
	default:
		return nil
	}
	finished, back, err := f.answer(msg)
	switch {
	case err != nil:
		return fail(err)
	case back:
		return leave("")
	case finished:
		return leave(f.notice)
	}
	return nil
}

func contactSentence(c profile.Contact) string {
	if s := joined(c.Name, c.Reach); s != "" {
		return s
	}
	return "Nothing yet. I ask when a letter or a resume needs it."
}

func sampleSentence(saved string) string {
	if saved == "" {
		return "None. With a text of your own, a draft sounds more like you."
	}
	return "“" + short(oneLine(saved), nameColumn*4) + "”"
}
