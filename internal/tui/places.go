package tui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/DalyChouikh/jobproof/internal/search"
)

// places is the list of sites that a search looks in.
type places struct {
	env  Env
	look *look
	all  []search.Place
	rows scroll
}

type placesReadMsg []search.Place

func siteKey() key.Binding { return bind("w", "job sites", "w") }

func newPlaces(env Env, l *look) *places { return &places{env: env, look: l} }

func (p *places) start() tea.Cmd {
	env := p.env
	return func() tea.Msg {
		s, err := search.LoadSources(env.Dir)
		if err != nil {
			return fail(err)()
		}
		return placesReadMsg(s.Places())
	}
}

func (p *places) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case placesReadMsg:
		p.all = msg
		p.rows.move(0, len(p.all))
	case placesMsg:
		return tea.Sequence(p.start(), say(msg.notice))
	case tea.KeyPressMsg:
		return p.press(msg.String())
	}
	return nil
}

func (p *places) press(name string) tea.Cmd {
	switch name {
	case "esc", "q", "left":
		return leave("")
	case "up", "k":
		p.rows.wrap(-1, len(p.all))
	case "down", "j":
		p.rows.wrap(1, len(p.all))
	case "a":
		return open(newAdding(p.env, p.look))
	}
	if len(p.all) == 0 {
		return nil
	}
	x := p.all[p.rows.at]
	switch name {
	case "space", "enter":
		return change(p.env, func(s *search.Sources) (string, error) {
			if x.On {
				return "I leave out " + x.Name + " from now on.", s.Switch(x.Name, false)
			}
			return "I look in " + x.Name + " again.", s.Switch(x.Name, true)
		})
	case "x":
		if x.Own {
			return change(p.env, func(s *search.Sources) (string, error) { return "Removed " + x.Name + ".", s.Remove(x.Name) })
		}
	case "o":
		return p.env.visit(x.Link)
	}
	return nil
}

func (p *places) keys() []key.Binding {
	remove, page := bind("x", "remove", "x"), bind("o", "open its page", "o")
	if len(p.all) > 0 {
		remove.SetEnabled(p.all[p.rows.at].Own)
		page.SetEnabled(p.env.Show != nil && p.all[p.rows.at].Link != "")
	}
	return []key.Binding{bind("↑↓", "move", "up", "down"), bind("space", "on or off", "space"), bind("a", "add a site", "a"), remove, page, bind("esc", "back", "esc")}
}

func (p *places) view(width, height int) string {
	head := p.look.title.Render("Job sites I look in") + "\n" + p.look.hint("Press a to add your own. A site is asked only when it has jobs for the countries you want.", width) + "\n"
	from, to := p.rows.window(len(p.all), height-lipgloss.Height(head)-1)
	var out []string
	for i := from; i < to; i++ {
		x, box := p.all[i], "[ ]"
		if x.On {
			box = "[✓]"
		}
		name := fmt.Sprintf("%s %-*s", box, siteColumn, short(oneLine(x.Name), siteColumn-margin))
		about := p.look.dim.Render(short(x.About, width-lipgloss.Width(name)-margin))
		if i == p.rows.at {
			name = p.look.chosen.Render(name)
		}
		out = append(out, p.look.row(i == p.rows.at, name+about))
	}
	if s := more(p.look, len(p.all)-to); s != "" {
		out = append(out, s)
	}
	return head + "\n" + strings.Join(out, "\n")
}
