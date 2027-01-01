package tui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/DalyChouikh/jobproof/internal/application"
	"github.com/DalyChouikh/jobproof/internal/writing"
)

const kindColumn = 40

// texts lists what one job can need: the resume, and everything to write.
type texts struct {
	env  Env
	look *look
	id   int64
	file *application.Case
	rows []application.Item
	list scroll
}

type caseMsg struct {
	id   int64
	file *application.Case
}

func newTexts(env Env, l *look, id int64) *texts { return &texts{env: env, look: l, id: id} }

func (x *texts) start() tea.Cmd { return openCase(x.env, x.id) }

func openCase(env Env, id int64) tea.Cmd {
	return func() tea.Msg {
		c, err := env.Desk.Open(id)
		if err != nil {
			return tea.Sequence(leave(""), fail(err))()
		}
		return caseMsg{id, c}
	}
}

func (x *texts) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case caseMsg:
		if msg.id == x.id {
			x.file, x.rows = msg.file, msg.file.Items()
			x.list.move(0, len(x.rows))
		}
	case tea.KeyPressMsg:
		return x.press(msg.String())
	}
	return nil
}

func (x *texts) press(name string) tea.Cmd {
	switch name {
	case "esc", "q", "left":
		return leave("")
	case "up", "k":
		x.list.wrap(-1, len(x.rows))
	case "down", "j":
		x.list.wrap(1, len(x.rows))
	case "enter":
		if len(x.rows) == 0 {
			return nil
		}
		switch r := x.rows[x.list.at]; {
		case r.Kind == "":
			return open(newFlow(x.env, x.look, x.file, x.env.Desk.Tailor(x.file, x.env.Show != nil)))
		case r.Piece != nil:
			return open(newDraft(x.env, x.look, x.file, r.Piece))
		default:
			return open(newFlow(x.env, x.look, x.file, x.env.Desk.Compose(x.file, writing.Order{Kind: r.Kind})))
		}
	}
	return nil
}

func (x *texts) keys() []key.Binding {
	return []key.Binding{bind("↑↓", "move", "up", "down"), bind("enter", "open", "enter"), bind("esc", "back", "esc")}
}

func (x *texts) view(width, height int) string {
	if x.file == nil {
		return ""
	}
	head := x.look.title.Render("What do you need for this job?") + "\n" + x.look.hint(joined(x.file.Posting.Title, x.file.Posting.Company), width) + "\n"
	foot := ""
	if r := x.rows[x.list.at]; r.Now {
		foot = "\n\n" + x.look.item(x.look.unsure.Render("→"), r.Why, width)
	} else if r.Why != "" {
		foot = "\n\n" + x.look.item(x.look.good.Render("✓"), r.Why, width)
	}
	from, to := x.list.window(len(x.rows), height-lipgloss.Height(head)-lipgloss.Height(foot))
	var out []string
	for i := from; i < to; i++ {
		out = append(out, x.row(x.rows[i], i == x.list.at, width))
	}
	if s := more(x.look, len(x.rows)-to); s != "" {
		out = append(out, s)
	}
	return head + "\n" + strings.Join(out, "\n") + foot
}

func (x *texts) row(r application.Item, chosen bool, width int) string {
	name, note, style := r.Name, r.Note, x.look.dim
	if r.Ready {
		name = "✓ " + name
	}
	if r.Now {
		note, style = "→ "+note, x.look.unsure
	}
	name = fmt.Sprintf("%-*s", kindColumn, short(name, kindColumn-1))
	if chosen {
		name = x.look.chosen.Render(name)
	}
	return x.look.row(chosen, name+style.Render(short(oneLine(note), width-kindColumn-margin)))
}
