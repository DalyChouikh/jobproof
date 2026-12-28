package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/setup"
	"github.com/DalyChouikh/jobproof/internal/store"
	"github.com/DalyChouikh/jobproof/internal/verdict"
)

const (
	scoreBarWidth = 20
	checkColumn   = 15
	dateLength    = len("2006-01-02")
)

type job struct {
	env         Env
	look        *look
	id          int64
	record      *check.Record
	ai          profile.AI
	page        viewport.Model
	justChecked bool
	choosingAI  bool
	reader      *reader
	wait        spinner.Model
}

type reader struct {
	name string
	stop context.CancelFunc
	done chan struct{}
}

type recordMsg struct {
	*check.Record
	ai profile.AI
}

type readMsg struct {
	by  *reader
	err error
}

func newJob(env Env, l *look, id int64) *job {
	return &job{env: env, look: l, id: id, page: viewport.New(), wait: spinner.New(spinner.WithSpinner(spinner.MiniDot))}
}

func (j *job) start() tea.Cmd {
	env, id := j.env, j.id
	return func() tea.Msg {
		st, err := env.tracker()
		if err != nil {
			return fail(err)()
		}
		defer st.Close()
		r, err := check.ReadRecord(st, id)
		if err != nil {
			return fail(err)()
		}
		p, err := profile.Load(env.Dir)
		if err != nil && !errors.Is(err, profile.ErrNone) {
			return fail(err)()
		}
		return recordMsg{r, p.AI}
	}
}

func (j *job) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case recordMsg:
		if msg.Job.ID == j.id {
			return j.show(msg)
		}
	case readMsg:
		if msg.by == j.reader && j.reader != nil {
			return j.finish(msg.err)
		}
	case spinner.TickMsg:
		if j.reader == nil {
			return nil
		}
		var tick tea.Cmd
		j.wait, tick = j.wait.Update(msg)
		return tick
	case tea.KeyPressMsg:
		return j.press(msg)
	}
	return nil
}

func (j *job) press(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "esc", "left", "q":
		if j.reader != nil {
			j.stop()
			return say("Stopped. The quick check stays.")
		}
		return leave("")
	case "s":
		if j.record != nil {
			return open(newStatus(j.env, j.look, j.record.Job))
		}
	case "a":
		if j.canRead() {
			if j.ai.Use == "" {
				j.choosingAI = true
				return open(newChooser(j.env, j.look, j.ai))
			}
			return j.read()
		}
	case "r":
		if j.canRecheck() {
			j.justChecked = true
			return open(newRecheck(j.env, j.look, j.record.Job.URL))
		}
	case "home":
		j.page.GotoTop()
	case "end":
		j.page.GotoBottom()
	default:
		j.page, _ = j.page.Update(msg)
	}
	return nil
}

func (j *job) show(msg recordMsg) tea.Cmd {
	j.record, j.ai = msg.Record, msg.ai
	if j.justChecked {
		j.page.GotoTop()
	}
	now := j.choosingAI || (j.justChecked && j.ai.Always)
	j.choosingAI, j.justChecked = false, false
	if now && j.ai.Use != "" && j.canRead() {
		return j.read()
	}
	return nil
}

func (j *job) read() tea.Cmd {
	by, err := check.Choose(j.env.Agents, j.ai.Use)
	if err != nil {
		return fail(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	r := &reader{by.Name(), cancel, make(chan struct{})}
	j.reader = r
	env, id := j.env, j.id
	return tea.Batch(j.wait.Tick, func() tea.Msg {
		defer close(r.done)
		c, err := check.New(env.Dir, env.Reader, env.Now)
		if err == nil {
			_, err = c.Read(ctx, id, by)
		}
		return readMsg{r, err}
	})
}

func (j *job) stop() {
	j.reader.stop()
	j.reader = nil
}

// quit waits, because an AI that outlives the app costs the user for nothing.
func (j *job) quit() {
	if r := j.reader; r != nil {
		j.stop()
		<-r.done
	}
}

func (j *job) finish(err error) tea.Cmd {
	name := j.reader.name
	j.stop()
	if err != nil {
		return fail(err)
	}
	j.page.GotoTop()
	return tea.Batch(j.start(), say(name+" read the job, and the rules decided again."))
}

func (j *job) canRead() bool {
	return j.reader == nil && j.record != nil && j.record.Checked && j.record.NeedsReading()
}

func (j *job) canRecheck() bool {
	return j.reader == nil && j.record != nil && j.record.Job.URL != ""
}

func (j *job) keys() []key.Binding {
	again := bind("r", "check again", "r")
	again.SetEnabled(j.canRecheck())
	full := bind("a", "full check with AI", "a")
	full.SetEnabled(j.canRead())
	leave := bind("esc", "back", "esc")
	if j.reader != nil {
		leave = bind("esc", "stop reading", "esc")
	}
	return []key.Binding{bind("↑↓", "scroll", "up", "down"), full, bind("s", "change status", "s"), again, leave}
}

func (j *job) view(width, height int) string {
	if j.record == nil {
		return ""
	}
	j.page.SetWidth(width)
	j.page.SetHeight(height)
	j.page.SetContent(j.content(width))
	if j.page.AtBottom() {
		return j.page.View()
	}
	j.page.SetHeight(height - 1)
	return j.page.View() + "\n" + j.look.dim.Render("↓ more below")
}

func (j *job) content(width int) string {
	r := j.record
	head := []string{j.look.title.Width(width).Render(oneLine(r.Job.Title))}
	if where := joined(r.Job.Company, r.Job.Location); where != "" {
		head = append(head, j.look.dim.Width(width).Render(where))
	}
	parts := []string{strings.Join(head, "\n"), j.decision()}
	if r.Checked {
		parts = append(parts, j.proof(width))
		parts = append(parts, j.warnings(width)...)
		parts = append(parts, j.dropped(width)...)
		parts = append(parts, j.questions(width)...)
		parts = append(parts, j.resume(width)...)
		parts = append(parts, j.section("Score", j.score(width)))
	}
	parts = append(parts, j.facts(width))
	if r.Job.Notes != "" {
		parts = append(parts, j.section("Notes", lipgloss.NewStyle().Width(width).Render(plain(r.Job.Notes))))
	}
	parts = append(parts, j.section("History", j.history(width)))
	return strings.Join(parts, "\n\n")
}

func (j *job) section(name, body string) string { return j.look.strong.Render(name) + "\n" + body }

func (j *job) decision() string {
	r := j.record
	if !r.Checked {
		return j.look.badge("") + "   " + r.Job.Status
	}
	line := j.look.badge(r.Verdict.Verdict) + "   " + j.look.bar(r.Score.Total, 100, scoreBarWidth) + fmt.Sprintf(" %d/100   ", r.Score.Total) + r.Job.Status
	switch {
	case j.reader != nil:
		line += "\n" + j.look.chosen.Render(j.wait.View()) + " " + j.reader.name + " is reading the job. This is the quick check meanwhile."
	case r.NeedsReading():
		line += "\n" + j.look.dim.Render("Quick check without AI: it can miss details. Press a for the full check.")
	case !r.Verdict.Quick:
		line += "\n" + j.look.dim.Render("Full check: an AI read the ad, and fixed rules decided.")
	}
	return line
}

func (j *job) proof(width int) string {
	var out []string
	for _, r := range j.record.Verdict.Rows {
		style, sign := j.look.level(r.Level)
		body := lipgloss.NewStyle().Width(max(1, width-checkColumn)).Render(oneLine(r.Why))
		if r.Quote != "" {
			body += "\n" + j.quote(r.Quote, width-checkColumn)
		}
		name := lipgloss.NewStyle().Width(checkColumn).Render(style.Render(sign) + " " + r.Check)
		out = append(out, lipgloss.JoinHorizontal(lipgloss.Top, name, body))
	}
	return strings.Join(out, "\n")
}

func (j *job) quote(s string, width int) string {
	const bar = "│ "
	text := j.look.quote.Width(max(1, width-lipgloss.Width(bar))).Render("“" + oneLine(s) + "”")
	lines := strings.Split(text, "\n")
	for i := range lines {
		lines[i] = j.look.dim.Render(bar) + lines[i]
	}
	return strings.Join(lines, "\n")
}

func (j *job) item(sign, text string, width int) string {
	return lipgloss.JoinHorizontal(lipgloss.Top, sign+" ", lipgloss.NewStyle().Width(max(1, width-margin)).Render(oneLine(text)))
}

func (j *job) warnings(width int) []string {
	var out []string
	for _, w := range j.record.Verdict.Warnings {
		out = append(out, j.item(j.look.unsure.Render("!"), w, width))
	}
	for _, x := range j.record.AppliedHere {
		out = append(out, j.item(j.look.unsure.Render("!"), fmt.Sprintf("You already applied to %s: %s (%s)", x.Company, x.Title, strings.ToLower(x.Status)), width))
	}
	if out == nil {
		return nil
	}
	return []string{strings.Join(out, "\n")}
}

func (j *job) dropped(width int) []string {
	var out []string
	for _, d := range j.record.Verdict.Dropped {
		out = append(out, j.item("-", d.What+": "+d.Why, width))
	}
	if out == nil {
		return nil
	}
	return []string{j.section("The AI also said this, but the ad doesn't prove it, so it doesn't count:", strings.Join(out, "\n"))}
}

func (j *job) questions(width int) []string {
	var out []string
	for _, n := range j.record.Verdict.Notes {
		out = append(out, j.item("-", n.Question, width))
	}
	if out == nil {
		return nil
	}
	return []string{j.section("The job doesn't say everything. You could ask:", strings.Join(out, "\n"))}
}

func (j *job) resume(width int) []string {
	r := j.record
	if r.Resume == "" || r.Verdict.Verdict == verdict.Cant {
		return nil
	}
	text := r.Resume
	if r.ResumeWhy != "" {
		text += ", because " + r.ResumeWhy
	}
	return []string{j.section("Resume to send", lipgloss.NewStyle().Width(width).Render(oneLine(text)))}
}

func (j *job) score(width int) string {
	s := j.record.Score
	var points []string
	for _, p := range s.Parts {
		points = append(points, fmt.Sprintf("%s %d/%d", p.Name, p.Got, p.Of))
	}
	if s.AgeLoss > 0 {
		points = append(points, fmt.Sprintf("Age -%d", s.AgeLoss))
	}
	lines := []string{strings.Join(points, " · ")}
	if s.Cap != "" {
		lines = append(lines, fmt.Sprintf("It can't go over %d, because %s.", s.Total+s.AgeLoss, s.Cap))
	}
	var needed, pluses []string
	for _, n := range s.Unmet {
		if skills := strings.Join(n.AnyOf, " or "); n.Plus {
			pluses = append(pluses, skills)
		} else {
			needed = append(needed, skills)
		}
	}
	if len(needed) > 0 {
		lines = append(lines, "Needed, and not in your profile: "+strings.Join(needed, ", "))
	}
	if len(pluses) > 0 {
		lines = append(lines, "Only a plus, so it costs nothing: "+strings.Join(pluses, ", "))
	}
	if s.Why != "" {
		lines = append(lines, "The AI's opinion: "+s.Why)
	}
	for i, l := range lines {
		lines[i] = lipgloss.NewStyle().Width(width).Render(oneLine(l))
	}
	return strings.Join(lines, "\n")
}

func (j *job) facts(width int) string {
	x := j.record.Job
	var out []string
	for _, f := range [][2]string{{"Posted", x.PostedOn}, {"Deadline", x.Deadline}, {"Checked", x.CheckedOn}, {"Applied", x.AppliedOn}} {
		if f[1] != "" {
			out = append(out, j.look.dim.Render(fmt.Sprintf("%-10s", f[0]))+f[1])
		}
	}
	for _, l := range j.record.Links {
		l = oneLine(l)
		out = append(out, j.look.link.Hyperlink(l).Render(short(l, width)))
	}
	if len(out) == 0 {
		return j.look.dim.Render("No link")
	}
	return strings.Join(out, "\n")
}

var spelled = strings.NewReplacer("cant_apply", "can't apply", "_", " ")

func (j *job) history(width int) string {
	var out []string
	for _, e := range j.record.History {
		day := e.At[:min(len(e.At), dateLength)]
		text := oneLine(e.What + "  " + spelled.Replace(e.Detail))
		out = append(out, j.look.dim.Render(day)+"  "+short(text, width-dateLength-margin))
	}
	return strings.Join(out, "\n")
}

// status changes the status of one job, then asks for a note.
type status struct {
	env    Env
	job    *store.Job
	look   *look
	picked string
	*prompt
}

type savedMsg struct{ notice string }

func newStatus(env Env, l *look, x *store.Job) *status {
	s := &status{env: env, look: l, job: x}
	s.ask()
	return s
}

func (s *status) ask() {
	var options []setup.Option
	for _, name := range store.Statuses {
		options = append(options, setup.Option{Value: name, Label: name})
	}
	current := s.picked
	if current == "" {
		current = s.job.Status
	}
	s.picked = ""
	s.prompt = newPrompt(s.look, &setup.Field{Ask: "What is the status now?", Hint: joined(s.job.Title, s.job.Company), Options: options, Picked: []string{current}})
}

func (s *status) start() tea.Cmd { return nil }

func (s *status) keys() []key.Binding { return append(s.prompt.keys(), bind("esc", "back", "esc")) }

func (s *status) update(msg tea.Msg) tea.Cmd {
	if m, ok := msg.(savedMsg); ok {
		return leave(m.notice)
	}
	if isEscape(msg) {
		if s.picked != "" {
			s.ask()
			return nil
		}
		return leave("")
	}
	values, done := s.prompt.update(msg)
	switch {
	case !done:
		return nil
	case s.picked == "":
		s.picked = values[0]
		s.prompt = newPrompt(s.look, &setup.Field{Ask: "Add a note?", Hint: s.job.Status + " → " + s.picked + ". Leave it empty if you have none.", Example: "Sent through their site", Optional: true})
		return nil
	}
	return s.save(values[0])
}

func (s *status) save(note string) tea.Cmd {
	env, x, to := s.env, s.job, s.picked
	return func() tea.Msg {
		st, err := env.tracker()
		if err != nil {
			return fail(err)()
		}
		defer st.Close()
		if _, err := st.SetStatus(x.ID, to, note); err != nil {
			return fail(err)()
		}
		return savedMsg{fmt.Sprintf("Saved: %s is now %s.", joined(x.Title, x.Company), strings.ToLower(to))}
	}
}
