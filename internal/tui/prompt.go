package tui

import (
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/DalyChouikh/jobproof/internal/ask"
)

const (
	shortList  = 12 // longer lists get a search line
	pageOfRows = 10
)

// prompt asks for one field: a list to pick from, or a line to type.
type prompt struct {
	look   *look
	field  *ask.Field
	input  textinput.Model
	list   scroll
	picked []string
	rows   []ask.Option
	error  string
}

func newPrompt(l *look, f *ask.Field) *prompt {
	p := &prompt{look: l, field: f, input: l.input(), picked: slices.Clone(f.Picked)}
	switch {
	case f.Typed():
		if f.Example != "" {
			p.input.Placeholder = "For example: " + f.Example
		}
		if len(f.Picked) > 0 {
			p.input.SetValue(f.Picked[0])
			p.input.CursorEnd()
		}
	case f.Many:
		p.input.Placeholder = "Type to search"
		if f.Add {
			p.input.Placeholder = "Type to search or to add your own"
		}
		p.field.Options = pickedFirst(f.Options, f.Picked)
		p.search()
	default:
		p.input.Placeholder = "Type to search"
		p.search()
		if len(f.Picked) > 0 {
			p.list.at = max(0, slices.IndexFunc(p.rows, func(o ask.Option) bool { return o.Value == f.Picked[0] }))
		}
	}
	return p
}

func pickedFirst(options []ask.Option, picked []string) []ask.Option {
	var first, rest []ask.Option
	for _, o := range options {
		if slices.Contains(picked, o.Value) {
			first = append(first, o)
		} else {
			rest = append(rest, o)
		}
	}
	return append(first, rest...)
}

func (p *prompt) query() string { return strings.TrimSpace(p.input.Value()) }

func (p *prompt) searchable() bool { return p.field.Add || len(p.field.Options) > shortList }

func (p *prompt) search() {
	p.rows = p.field.Matching(p.query())
	p.list = scroll{}
}

// count includes the row that adds what was typed.
func (p *prompt) count() int {
	if p.adds() {
		return len(p.rows) + 1
	}
	return len(p.rows)
}

func (p *prompt) adds() bool {
	return p.field.Add && p.query() != "" && !p.field.Knows(p.query())
}

// update returns the answer once there is one.
func (p *prompt) update(msg tea.Msg) (values []string, done bool) {
	press, ok := msg.(tea.KeyPressMsg)
	if !ok {
		p.edit(msg)
		return nil, false
	}
	p.error = ""
	if p.field.Typed() {
		if press.String() == "enter" {
			return p.finish([]string{p.query()})
		}
		p.edit(msg)
		return nil, false
	}
	switch press.String() {
	case "up":
		p.list.wrap(-1, p.count())
	case "down":
		p.list.wrap(1, p.count())
	case "pgup":
		p.list.move(-pageOfRows, p.count())
	case "pgdown":
		p.list.move(pageOfRows, p.count())
	case "enter":
		switch {
		case !p.field.Many && len(p.rows) > 0:
			return p.finish([]string{p.rows[p.list.at].Value})
		case p.field.Many && p.query() != "":
			p.toggle()
		case p.field.Many:
			return p.finish(p.picked)
		}
	case "space":
		if p.field.Many && p.query() == "" {
			p.toggle()
			return nil, false
		}
		p.edit(msg)
	default:
		p.edit(msg)
	}
	return nil, false
}

func (p *prompt) finish(values []string) ([]string, bool) {
	if err := p.field.Check(values); err != nil {
		p.error = said(err.Error())
		if p.field.Many {
			p.error = "Pick at least one with space, then press enter."
			if p.count() == 0 {
				p.error = "Type it first, then press enter."
			}
		}
		return nil, false
	}
	return values, true
}

func (p *prompt) edit(msg tea.Msg) {
	if !p.field.Typed() && !p.searchable() {
		return
	}
	before := p.input.Value()
	p.input, _ = p.input.Update(msg)
	if !p.field.Typed() && p.input.Value() != before {
		p.search()
	}
}

func (p *prompt) toggle() {
	if p.count() == 0 {
		return
	}
	value := p.query()
	if p.list.at < len(p.rows) {
		value = p.rows[p.list.at].Value
	} else {
		p.field.Options = append([]ask.Option{{Value: value, Label: value}}, p.field.Options...)
	}
	if i := slices.Index(p.picked, value); i >= 0 {
		p.picked = slices.Delete(p.picked, i, i+1)
	} else {
		p.picked = append(p.picked, value)
	}
	if p.query() != "" {
		p.input.Reset()
		p.search()
	}
}

// escape clears the search. It returns false when there was nothing to clear.
func (p *prompt) escape() bool {
	if !p.canEscape() {
		return false
	}
	p.input.Reset()
	p.search()
	return true
}

func (p *prompt) canEscape() bool { return !p.field.Typed() && p.query() != "" }

func (p *prompt) keys() []key.Binding {
	move := bind("↑↓", "move", "up", "down")
	switch {
	case p.field.Typed():
		return []key.Binding{bind("enter", goesOn(p.field, p.input.Value()), "enter")}
	case !p.field.Many && p.canEscape():
		return []key.Binding{move, bind("enter", "choose", "enter"), bind("esc", "clear search", "esc")}
	case !p.field.Many:
		return []key.Binding{move, bind("enter", "choose", "enter")}
	case p.query() != "":
		return []key.Binding{move, bind("enter", "pick", "enter"), bind("esc", "clear search", "esc")}
	}
	return []key.Binding{move, bind("space", "pick", "space"), bind("enter", "continue", "enter")}
}

func (p *prompt) view(width, height int) string {
	top := []string{p.look.title.Width(width).Render(p.field.Ask)}
	if hint := strings.TrimSpace(p.field.Hint + " " + dragging(p.field)); hint != "" {
		top = append(top, p.look.hint(hint, width))
	}
	top = append(top, "")
	p.input.SetWidth(max(1, width-lipgloss.Width(p.input.Prompt)-1))
	if p.field.Typed() || p.searchable() {
		top = append(top, p.input.View(), "")
	}
	var bottom []string
	if p.field.Many && len(p.picked) > 0 {
		bottom = append(bottom, "", p.look.good.Render("✓ ")+short(p.summary(), width-margin))
	}
	if p.error != "" {
		bottom = append(bottom, "", p.look.bad.Width(width).Render("! "+p.error))
	}
	head, foot := strings.Join(top, "\n"), strings.Join(bottom, "\n")
	parts := []string{head}
	if !p.field.Typed() {
		free := height - lipgloss.Height(head)
		if foot != "" {
			free -= lipgloss.Height(foot)
		}
		parts = append(parts, p.options(width, free))
	}
	if foot != "" {
		parts = append(parts, foot)
	}
	return strings.Join(parts, "\n")
}

func dragging(f *ask.Field) string {
	switch {
	case f.Input == ask.File && len(f.Options) > 0:
		return "Not here? Type or drop its path."
	case f.Input == ask.File:
		return "Type its path, or drag the file into this window."
	case f.Input == ask.Folder:
		return "Type its path, or drag the folder into this window."
	}
	return ""
}

func (p *prompt) summary() string {
	labels := make([]string, len(p.picked))
	for i, v := range p.picked {
		labels[i] = v
		for _, o := range p.field.Options {
			if o.Value == v {
				labels[i], _, _ = strings.Cut(o.Label, "  ")
			}
		}
	}
	return strings.Join(labels, ", ")
}

func (p *prompt) options(width, height int) string {
	n := p.count()
	if n == 0 {
		if p.query() == "" {
			if p.field.Check(nil) == nil {
				return p.look.dim.Render("  Nothing here yet. Type one above, or press enter to go on without.")
			}
			return p.look.dim.Render("  Nothing here yet. Type it above, then press enter.")
		}
		return p.look.dim.Render("  Nothing matches. Press esc to see everything.")
	}
	if n > height {
		height-- // room for "more"
	}
	from, to := p.list.window(n, height)
	var out []string
	for i := from; i < to; i++ {
		chosen := i == p.list.at
		label := ""
		if i == len(p.rows) {
			label = "+ Add “" + p.query() + "”"
		} else {
			o := p.rows[i]
			label = o.Label
			if o.Act == ask.Adds {
				label = "+ " + label
			}
			if p.field.Many {
				box := "[ ] "
				if slices.Contains(p.picked, o.Value) {
					box = "[✓] "
				}
				label = box + label
			}
		}
		label = short(label, width-margin)
		if chosen {
			label = p.look.chosen.Render(label)
		}
		out = append(out, p.look.row(chosen, label))
	}
	if s := more(p.look, n-to); s != "" {
		out = append(out, s)
	}
	return strings.Join(out, "\n")
}
