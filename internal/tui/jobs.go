package tui

import (
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/order"
	"github.com/DalyChouikh/jobproof/internal/setup"
	"github.com/DalyChouikh/jobproof/internal/store"
	"github.com/DalyChouikh/jobproof/internal/verdict"
	"github.com/DalyChouikh/jobproof/internal/when"
)

const anyStatus = "any"

type jobs struct {
	env       Env
	look      *look
	filter    store.Filter
	all       []*store.Job
	list      jobList
	search    textinput.Model
	searching bool
	order     order.By
	loaded    bool
	ready     bool // the setup is finished
}

type jobsMsg struct {
	filter store.Filter
	jobs   []*store.Job
	order  order.By
	ready  bool
}

func newJobs(env Env, l *look) *jobs {
	j := &jobs{env: env, look: l, list: jobList{look: l}, search: l.input()}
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
		rules := s.Profile().Rules
		by := check.OrderOf(rules)
		check.SortJobs(list, by, rules.Since(env.Now()))
		return jobsMsg{filter, list, by, next == nil}
	}
}

func (j *jobs) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case jobsMsg:
		if msg.filter == j.filter { // an older search can answer late
			j.all, j.order, j.ready, j.loaded = msg.jobs, msg.order, msg.ready, true
			j.show()
		}
	case orderMsg:
		j.list.set(nil)
		return j.start()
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
	lines := make([]jobLine, len(j.all))
	for i, x := range j.all {
		lines[i] = jobLine{strconv.FormatInt(x.ID, 10), x.Title, joined(x.Company, x.Location, when.Age(x.PostedOn, j.env.Now())), x.Status, verdict.Level(x.Verdict), x.Score}
	}
	j.list.set(lines)
}

func (j *jobs) press(msg tea.KeyPressMsg) tea.Cmd {
	if j.list.press(msg.String(), j.searching) {
		return nil
	}
	if j.searching {
		return j.pressInSearch(msg)
	}
	switch msg.String() {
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
	case "n":
		return j.find()
	case "w":
		return open(newPlaces(j.env, j.look))
	case "f":
		return open(newStatusFilter(j.look, j.filter.Status))
	case "p":
		return j.profile()
	case "b":
		if j.chosen() != nil && j.ready {
			return open(newOrdering(j.env, j.look, j.order))
		}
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

func (j *jobs) filtered() bool { return j.filter != store.Filter{} || j.list.tab != 0 }

func (j *jobs) clear() tea.Cmd {
	j.searching, j.filter = false, store.Filter{}
	j.search.Reset()
	j.list.show(0)
	return j.start()
}

func (j *jobs) chosen() *store.Job {
	if i, ok := j.list.chosen(); ok {
		return j.all[i]
	}
	return nil
}

func (j *jobs) check(pasted string) tea.Cmd {
	return j.whenReady("I need these answers before I can check a job.", func() screen { return newCheck(j.env, j.look, pasted) })
}

func (j *jobs) find() tea.Cmd {
	return j.whenReady("I need these answers before I can look for jobs.", func() screen { return newHunt(j.env, j.look) })
}

func (j *jobs) whenReady(otherwise string, next func() screen) tea.Cmd {
	if !j.ready {
		return tea.Sequence(j.profile(), say(otherwise))
	}
	return open(next())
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
	find, check, quit := bind("n", "find new jobs", "n"), bind("c", "check a job", "c"), bind("q", "quit", "q")
	sites := siteKey()
	if len(j.all) == 0 && !j.filtered() {
		return []key.Binding{find, check, sites, profile, quit}
	}
	reset, sorted := bind("esc", "show all", "esc"), orderKey()
	reset.SetEnabled(j.filtered())
	sorted.SetEnabled(j.ready)
	return []key.Binding{move, bind("enter", "open", "enter"), find, check, bind("s", "status", "s"), bind("tab", "verdict", "tab"), bind("f", "filter", "f"), sorted, bind("/", "search", "/"), reset, sites, profile, quit}
}

func (j *jobs) view(width, height int) string {
	if !j.loaded {
		return ""
	}
	if len(j.all) == 0 && !j.filtered() && !j.searching {
		return j.empty(width)
	}
	head := j.list.tabLine() + "\n"
	if j.searching || j.filter.Search != "" {
		j.search.SetWidth(max(1, width-margin-1))
		head += j.search.View() + "\n"
	}
	if s := j.shows(); s != "" {
		head += j.look.dim.Render(s) + "\n"
	}
	if len(j.list.shown) == 0 {
		return head + "\n" + j.look.dim.Render("No job fits. Press esc to see them all.")
	}
	return head + "\n" + j.list.view(width, height-lipgloss.Height(head))
}

// shows says how the list differs from the usual one.
func (j *jobs) shows() string {
	var status, sorted string
	if j.filter.Status != "" {
		status = "Status: " + j.filter.Status
	}
	if j.order != order.Best {
		sorted = j.order.Label()
	}
	return joined(status, sorted)
}

func (j *jobs) empty(width int) string {
	lines := []string{
		j.look.title.Render("No jobs yet"), "",
		lipgloss.NewStyle().Width(width).Render("Press n and I look for jobs that fit you. Or press c and paste a link to one. I tell you if you can really apply, and show the sentence that proves it."), "",
		lipgloss.NewStyle().Width(width).Render("Press w to see the job sites I look in, and to add your own."),
	}
	if !j.ready {
		lines = append(lines, "", j.look.unsure.Render("? ")+"Your setup isn't finished. Press p to go on.")
	}
	return strings.Join(lines, "\n")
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
