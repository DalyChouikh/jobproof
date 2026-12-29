package tui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/DalyChouikh/jobproof/internal/application"
	"github.com/DalyChouikh/jobproof/internal/when"
	"github.com/DalyChouikh/jobproof/internal/writing"
)

const kindColumn = 40

var (
	beforeApplying = []writing.Kind{writing.Letter, writing.Answer, writing.Application, writing.Question, writing.Email}
	afterApplying  = []writing.Kind{writing.FollowUp, writing.Thanks, writing.NewDate, writing.Answer, writing.Email, writing.Withdraw, writing.Decline}
)

// texts lists what one job can need: the resume, and everything to write.
type texts struct {
	env  Env
	look *look
	id   int64
	file *application.Case
	rows []textRow
	list scroll
}

// textRow opens the resume, a saved text, or a new one.
type textRow struct {
	kind  writing.Kind // empty for the resume
	piece *application.Piece
	note  string
	now   bool // this is the moment for it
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
			x.file = msg.file
			x.arrange()
		}
	case tea.KeyPressMsg:
		return x.press(msg.String())
	}
	return nil
}

// arrange puts what fits the status of the job first.
func (x *texts) arrange() {
	c := x.file
	x.rows = []textRow{{note: resumeNote(c), now: c.Need.Needed && c.Job.AppliedOn == "" && c.OwnResume == nil}}
	order := append(append([]writing.Kind{}, beforeApplying...), writing.FollowUp, writing.Thanks, writing.NewDate, writing.Withdraw, writing.Decline)
	if c.Job.AppliedOn != "" {
		order = append(append([]writing.Kind{}, afterApplying...), writing.Letter, writing.Application, writing.Question)
	}
	var now, later []textRow
	for _, k := range order {
		again := k == writing.Answer || k == writing.Email // a job can have several of these
		saved := false
		for i := range c.Pieces {
			if p := &c.Pieces[i]; p.Order.Kind == k {
				later, saved = append(later, textRow{kind: k, piece: p, note: x.state(p)}), true
			}
		}
		if saved && !again {
			continue
		}
		row := textRow{kind: k}
		for _, s := range c.Suggestions {
			if s.Kind == k {
				row.note, row.now = s.Why, true
			}
		}
		if row.now {
			now = append(now, row)
		} else {
			later = append(later, row)
		}
	}
	x.rows = append(append(x.rows, now...), later...)
	x.list.move(0, len(x.rows))
}

func resumeNote(c *application.Case) string {
	if m := c.OwnResume; m != nil {
		return "You made one for this job on " + when.InWords(m.Day()) + ": " + m.Detail
	}
	return c.Need.Why
}

func (x *texts) state(p *application.Piece) string {
	day := when.InWords(p.Day())
	found, err := x.file.Check(p)
	if err != nil {
		return day
	}
	if n := writing.ToFix(found); n > 0 {
		return fmt.Sprintf("%s, %s", day, counted(n, "thing to fix", "things to fix"))
	}
	return day + ", ready"
}

func counted(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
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
		case r.kind == "":
			return open(newMaking(x.env, x.look, x.file))
		case r.piece != nil:
			return open(newDraft(x.env, x.look, x.file, r.piece))
		default:
			return open(newCompose(x.env, x.look, x.file, writing.Order{Kind: r.kind}))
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
	if r := x.rows[x.list.at]; r.now {
		foot = "\n\n" + x.look.item(x.look.unsure.Render("→"), r.note, width)
	} else if r.kind == "" {
		foot = "\n\n" + x.look.item(x.look.good.Render("✓"), r.note, width)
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

func (x *texts) row(r textRow, chosen bool, width int) string {
	name, note := "Resume to send", ""
	switch {
	case r.kind == "" && r.now:
		note = "one for this job helps"
	case r.kind == "" && x.file.OwnResume != nil:
		name, note = "✓ "+name, "made "+when.InWords(x.file.OwnResume.Day())
	case r.kind == "":
		note = x.file.Need.Send
	case r.piece != nil:
		name, note = r.kind.Label(), r.note
		if q := oneLine(r.piece.Order.Question); q != "" {
			name = "“" + q + "”"
		}
		name = "✓ " + name
	default:
		name = r.kind.Label()
		if r.now {
			note = "now"
		}
	}
	name = fmt.Sprintf("%-*s", kindColumn, short(name, kindColumn-1))
	if chosen {
		name = x.look.chosen.Render(name)
	}
	style := x.look.dim
	if r.now {
		style = x.look.unsure
		note = "→ " + note
	}
	return x.look.row(chosen, name+style.Render(short(oneLine(note), width-kindColumn-margin)))
}
