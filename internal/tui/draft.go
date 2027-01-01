package tui

import (
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/DalyChouikh/jobproof/internal/application"
	"github.com/DalyChouikh/jobproof/internal/ask"
	"github.com/DalyChouikh/jobproof/internal/when"
	"github.com/DalyChouikh/jobproof/internal/writing"
)

const subjectLabel = "Subject: "

// draft shows one text with what the check found, and lets the user finish it.
type draft struct {
	env   Env
	look  *look
	file  *application.Case
	piece *application.Piece
	found []writing.Finding
	page  viewport.Model
	proof bool
	edit  *box
	sure  *prompt
	then  func(values []string) tea.Cmd // what the question in sure is for
}

type keptTextMsg struct {
	piece  *application.Piece
	notice string
}

func newDraft(env Env, l *look, c *application.Case, p *application.Piece) *draft {
	d := &draft{env: env, look: l, file: c, page: viewport.New()}
	d.show(p)
	return d
}

func (d *draft) show(p *application.Piece) {
	d.piece = p
	d.found, _ = d.file.Check(p)
}

func (d *draft) start() tea.Cmd { return nil }

func (d *draft) keep(p *application.Piece, notice string) tea.Cmd {
	env, id := d.env, d.file.Job.ID
	return func() tea.Msg {
		if err := env.Desk.Save(id, p); err != nil {
			return fail(err)()
		}
		return keptTextMsg{p, notice}
	}
}

func (d *draft) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case keptTextMsg:
		if d.piece.ID != msg.piece.ID {
			return nil
		}
		d.file.Keep(msg.piece)
		d.show(msg.piece)
		return say(msg.notice)
	case tea.KeyPressMsg, tea.PasteMsg:
		return d.input(msg)
	}
	return nil
}

func (d *draft) input(msg tea.Msg) tea.Cmd {
	switch {
	case d.sure != nil:
		return d.answered(msg)
	case d.edit != nil:
		return d.editing(msg)
	}
	press, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return nil
	}
	if d.proof && press.String() != "p" && press.String() != "esc" {
		d.page, _ = d.page.Update(msg)
		return nil
	}
	return d.press(press)
}

func (d *draft) press(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "esc", "q", "left":
		if d.proof {
			d.proof = false
			d.page.GotoTop()
			return nil
		}
		return leave("")
	case "home":
		d.page.GotoTop()
	case "end":
		d.page.GotoBottom()
	case "e":
		text := d.piece.Text
		if d.piece.Subject != "" {
			text = subjectLabel + d.piece.Subject + "\n\n" + text
		}
		d.edit = newBox(d.look, &ask.Field{Ask: d.piece.Order.Kind.Label(), Input: ask.Pages, Picked: []string{text}})
	case "c":
		done := "Copied the text."
		if writing.ToFix(d.found) > 0 {
			done = "Copied, but there is still something to fix in it."
		}
		return d.env.copy(d.piece.Text, done)
	case "u":
		if d.piece.Subject != "" {
			return d.env.copy(d.piece.Subject, "Copied the subject.")
		}
	case "t":
		d.askTrue()
	case "p":
		if len(d.piece.Proofs) > 0 {
			d.proof = !d.proof
			d.page.GotoTop()
		}
	case "f":
		if d.piece.Order.Kind == writing.Letter {
			return open(newFlow(d.env, d.look, d.file, d.env.Desk.File(d.file, d.piece, d.env.Show != nil)))
		}
	case "n":
		return replace(newFlow(d.env, d.look, d.file, d.env.Desk.Compose(d.file, d.piece.Order)))
	case "x":
		d.ask(d.file.AskRemove(d.piece), func(v []string) tea.Cmd {
			if v[0] == ask.No {
				return nil
			}
			if err := d.env.Desk.Remove(d.file, d.piece, true); err != nil {
				return fail(err)
			}
			return leave("Removed.")
		})
	default:
		d.page, _ = d.page.Update(msg)
	}
	return nil
}

func (d *draft) ask(f *ask.Field, then func([]string) tea.Cmd) {
	d.sure, d.then = newPrompt(d.look, f), then
}

func (d *draft) answered(msg tea.Msg) tea.Cmd {
	if isEscape(msg) {
		if !d.sure.escape() {
			d.sure = nil
		}
		return nil
	}
	values, done := d.sure.update(msg)
	if !done {
		return nil
	}
	d.sure = nil
	return d.then(values)
}

func (d *draft) askTrue() {
	var options []ask.Option
	for _, words := range writing.Confirmable(d.found) {
		options = append(options, ask.Option{Value: words, Label: oneLine(words)})
	}
	if len(options) == 0 {
		return
	}
	d.ask(&ask.Field{Ask: "Which of these are true?", Hint: "Pick only what you could prove in an interview. I stop asking about it in this text.", Many: true, Options: options}, func(v []string) tea.Cmd {
		p := *d.piece
		for _, words := range v {
			p.Confirm(words)
		}
		return d.keep(&p, "Thanks. I believe you.")
	})
}

func (d *draft) editing(msg tea.Msg) tea.Cmd {
	if isEscape(msg) {
		if !d.edit.changed() {
			d.edit = nil
			return nil
		}
		d.ask(keepChanges(), func(v []string) tea.Cmd {
			text := d.edit.text()
			if d.edit = nil; v[0] == ask.No {
				return nil
			}
			return d.saveEdit(text)
		})
		return nil
	}
	values, done := d.edit.update(msg)
	if !done {
		return nil
	}
	d.edit = nil
	return d.saveEdit(values[0])
}

func (d *draft) saveEdit(text string) tea.Cmd {
	p := *d.piece
	if p.Subject != "" {
		if first, rest, _ := strings.Cut(text, "\n"); strings.HasPrefix(first, strings.TrimSpace(subjectLabel)) {
			p.Subject, text = strings.TrimSpace(strings.TrimPrefix(first, strings.TrimSpace(subjectLabel))), strings.TrimSpace(rest)
		}
	}
	p.Text = text
	return d.keep(&p, "Saved and checked again.")
}

func (d *draft) keys() []key.Binding {
	back := bind("esc", "back", "esc")
	switch {
	case d.sure != nil:
		return append(d.sure.keys(), back)
	case d.edit != nil:
		return []key.Binding{bind("tab", "save and check", "tab"), back}
	case d.proof:
		return []key.Binding{bind("↑↓", "scroll", "up", "down"), bind("p", "back to the text", "p")}
	}
	subject, truth, proof, file := bind("u", "copy subject", "u"), bind("t", "that's true", "t"), bind("p", "where it's from", "p"), bind("f", "Word and PDF", "f")
	subject.SetEnabled(d.piece.Subject != "")
	truth.SetEnabled(len(writing.Confirmable(d.found)) > 0)
	proof.SetEnabled(len(d.piece.Proofs) > 0)
	file.SetEnabled(d.piece.Order.Kind == writing.Letter)
	return []key.Binding{bind("↑↓", "scroll", "up", "down"), bind("e", "edit", "e"), bind("c", "copy", "c"), subject, file, truth, proof, bind("n", "start again", "n"), bind("x", "remove", "x"), back}
}

func (d *draft) view(width, height int) string {
	switch {
	case d.sure != nil:
		return d.sure.view(width, height)
	case d.edit != nil:
		return d.edit.view(width, height)
	}
	content := d.content(width)
	if d.proof {
		content = d.origins(width)
	}
	d.page.SetWidth(width)
	d.page.SetHeight(height)
	d.page.SetContent(content)
	if d.page.AtBottom() {
		return d.page.View()
	}
	d.page.SetHeight(height - 1)
	return d.page.View() + "\n" + d.look.dim.Render("↓ more below")
}

func (d *draft) content(width int) string {
	p := d.piece
	name := d.piece.Order.Kind.Label()
	if q := oneLine(p.Order.Question); q != "" {
		name += ": “" + q + "”"
	}
	parts := []string{d.look.title.Width(width).Render(name) + "\n" + d.state()}
	text := plain(p.Text)
	for _, f := range d.found {
		if f.Words != "" {
			style := d.look.unsure
			if f.Fix {
				style = d.look.bad
			}
			text = strings.Replace(text, f.Words, style.Render(f.Words), 1)
		}
	}
	if p.Subject != "" {
		text = d.look.dim.Render("Subject  ") + plain(p.Subject) + "\n\n" + text
	}
	parts = append(parts, lipgloss.NewStyle().Width(width).Render(text))
	if len(d.found) > 0 {
		parts = append(parts, d.look.strong.Render("Look at this before it goes out")+"\n"+d.findings(width))
	}
	if b, err := d.file.Brief(p.Order); err == nil {
		if len(b.Gaps) > 0 && !d.piece.Order.Kind.Ready() {
			parts = append(parts, d.look.strong.Render("Be ready for this")+"\n"+lipgloss.NewStyle().Width(width).Render("The ad also names "+strings.Join(b.Gaps, ", ")+", which you don't have. They may ask about it."))
		}
		if tips := d.tips(b.Tips, width); tips != "" {
			parts = append(parts, d.look.strong.Render("What the guides say")+"\n"+tips)
		}
	}
	return strings.Join(parts, "\n\n")
}

func (d *draft) state() string {
	line := d.look.good.Render("✓") + " Nothing to fix. Read it once more, then send it yourself."
	if n := writing.ToFix(d.found); n > 0 {
		line = d.look.bad.Render("!") + " " + application.Left(d.found) + ", listed below the text"
	}
	if d.piece.By != "" {
		line += "\n" + d.look.dim.Render("First draft by "+d.piece.By+".")
	}
	if own := d.file.OwnLetter; d.piece.Order.Kind == writing.Letter && own != nil {
		line += "\n" + d.look.dim.Render("As a file since "+when.InWords(own.Day())+": "+own.Name())
	}
	return line
}

func (d *draft) findings(width int) string {
	var out []string
	for _, f := range d.found {
		sign, why := d.look.bad.Render("!"), f.Why
		if !f.Fix {
			sign, why = d.look.unsure.Render("·"), f.Why+" ("+f.Guide+")"
		}
		if f.Words != "" {
			why = "“" + short(oneLine(f.Words), widest/2) + "”: " + why
		}
		out = append(out, d.look.item(sign, why, width))
	}
	return strings.Join(out, "\n")
}

func (d *draft) tips(list []writing.Tip, width int) string {
	var out []string
	for _, t := range list {
		out = append(out, d.look.item("·", t.Say+" ("+t.Guide+")", width))
	}
	return strings.Join(out, "\n")
}

// origins shows each sentence of an AI with the facts it was made from.
func (d *draft) origins(width int) string {
	parts := []string{d.look.title.Render("Where each sentence comes from") + "\n" + d.look.hint("As "+d.piece.By+" wrote it, before your own changes.", width)}
	for _, p := range d.piece.Proofs {
		lines := []string{lipgloss.NewStyle().Width(width).Render(oneLine(p.Sentence))}
		for _, from := range p.From {
			lines = append(lines, d.look.item(d.look.good.Render("✓"), from, width))
		}
		if len(p.From) == 0 {
			lines = append(lines, d.look.item(d.look.bad.Render("!"), "Nothing you told me", width))
		}
		parts = append(parts, strings.Join(lines, "\n"))
	}
	return strings.Join(parts, "\n\n")
}
