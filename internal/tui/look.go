package tui

import (
	"fmt"
	"strings"
	"unicode"

	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/DalyChouikh/jobproof/internal/verdict"
)

// look is every style of the app. No meaning is in a colour alone: each one comes
// with a sign or a word, for NO_COLOR and for people who don't see the difference.
type look struct {
	dark                                bool
	brand, title, strong, dim, chosen   lipgloss.Style
	good, unsure, bad, quote, tab, link lipgloss.Style
}

func newLook(dark bool) *look {
	pick := lipgloss.LightDark(dark)
	accent := pick(lipgloss.Color("#1D4ED8"), lipgloss.Color("#8AB4F8"))
	grey := pick(lipgloss.Color("#5F6368"), lipgloss.Color("#9AA0A6"))
	paint := func(light, onDark string) lipgloss.Style {
		return lipgloss.NewStyle().Bold(true).Foreground(pick(lipgloss.Color(light), lipgloss.Color(onDark)))
	}
	base := lipgloss.NewStyle()
	return &look{
		dark:   dark,
		brand:  base.Bold(true).Foreground(accent),
		title:  base.Bold(true),
		strong: base.Bold(true),
		dim:    base.Foreground(grey),
		chosen: base.Bold(true).Foreground(accent),
		good:   paint("#137333", "#81C995"),
		unsure: paint("#9A5B00", "#FDD663"),
		bad:    paint("#B3261E", "#F28B82"),
		quote:  base.Italic(true).Foreground(grey),
		tab:    base.Bold(true).Underline(true).Foreground(accent),
		link:   base.Foreground(accent).Underline(true),
	}
}

func (l *look) level(v verdict.Level) (lipgloss.Style, string) {
	switch v {
	case verdict.Can:
		return l.good, "✓"
	case verdict.Ask:
		return l.unsure, "?"
	case verdict.Cant:
		return l.bad, "✗"
	}
	return l.dim, "–"
}

func (l *look) badge(v verdict.Level) string {
	style, sign := l.level(v)
	label := v.Label()
	if label == "" {
		label = "Not checked"
	}
	return style.Reverse(true).Render(" " + sign + " " + strings.ToUpper(label) + " ")
}

func (l *look) bar(got, of, width int) string {
	full := 0
	if of > 0 {
		full = min(width, got*width/of)
	}
	return l.chosen.Render(strings.Repeat("█", full)) + l.dim.Render(strings.Repeat("░", width-full))
}

func (l *look) row(chosen bool, s string) string {
	if chosen {
		return l.chosen.Render("▌ ") + s
	}
	return "  " + s
}

func (l *look) hint(s string, width int) string { return l.dim.Width(width).Render(s) }

func (l *look) item(sign, text string, width int) string {
	return lipgloss.JoinHorizontal(lipgloss.Top, sign+" ", lipgloss.NewStyle().Width(max(1, width-margin)).Render(oneLine(text)))
}

func (l *look) input() textinput.Model {
	m := textinput.New()
	m.Prompt = "› "
	s := textinput.DefaultStyles(l.dark)
	s.Cursor.Blink = false
	s.Focused.Prompt, s.Focused.Placeholder = l.chosen, l.dim
	m.SetStyles(s)
	m.Focus()
	return m
}

func (l *look) area() textarea.Model {
	m := textarea.New()
	m.Prompt, m.ShowLineNumbers = "│ ", false
	m.CharLimit, m.MaxHeight = 0, 0
	s := textarea.DefaultStyles(l.dark)
	s.Cursor.Blink = false
	s.Focused.Prompt, s.Focused.Placeholder, s.Focused.CursorLine = l.dim, l.dim, lipgloss.NewStyle()
	m.SetStyles(s)
	m.Focus()
	return m
}

func more(l *look, hidden int) string {
	if hidden <= 0 {
		return ""
	}
	return l.dim.Render(fmt.Sprintf("  … %d more", hidden))
}

func short(s string, width int) string { return ansi.Truncate(s, max(0, width), "…") }

// plain drops the control characters a posting can hold, because a terminal would
// obey them.
func plain(s string) string {
	return strings.Map(func(r rune) rune {
		if r != '\n' && (unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r)) {
			return -1
		}
		return r
	}, ansi.Strip(s))
}

func oneLine(s string) string { return strings.Join(strings.Fields(plain(s)), " ") }

func joined(parts ...string) string {
	var out []string
	for _, p := range parts {
		if p = oneLine(p); p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, " · ")
}

// scroll keeps the chosen row of a long list in view.
type scroll struct{ at, top int }

func (s *scroll) move(by, n int) {
	if n == 0 {
		s.at = 0
		return
	}
	s.at = min(max(s.at+by, 0), n-1)
}

// wrap moves one step and goes around at the ends.
func (s *scroll) wrap(by, n int) {
	if n > 0 {
		s.at = (s.at + by + n) % n
	}
}

func (s *scroll) window(n, rows int) (from, to int) {
	rows = max(rows, 1)
	s.at = min(s.at, max(0, n-1))
	s.top = min(max(s.top, s.at-rows+1, 0), s.at, max(0, n-rows))
	return s.top, min(n, s.top+rows)
}
