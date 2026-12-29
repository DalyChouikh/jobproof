package tui

import (
	"context"
	"errors"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/DalyChouikh/jobproof/internal/application"
	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/setup"
	"github.com/DalyChouikh/jobproof/internal/when"
	"github.com/DalyChouikh/jobproof/internal/writing"
)

const (
	subjectLabel  = "Subject: "
	aiNeedsAWhile = "This takes about a minute. If the check finds something, the AI gets one more try."
)

// draft shows one text with what the check found, and lets the user finish it.
type draft struct {
	env    Env
	look   *look
	file   *application.Case
	piece  *application.Piece
	found  []writing.Finding
	order  writing.Order
	by     *check.AI
	reader *reader
	wait   spinner.Model
	page   viewport.Model
	proof  bool
	making bool
	made   *files
	edit   *box
	then   func(values []string) tea.Cmd // what the question in asking is for
	asking
}

type (
	draftedMsg struct {
		by    *reader
		piece *application.Piece
		err   error
	}
	keptTextMsg struct {
		piece  *application.Piece
		notice string
	}
	madeMsg struct {
		piece *application.Piece
		made  *application.Made
		err   error
	}
)

func newDraft(env Env, l *look, c *application.Case, p *application.Piece) *draft {
	d := &draft{env: env, look: l, file: c, order: p.Order, page: viewport.New(), wait: spinner.New(spinner.WithSpinner(spinner.MiniDot))}
	d.show(p)
	return d
}

// newOrder starts a new text, in place of the one for the same purpose.
func newOrder(env Env, l *look, c *application.Case, o writing.Order, by *check.AI) *draft {
	return &draft{env: env, look: l, file: c, order: o, by: by, page: viewport.New(), wait: spinner.New(spinner.WithSpinner(spinner.MiniDot))}
}

func (d *draft) show(p *application.Piece) {
	d.piece = p
	d.found, _ = d.file.Check(p)
}

func (d *draft) start() tea.Cmd {
	if d.piece != nil || d.reader != nil {
		return nil
	}
	if old := d.file.Replaces(d.order); old != nil {
		d.ask(&setup.Field{Ask: "You have this text already. Replace it?", Hint: "The one from " + when.InWords(old.Day()) + " is gone then.", Options: []setup.Option{{Value: no, Label: "No, keep what I have"}, {Value: yes, Label: "Yes, write a new one"}}}, func(v []string) tea.Cmd {
			if v[0] == no {
				d.order = old.Order
				d.show(old)
				return nil
			}
			return d.write()
		})
		return nil
	}
	return d.write()
}

func (d *draft) write() tea.Cmd {
	file, order := d.file, d.order
	if d.by == nil {
		p, err := file.Start(order)
		if err != nil {
			return tea.Sequence(leave(""), fail(err))
		}
		return d.replace(p)
	}
	ctx, r := newReader(d.by.Label())
	by := d.by
	d.reader = r
	return tea.Batch(d.wait.Tick, func() tea.Msg {
		defer close(r.done)
		p, err := file.Draft(ctx, order, by)
		return draftedMsg{r, p, err}
	})
}

func (d *draft) quit() { d.reader.quit() }

// replace saves a new text over the one for the same purpose.
func (d *draft) replace(p *application.Piece) tea.Cmd {
	if old := d.file.Piece(p.Order); old != nil {
		p.ID = old.ID
	}
	return d.keep(p, "")
}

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
	case draftedMsg:
		if d.reader == nil || msg.by != d.reader {
			return nil
		}
		d.reader.stop()
		d.reader = nil
		if msg.err != nil {
			return tea.Sequence(d.askAgain(), fail(msg.err))
		}
		return d.replace(msg.piece)
	case keptTextMsg:
		if d.reader != nil || d.piece != nil && d.piece.ID != msg.piece.ID {
			return nil
		}
		d.file.Keep(msg.piece)
		d.show(msg.piece)
		if msg.notice != "" {
			return say(msg.notice)
		}
		return nil
	case madeMsg:
		if !d.making || msg.piece != d.piece {
			return nil
		}
		d.making = false
		if errors.Is(msg.err, application.ErrChanged) {
			d.ask(changedQuestion("Make a new file in its place?"), func(v []string) tea.Cmd {
				if v[0] == yes {
					return d.make(true)
				}
				return nil
			})
			return nil
		}
		if msg.err != nil {
			return fail(msg.err)
		}
		d.made = newFiles(d.env, d.look, "Your letter is ready. Send it yourself, together with your resume.", msg.made, nil)
		return nil
	case spinner.TickMsg:
		if d.reader == nil && !d.making {
			return nil
		}
		var tick tea.Cmd
		d.wait, tick = d.wait.Update(msg)
		return tick
	case tea.KeyPressMsg, tea.PasteMsg:
		return d.input(msg)
	}
	return nil
}

// askAgain goes back to the last question, with every answer still there.
func (d *draft) askAgain() tea.Cmd {
	x := newCompose(d.env, d.look, d.file, d.order)
	x.at = len(x.questions)
	x.step(-1)
	return replace(x)
}

func (d *draft) input(msg tea.Msg) tea.Cmd {
	switch {
	case d.reader != nil:
		if isEscape(msg) {
			d.reader.stop()
			d.reader = nil
			return d.askAgain()
		}
		return nil
	case d.made != nil:
		open, closed := d.made.press(msg)
		if closed {
			d.made = nil
		}
		return open
	case d.edit != nil:
		return d.editing(msg)
	case d.asker != nil:
		return d.answered(msg)
	}
	press, ok := msg.(tea.KeyPressMsg)
	if !ok || d.piece == nil {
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
		d.edit = newBox(d.look, &setup.Field{Ask: d.order.Kind.Label(), Picked: []string{text}}, true)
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
		if d.order.Kind == writing.Letter && !d.making {
			return d.askFile()
		}
	case "n":
		return replace(newCompose(d.env, d.look, d.file, d.piece.Order))
	case "x":
		hint := "You can't get it back."
		if own := d.file.OwnLetter; d.order.Kind == writing.Letter && own != nil {
			hint += " It also deletes " + bothFiles(own) + "."
			if own.Changed {
				hint += " You changed that file yourself."
			}
		}
		d.ask(&setup.Field{Ask: "Remove this text?", Hint: hint, Options: []setup.Option{{Value: no, Label: "No, keep it"}, {Value: yes, Label: "Yes, remove it"}}}, func(v []string) tea.Cmd {
			if v[0] == no {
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

func (d *draft) ask(f *setup.Field, then func([]string) tea.Cmd) {
	d.questions, d.at, d.then = []question{{ask: func() asker { return newPrompt(d.look, f) }, take: func([]string) error { return nil }}}, 0, then
	d.asker = newPrompt(d.look, f)
}

func (d *draft) answered(msg tea.Msg) tea.Cmd {
	var values []string
	if d.then != nil {
		if isEscape(msg) {
			if d.asker.escape() {
				return nil
			}
			d.asker = nil
			if d.piece == nil {
				return d.askAgain()
			}
			return nil
		}
		var done bool
		if values, done = d.asker.update(msg); !done {
			return nil
		}
		then := d.then
		d.asker, d.then = nil, nil
		return then(values)
	}
	finished, back, err := d.answer(msg)
	switch {
	case err != nil:
		return fail(err)
	case back:
		d.asker = nil
	case finished:
		d.asker = nil
		return d.make(false)
	}
	return nil
}

// confirmable are words that jobproof can't prove, and the user can vouch for.
func (d *draft) confirmable() []setup.Option {
	var out []setup.Option
	for _, f := range d.found {
		if f.Fix && f.Words != "" && !strings.HasPrefix(f.Words, "[") && !slices.ContainsFunc(out, func(o setup.Option) bool { return o.Value == f.Words }) {
			out = append(out, setup.Option{Value: f.Words, Label: oneLine(f.Words)})
		}
	}
	return out
}

func (d *draft) askTrue() {
	options := d.confirmable()
	if len(options) == 0 {
		return
	}
	d.ask(&setup.Field{Ask: "Which of these are true?", Hint: "Pick only what you could prove in an interview. I stop asking about it in this text.", Many: true, Options: options}, func(v []string) tea.Cmd {
		p := *d.piece
		for _, words := range v {
			p.Confirm(words)
		}
		return d.keep(&p, "Thanks. I believe you.")
	})
}

func (d *draft) askFile() tea.Cmd {
	d.questions, d.then = contact(d.env, d.look, d.file.Profile, d.file.Reach(), true, false), nil
	if !d.begin() {
		d.asker = nil
		return d.make(false)
	}
	return nil
}

// changedQuestion protects what the user wrote into a file that jobproof made.
func changedQuestion(ask string) *setup.Field {
	return &setup.Field{Ask: ask, Hint: "You changed the Word file yourself after I made it. Your changes are gone then.", Options: []setup.Option{{Value: no, Label: "No, keep my file"}, {Value: yes, Label: "Yes, my changes may go"}}}
}

func (d *draft) make(over bool) tea.Cmd {
	d.making = true
	env, file, piece := d.env, d.file, d.piece
	return tea.Batch(d.wait.Tick, func() tea.Msg {
		made, err := env.Desk.Letter(context.Background(), file, piece, over)
		return madeMsg{piece, made, err}
	})
}

func (d *draft) editing(msg tea.Msg) tea.Cmd {
	before := d.edit.field.Picked[0]
	if isEscape(msg) {
		text := d.edit.area.Value()
		d.edit = nil
		if strings.TrimSpace(text) == strings.TrimSpace(before) {
			return nil
		}
		d.ask(keepChanges(), func(v []string) tea.Cmd {
			if v[0] == yes {
				return d.saveEdit(text)
			}
			return nil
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

func keepChanges() *setup.Field {
	return &setup.Field{Ask: "Keep your changes?", Options: []setup.Option{{Value: yes, Label: "Yes, keep them"}, {Value: no, Label: "No, go back to the text before"}}}
}

func (d *draft) saveEdit(text string) tea.Cmd {
	p := *d.piece
	text = strings.TrimSpace(text)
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
	case d.reader != nil:
		return []key.Binding{bind("esc", "stop", "esc")}
	case d.made != nil:
		return append(d.made.keys(), back)
	case d.edit != nil:
		return []key.Binding{bind("tab", "save and check", "tab"), back}
	case d.asker != nil:
		return d.asking.keys()
	case d.piece == nil:
		return []key.Binding{back}
	case d.proof:
		return []key.Binding{bind("↑↓", "scroll", "up", "down"), bind("p", "back to the text", "p")}
	}
	subject, truth, proof, file := bind("u", "copy subject", "u"), bind("t", "that's true", "t"), bind("p", "where it's from", "p"), bind("f", "Word and PDF", "f")
	subject.SetEnabled(d.piece.Subject != "")
	truth.SetEnabled(len(d.confirmable()) > 0)
	proof.SetEnabled(len(d.piece.Proofs) > 0)
	file.SetEnabled(d.order.Kind == writing.Letter)
	return []key.Binding{bind("↑↓", "scroll", "up", "down"), bind("e", "edit", "e"), bind("c", "copy", "c"), subject, file, truth, proof, bind("n", "start again", "n"), bind("x", "remove", "x"), back}
}

func (d *draft) view(width, height int) string {
	switch {
	case d.reader != nil:
		return d.look.chosen.Render(d.wait.View()) + " " + d.reader.name + " is writing a first draft…\n\n" + d.look.hint(aiNeedsAWhile, width)
	case d.made != nil:
		return d.made.view(width, height)
	case d.edit != nil:
		return d.edit.view(width, height)
	case d.asker != nil:
		return d.asker.view(width, height)
	case d.piece == nil:
		return ""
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
	name := d.order.Kind.Label()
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
		if len(b.Gaps) > 0 && !d.order.Kind.Ready() {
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
		line = d.look.bad.Render("!") + " " + counted(n, "thing to fix", "things to fix") + ", listed below the text"
	}
	if d.piece.By != "" {
		line += "\n" + d.look.dim.Render("First draft by "+d.piece.By+".")
	}
	if own := d.file.OwnLetter; d.order.Kind == writing.Letter && own != nil {
		line += "\n" + d.look.dim.Render("As a file since "+when.InWords(own.Day())+": "+own.Name())
	}
	if d.making {
		line += "\n" + d.look.chosen.Render(d.wait.View()) + " Making the files…"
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
