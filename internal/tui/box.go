package tui

import (
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/DalyChouikh/jobproof/internal/ask"
)

const boxHeight = 5

// box asks for something longer, in a field that shows all of it. Enter goes on, or
// starts a new line where the text can have several.
type box struct {
	look  *look
	field *ask.Field
	area  textarea.Model
	lines bool
	error string
}

func newBox(l *look, f *ask.Field) *box {
	b := &box{look: l, field: f, area: l.area(), lines: f.Input == ask.Pages}
	if f.Example != "" {
		b.area.Placeholder = "For example: " + f.Example
	}
	if len(f.Picked) > 0 {
		b.area.SetValue(f.Picked[0])
	}
	return b
}

func (b *box) next() string {
	if b.lines {
		return "tab"
	}
	return "enter"
}

func (b *box) text() string { return strings.TrimSpace(b.area.Value()) }

// changed is only about long texts, because a short answer is soon typed again.
func (b *box) changed() bool {
	return b.lines && len(b.field.Picked) > 0 && b.text() != strings.TrimSpace(b.field.Picked[0])
}

func (b *box) update(msg tea.Msg) (values []string, done bool) {
	switch m := msg.(type) {
	case tea.KeyPressMsg:
		b.error = ""
		if m.String() == b.next() {
			value := b.text()
			if err := b.field.Check([]string{value}); err != nil {
				b.error = said(err.Error())
				return nil, false
			}
			return []string{value}, true
		}
	case tea.PasteMsg:
		if !b.lines {
			msg = tea.PasteMsg{Content: strings.Join(strings.Fields(m.Content), " ")}
		}
	}
	b.area, _ = b.area.Update(msg)
	return nil, false
}

func (b *box) escape() bool { return false }

// goesOn names the key that sends a typed answer, also when the answer can stay empty.
func goesOn(f *ask.Field, typed string) string {
	if f.Optional && strings.TrimSpace(typed) == "" {
		return "skip"
	}
	return "continue"
}

func (b *box) keys() []key.Binding {
	return []key.Binding{bind(b.next(), goesOn(b.field, b.text()), b.next())}
}

func (b *box) view(width, height int) string {
	head := b.look.title.Width(width).Render(b.field.Ask)
	if b.field.Hint != "" {
		head += "\n" + b.look.hint(b.field.Hint, width)
	}
	foot := ""
	if b.error != "" {
		foot = "\n\n" + b.look.bad.Width(width).Render("! "+b.error)
	}
	free := height - lipgloss.Height(head) - 1
	if foot != "" {
		free -= lipgloss.Height(foot) - 1
	}
	if !b.lines {
		free = min(free, boxHeight)
	}
	b.area.SetWidth(width)
	b.area.SetHeight(max(1, free))
	return head + "\n\n" + b.area.View() + foot
}
