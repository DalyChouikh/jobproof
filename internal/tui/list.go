package tui

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/DalyChouikh/jobproof/internal/sift"
	"github.com/DalyChouikh/jobproof/internal/verdict"
)

const linesPerJob = 2

var tabs = []verdict.Level{"", verdict.Can, verdict.Ask, verdict.Cant}

// jobLine is what a list shows of one job.
type jobLine struct {
	key                string // stays the same when the list changes
	title, under, side string
	verdict            verdict.Level
	score              int
	tags               []sift.Tag
}

// jobList is a list of jobs with a tab for each verdict. The user can narrow it down.
type jobList struct {
	look   *look
	all    []jobLine
	picked []sift.Tag
	fits   []int // places in all
	shown  []int // those that are also in the tab
	tab    int
	rows   scroll
}

// set keeps the chosen job. When that one is gone, the next takes its place.
func (l *jobList) set(all []jobLine) {
	key := ""
	if i, ok := l.chosen(); ok {
		key = l.all[i].key
	}
	l.all = all
	l.filter()
	if at := slices.IndexFunc(l.shown, func(i int) bool { return all[i].key == key }); at >= 0 {
		l.rows.at = at
	}
	l.rows.move(0, len(l.shown))
}

func (l *jobList) filter() {
	l.fits, l.shown = nil, nil
	for i, x := range l.all {
		if !sift.Fits(x.tags, l.picked) {
			continue
		}
		l.fits = append(l.fits, i)
		if tabs[l.tab] == "" || x.verdict == tabs[l.tab] {
			l.shown = append(l.shown, i)
		}
	}
}

func (l *jobList) narrow(picked []sift.Tag) {
	l.picked, l.rows = picked, scroll{}
	l.filter()
}

func (l *jobList) filtered() bool { return len(l.picked) > 0 || l.tab != 0 }

func (l *jobList) reset() {
	l.picked = nil
	l.show(0)
}

// narrowed names what the user picked.
func (l *jobList) narrowed() string {
	names := make([]string, len(l.picked))
	for i, t := range l.picked {
		names[i] = t.Label()
	}
	return joined(names...)
}

func (l *jobList) show(tab int) {
	l.tab, l.rows = (tab+len(tabs))%len(tabs), scroll{}
	l.filter()
}

// chosen returns the place in the whole list.
func (l *jobList) chosen() (int, bool) {
	if l.rows.at < len(l.shown) {
		return l.shown[l.rows.at], true
	}
	return 0, false
}

// press returns false for a key that isn't about the list. While the user types, a
// letter is only a letter.
func (l *jobList) press(name string, typing bool) bool {
	switch name {
	case "up":
		l.rows.move(-1, len(l.shown))
	case "down":
		l.rows.move(1, len(l.shown))
	case "pgup":
		l.rows.move(-pageOfRows, len(l.shown))
	case "pgdown":
		l.rows.move(pageOfRows, len(l.shown))
	case "tab":
		l.show(l.tab + 1)
	case "shift+tab":
		l.show(l.tab - 1)
	case "k", "j", "home", "end":
		if typing {
			return false
		}
		l.rows.move(map[string]int{"k": -1, "j": 1, "home": -len(l.shown), "end": len(l.shown)}[name], len(l.shown))
	default:
		return false
	}
	return true
}

func (l *jobList) tabLine() string {
	count := map[verdict.Level]int{}
	for _, i := range l.fits {
		count[l.all[i].verdict]++
	}
	count[""] = len(l.fits)
	var out []string
	for i, v := range tabs {
		label := v.Label()
		if label == "" {
			label = "All"
		}
		label = fmt.Sprintf("%s %d", label, count[v])
		if i == l.tab {
			out = append(out, l.look.tab.Render(label))
		} else {
			out = append(out, l.look.dim.Render(label))
		}
	}
	return strings.Join(out, "    ")
}

func (l *jobList) view(width, height int) string {
	from, to := l.rows.window(len(l.shown), (height-1)/linesPerJob)
	var rows []string
	for i := from; i < to; i++ {
		rows = append(rows, l.row(l.all[l.shown[i]], i == l.rows.at, width))
	}
	if s := more(l.look, len(l.shown)-to); s != "" {
		rows = append(rows, s)
	}
	return strings.Join(rows, "\n")
}

func (l *jobList) row(x jobLine, chosen bool, width int) string {
	style, sign := l.look.level(x.verdict)
	points := fmt.Sprintf("%3d", x.score)
	if x.verdict == "" {
		points = "  –"
	}
	const before = len("▌ x 100  ") - len("▌") + 1
	room := width - before - lipgloss.Width(x.side) - margin
	title := short(oneLine(x.title), room)
	gap := strings.Repeat(" ", max(1, room-lipgloss.Width(title)+margin))
	if chosen {
		title = l.look.chosen.Render(title)
	}
	first := fmt.Sprintf("%s %s  %s%s%s", style.Render(sign), l.look.strong.Render(points), title, gap, l.look.dim.Render(x.side))
	second := strings.Repeat(" ", before-margin) + l.look.dim.Render(short(x.under, width-before))
	return l.look.row(chosen, first) + "\n" + l.look.row(chosen, second)
}
