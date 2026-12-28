package tui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/DalyChouikh/jobproof/internal/setup"
	"github.com/DalyChouikh/jobproof/internal/store"
	"github.com/DalyChouikh/jobproof/internal/verdict"
)

const (
	linesPerJob = 2
	anyStatus   = "any"
)

var tabs = []verdict.Level{"", verdict.Can, verdict.Ask, verdict.Cant}

type jobs struct {
	env       Env
	look      *look
	filter    store.Filter
	all       []*store.Job // fits the filter, whatever the verdict
	shown     []*store.Job
	tab       int
	list      scroll
	search    textinput.Model
	searching bool
	loaded    bool
	ready     bool // the setup is finished
}

type jobsMsg struct {
	filter store.Filter
	jobs   []*store.Job
	ready  bool
}

func newJobs(env Env, l *look) *jobs {
	j := &jobs{env: env, look: l, search: l.input()}
	j.search.Placeholder = "Title, company or place"
	return j
}

func (j *jobs) start() tea.Cmd {
	env, filter := j.env, j.filter
	return func() tea.Msg {
		s, err := env.setup()
		if err != nil {
			return fail(err)()
		}
		next, _, _ := s.Next()
		st, err := env.tracker()
		if err != nil {
			return fail(err)()
		}
		defer st.Close()
		list, err := st.List(filter)
		if err != nil {
			return fail(err)()
		}
		return jobsMsg{filter, list, next == nil}
	}
}

func (j *jobs) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case jobsMsg:
		if msg.filter == j.filter { // an older search can answer late
			j.all, j.ready, j.loaded = msg.jobs, msg.ready, true
			j.show()
		}
	case statusPickedMsg:
		j.filter.Status = msg.status
		return j.start()
	case tea.KeyPressMsg:
		return j.press(msg)
	case tea.PasteMsg:
		if j.searching {
			return j.typeIn(msg)
		}
		return j.check(msg.Content)
	}
	return nil
}

func (j *jobs) show() {
	var at int64
	if j.list.at < len(j.shown) {
		at = j.shown[j.list.at].ID
	}
	j.shown = nil
	for _, x := range j.all {
		if tabs[j.tab] == "" || x.Verdict == string(tabs[j.tab]) {
			j.shown = append(j.shown, x)
		}
	}
	j.list.at = max(0, slices.IndexFunc(j.shown, func(x *store.Job) bool { return x.ID == at }))
}

func (j *jobs) press(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "up":
		j.list.move(-1, len(j.shown))
		return nil
	case "down":
		j.list.move(1, len(j.shown))
		return nil
	case "pgup":
		j.list.move(-pageOfRows, len(j.shown))
		return nil
	case "pgdown":
		j.list.move(pageOfRows, len(j.shown))
		return nil
	case "tab", "shift+tab":
		step := 1
		if msg.String() == "shift+tab" {
			step = len(tabs) - 1
		}
		j.tab = (j.tab + step) % len(tabs)
		j.show()
		return nil
	}
	if j.searching {
		return j.pressInSearch(msg)
	}
	switch msg.String() {
	case "k":
		j.list.move(-1, len(j.shown))
	case "j":
		j.list.move(1, len(j.shown))
	case "home":
		j.list.at = 0
	case "end":
		j.list.move(len(j.shown), len(j.shown))
	case "enter":
		if x := j.chosen(); x != nil {
			return open(newJob(j.env, j.look, x.ID))
		}
	case "s":
		if x := j.chosen(); x != nil {
			return open(newStatus(j.env, j.look, x))
		}
	case "c":
		return j.check("")
	case "f":
		return open(newStatusFilter(j.look, j.filter.Status))
	case "p":
		return j.profile()
	case "/":
		j.searching = true
	case "esc":
		if j.filtered() {
			return j.clear()
		}
	case "q":
		return tea.Quit
	}
	return nil
}

func (j *jobs) pressInSearch(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "enter":
		j.searching = false
		return nil
	case "esc":
		return j.clear()
	}
	return j.typeIn(msg)
}

func (j *jobs) typeIn(msg tea.Msg) tea.Cmd {
	j.search, _ = j.search.Update(msg)
	j.filter.Search = strings.TrimSpace(j.search.Value())
	return j.start()
}

func (j *jobs) filtered() bool { return j.filter != store.Filter{} || j.tab != 0 }

func (j *jobs) clear() tea.Cmd {
	j.searching, j.tab, j.filter = false, 0, store.Filter{}
	j.search.Reset()
	return j.start()
}

func (j *jobs) chosen() *store.Job {
	if j.list.at < len(j.shown) {
		return j.shown[j.list.at]
	}
	return nil
}

func (j *jobs) check(pasted string) tea.Cmd {
	if !j.ready {
		return tea.Sequence(j.profile(), say("I need these answers before I can check a job."))
	}
	return open(newCheck(j.env, j.look, pasted))
}

func (j *jobs) profile() tea.Cmd {
	s, err := j.env.setup()
	if err != nil {
		return fail(err)
	}
	if j.ready {
		return open(newProfile(j.env, j.look))
	}
	i, err := newInterview(j.env, j.look, s)
	if err != nil {
		return fail(err)
	}
	return open(i)
}

func (j *jobs) keys() []key.Binding {
	move := bind("↑↓", "move", "up", "down")
	if j.searching {
		return []key.Binding{move, bind("enter", "keep search", "enter"), bind("esc", "clear", "esc")}
	}
	profile := bind("p", "your profile", "p")
	if !j.ready {
		profile = bind("p", "finish the setup", "p")
	}
	check, quit := bind("c", "check a job", "c"), bind("q", "quit", "q")
	if len(j.all) == 0 && !j.filtered() {
		return []key.Binding{check, profile, quit}
	}
	reset := bind("esc", "show all", "esc")
	reset.SetEnabled(j.filtered())
	return []key.Binding{move, bind("enter", "open", "enter"), check, bind("s", "status", "s"), bind("tab", "verdict", "tab"), bind("f", "filter", "f"), bind("/", "search", "/"), reset, profile, quit}
}

func (j *jobs) view(width, height int) string {
	if !j.loaded {
		return ""
	}
	if len(j.all) == 0 && !j.filtered() && !j.searching {
		return j.empty(width)
	}
	head := j.tabLine() + "\n"
	if j.searching || j.filter.Search != "" {
		j.search.SetWidth(max(1, width-margin-1))
		head += j.search.View() + "\n"
	}
	if j.filter.Status != "" {
		head += j.look.dim.Render("Status: "+j.filter.Status) + "\n"
	}
	if len(j.shown) == 0 {
		return head + "\n" + j.look.dim.Render("No job fits. Press esc to see them all.")
	}
	from, to := j.list.window(len(j.shown), (height-lipgloss.Height(head)-1)/linesPerJob)
	rows := make([]string, 0, to-from)
	for i := from; i < to; i++ {
		rows = append(rows, j.row(j.shown[i], i == j.list.at, width))
	}
	out := head + "\n" + strings.Join(rows, "\n")
	if s := more(j.look, len(j.shown)-to); s != "" {
		out += "\n" + s
	}
	return out
}

func (j *jobs) empty(width int) string {
	lines := []string{
		j.look.title.Render("No jobs yet"), "",
		lipgloss.NewStyle().Width(width).Render("Press c and paste a link to a job. I tell you if you can really apply, and show the sentence that proves it."),
	}
	if !j.ready {
		lines = append(lines, "", j.look.unsure.Render("? ")+"Your setup isn't finished. Press p to go on.")
	}
	return strings.Join(lines, "\n")
}

func (j *jobs) tabLine() string {
	count := map[verdict.Level]int{"": len(j.all)}
	for _, x := range j.all {
		if x.Verdict != "" {
			count[verdict.Level(x.Verdict)]++
		}
	}
	var out []string
	for i, v := range tabs {
		label := v.Label()
		if label == "" {
			label = "All"
		}
		label = fmt.Sprintf("%s %d", label, count[v])
		if i == j.tab {
			out = append(out, j.look.tab.Render(label))
		} else {
			out = append(out, j.look.dim.Render(label))
		}
	}
	return strings.Join(out, "    ")
}

func (j *jobs) row(x *store.Job, chosen bool, width int) string {
	style, sign := j.look.level(verdict.Level(x.Verdict))
	points := strconv.Itoa(x.Score)
	if x.Verdict == "" {
		points = "–"
	}
	const before = len("▌ x 100  ") - len("▌") + 1
	status := x.Status
	room := width - before - lipgloss.Width(status) - margin
	title := short(oneLine(x.Title), room)
	gap := strings.Repeat(" ", max(1, room-lipgloss.Width(title)+margin))
	if chosen {
		title = j.look.chosen.Render(title)
	}
	first := fmt.Sprintf("%s %s  %s%s%s", style.Render(sign), j.look.strong.Render(fmt.Sprintf("%3s", points)), title, gap, j.look.dim.Render(status))
	second := strings.Repeat(" ", before-margin) + j.look.dim.Render(short(joined(x.Company, x.Location), width-before))
	return j.look.row(chosen, first) + "\n" + j.look.row(chosen, second)
}

type statusPickedMsg struct{ status string }

type statusFilter struct{ *prompt }

func newStatusFilter(l *look, current string) statusFilter {
	options := []setup.Option{{Value: anyStatus, Label: "Any status"}}
	for _, s := range store.Statuses {
		options = append(options, setup.Option{Value: s, Label: s})
	}
	return statusFilter{newPrompt(l, &setup.Field{Ask: "Show jobs with which status?", Options: options, Picked: []string{current}})}
}

func (s statusFilter) start() tea.Cmd { return nil }

func (s statusFilter) keys() []key.Binding {
	return append(s.prompt.keys(), bind("esc", "back", "esc"))
}

func (s statusFilter) update(msg tea.Msg) tea.Cmd {
	if isEscape(msg) {
		return leave("")
	}
	values, done := s.prompt.update(msg)
	if !done {
		return nil
	}
	picked := statusPickedMsg{values[0]}
	if picked.status == anyStatus {
		picked.status = ""
	}
	return tea.Sequence(leave(""), func() tea.Msg { return picked })
}

func isEscape(msg tea.Msg) bool {
	press, ok := msg.(tea.KeyPressMsg)
	return ok && press.String() == "esc"
}
