package tui

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/DalyChouikh/jobproof/internal/application"
	"github.com/DalyChouikh/jobproof/internal/ask"
	"github.com/DalyChouikh/jobproof/internal/writing"
)

// flow asks for one thing that the application needs, and shows the work in between.
type flow struct {
	env   Env
	look  *look
	file  *application.Case
	steps *application.Flow
	asker
	keep *prompt // asks about the changes in a long text
	work *reader
	wait spinner.Model
}

type workedMsg struct {
	by   *reader
	take func() error
}

func newFlow(env Env, l *look, c *application.Case, steps *application.Flow) *flow {
	f := &flow{env: env, look: l, file: c, steps: steps, wait: spinner.New(spinner.WithSpinner(spinner.MiniDot))}
	f.turn()
	return f
}

// start also runs when the flow begins with work.
func (f *flow) start() tea.Cmd {
	if t := f.steps.Task(); t != nil && f.work == nil {
		return f.begin(t)
	}
	return nil
}

func (f *flow) quit() { f.work.quit() }

func (f *flow) turn() {
	if q := f.steps.Field(); q != nil {
		f.asker = newAsker(f.look, q)
	}
}

func (f *flow) goOn() tea.Cmd {
	if t := f.steps.Task(); t != nil {
		return f.begin(t)
	}
	if f.steps.Field() != nil {
		f.turn()
		return nil
	}
	if p := f.steps.Written; p != nil {
		return replace(newDraft(f.env, f.look, f.file, p))
	}
	return leave(f.steps.Said)
}

func (f *flow) begin(t *application.Task) tea.Cmd {
	ctx, r := newReader(t.Says)
	f.work = r
	return tea.Batch(f.wait.Tick, func() tea.Msg {
		defer close(r.done)
		return workedMsg{r, t.Do(ctx)}
	})
}

func (f *flow) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case workedMsg:
		if f.work == nil || msg.by != f.work {
			return nil
		}
		f.work.stop()
		f.work = nil
		err := msg.take()
		next := f.goOn()
		if err != nil && !errors.Is(err, context.Canceled) {
			return tea.Sequence(next, fail(err))
		}
		return next
	case spinner.TickMsg:
		if f.work == nil {
			return nil
		}
		var tick tea.Cmd
		f.wait, tick = f.wait.Update(msg)
		return tick
	case tea.KeyPressMsg, tea.PasteMsg:
		return f.input(msg)
	}
	return nil
}

func (f *flow) input(msg tea.Msg) tea.Cmd {
	escapes := isEscape(msg)
	switch {
	case f.work != nil:
		if escapes {
			f.work.stop()
		}
		return nil
	case f.keep != nil:
		return f.kept(msg)
	case escapes && f.asker.escape():
		return nil
	case escapes:
		if b, ok := f.asker.(*box); ok && b.changed() {
			f.keep = newPrompt(f.look, keepChanges())
			return nil
		}
		return f.back()
	}
	values, done := f.asker.update(msg)
	if !done {
		return nil
	}
	if path := f.steps.Opens(values); path != "" {
		return f.env.visit(path)
	}
	return f.take(values)
}

func (f *flow) take(values []string) tea.Cmd {
	before := f.steps.Field()
	if err := f.steps.Take(values); err != nil {
		if f.steps.Field() != before {
			f.turn()
		}
		return fail(err)
	}
	return f.goOn()
}

func (f *flow) back() tea.Cmd {
	if !f.steps.Back() {
		return leave("")
	}
	return f.goOn()
}

func keepChanges() *ask.Field {
	return &ask.Field{Ask: "Keep your changes?", Options: []ask.Option{{Value: ask.Yes, Label: "Yes, keep them"}, {Value: ask.No, Label: "No, go back to the text before"}}}
}

func (f *flow) kept(msg tea.Msg) tea.Cmd {
	if isEscape(msg) {
		f.keep = nil
		return nil
	}
	values, done := f.keep.update(msg)
	if !done {
		return nil
	}
	f.keep = nil
	if values[0] == ask.No {
		return f.back()
	}
	return f.take([]string{f.asker.(*box).text()})
}

func (f *flow) keys() []key.Binding {
	back := bind("esc", "back", "esc")
	switch {
	case f.work != nil:
		return []key.Binding{bind("esc", "stop", "esc")}
	case f.keep != nil:
		return append(f.keep.keys(), back)
	}
	if b, ok := f.asker.(*box); ok && b.lines {
		return []key.Binding{bind(b.next(), "check it", b.next()), back}
	}
	return append(f.asker.keys(), back)
}

func (f *flow) view(width, height int) string {
	switch {
	case f.work != nil:
		line := f.look.chosen.Render(f.wait.View()) + " " + f.work.name + "…"
		if t := f.steps.Task(); t != nil && t.Hint != "" {
			line += "\n\n" + f.look.hint(t.Hint, width)
		}
		return line
	case f.keep != nil:
		return f.keep.view(width, height)
	}
	question, above := f.asker.view(width, height), ""
	switch {
	case f.steps.Top != nil:
		above = f.top(f.steps.Top, width)
	case f.steps.Files != nil:
		above = f.files(f.steps.Files, width)
	default:
		return question
	}
	room := max(smallestBody, height-lipgloss.Height(question)-1)
	return lipgloss.NewStyle().MaxHeight(room).Render(above) + "\n\n" + question
}

func (f *flow) top(t *application.Top, width int) string {
	parts := []string{f.look.title.Render("On top of your resume")}
	if t.Piece.By != "" {
		parts[0] += "\n" + f.look.dim.Render("Written by "+t.Piece.By)
	}
	headline, summary := writing.Top(t.Piece.Text)
	if headline != "" {
		parts = append(parts, f.look.strong.Width(width).Render(oneLine(headline)))
	}
	if summary != "" {
		parts = append(parts, lipgloss.NewStyle().Width(width).Render(oneLine(summary)))
	}
	var list []string
	for _, x := range t.Found {
		sign := f.look.unsure.Render("·")
		if x.Fix {
			sign = f.look.bad.Render("!")
		}
		list = append(list, f.look.item(sign, x.Line(), width))
	}
	if len(list) > 0 {
		parts = append(parts, strings.Join(list, "\n"))
	}
	return strings.Join(parts, "\n\n")
}

func (f *flow) files(made *application.Files, width int) string {
	name := filepath.Base(made.Word)
	if made.PDF != "" {
		name += ", and the same as PDF"
	}
	lines := []string{f.look.item(f.look.good.Render("✓"), made.Title+" "+made.About, width), f.look.item(" ", name, width), f.look.dim.Render(f.look.item(" ", "in "+filepath.Dir(made.Word), width))}
	for _, n := range made.Remarks() {
		lines = append(lines, f.look.item(f.look.unsure.Render("!"), n, width))
	}
	for _, t := range made.Tips {
		lines = append(lines, f.look.dim.Render(f.look.item("·", t.Say+" ("+t.Guide+")", width)))
	}
	return strings.Join(lines, "\n")
}
