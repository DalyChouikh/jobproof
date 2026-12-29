package tui

import (
	"path/filepath"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/DalyChouikh/jobproof/internal/application"
	"github.com/DalyChouikh/jobproof/internal/setup"
	"github.com/DalyChouikh/jobproof/internal/writing"
)

const (
	openPDF  = "pdf"
	openWord = "word"
	done     = "done"
)

// files says where a letter or a resume is, and opens it.
type files struct {
	env   Env
	look  *look
	title string
	made  *application.Made
	tips  []writing.Tip
	*prompt
}

func newFiles(env Env, l *look, title string, m *application.Made, tips []writing.Tip) *files {
	f := &setup.Field{Ask: "What now?"}
	if env.Show != nil {
		if m.PDF != "" {
			f.Options = append(f.Options, setup.Option{Value: openPDF, Label: "Look at the PDF"})
		}
		f.Options = append(f.Options, setup.Option{Value: openWord, Label: "Change it in Word"})
	}
	f.Options = append(f.Options, setup.Option{Value: done, Label: "Done"})
	return &files{env, l, title, m, tips, newPrompt(l, f)}
}

func bothFiles(f *application.OwnFile) string {
	if f.PDF == "" {
		return f.Name()
	}
	return f.Name() + " and its PDF"
}

func (f *files) press(msg tea.Msg) (open tea.Cmd, closed bool) {
	if isEscape(msg) {
		return nil, true
	}
	values, picked := f.prompt.update(msg)
	if !picked {
		return nil, false
	}
	switch values[0] {
	case openPDF:
		return f.env.visit(f.made.PDF), false
	case openWord:
		return f.env.visit(f.made.Word), false
	}
	return nil, true
}

func (f *files) view(width, height int) string {
	name := filepath.Base(f.made.Word)
	if f.made.PDF != "" {
		name += ", and the same as PDF"
	}
	note := f.look.item(f.look.good.Render("✓"), f.title, width) + "\n" +
		f.look.item(" ", name, width) + "\n" + f.look.dim.Render(f.look.item(" ", "in "+filepath.Dir(f.made.Word), width))
	for _, n := range f.made.Remarks() {
		note += "\n" + f.look.item(f.look.unsure.Render("!"), n, width)
	}
	for _, t := range f.tips {
		note += "\n" + f.look.dim.Render(f.look.item("·", t.Say+" ("+t.Guide+")", width))
	}
	return note + "\n\n" + f.prompt.view(width, height-lipgloss.Height(note)-1)
}
