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

	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/search"
	"github.com/DalyChouikh/jobproof/internal/setup"
	"github.com/DalyChouikh/jobproof/internal/store"
)

type job struct {
	*sheet
	env         Env
	id          int64
	ai          profile.AI
	justChecked bool
	newLink     bool // the user pasted it just now
	newSite     string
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
	ai      profile.AI
	newSite string
}

type readMsg struct {
	by  *reader
	err error
}

func newJob(env Env, l *look, id int64) *job {
	return &job{sheet: &sheet{look: l, page: viewport.New()}, env: env, id: id, wait: spinner.New(spinner.WithSpinner(spinner.MiniDot))}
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
		site := ""
		if s, err := search.LoadSources(env.Dir); err == nil {
			site = s.NewSite(r.Job.URL)
		}
		return recordMsg{r, p.AI, site}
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
		if j.newLink && j.newSite != "" {
			return replace(newOffer(j.env, j.look, j.newSite, j.record.Job.URL))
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
	case "o":
		if j.record != nil {
			return j.env.visit(j.record.Job.URL)
		}
	default:
		j.scroll(msg)
	}
	return nil
}

func (j *job) show(msg recordMsg) tea.Cmd {
	j.record, j.ai, j.newSite = msg.Record, msg.ai, msg.newSite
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
		c, err := env.checker()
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
	page := bind("o", "open its page", "o")
	page.SetEnabled(j.env.Show != nil && j.record != nil && j.record.Job.URL != "")
	leave := bind("esc", "back", "esc")
	if j.reader != nil {
		leave = bind("esc", "stop reading", "esc")
	}
	return []key.Binding{bind("↑↓", "scroll", "up", "down"), full, bind("s", "change status", "s"), page, again, leave}
}

func (j *job) view(width, height int) string { return j.draw(width, height, j.note()) }

func (j *job) note() string {
	switch {
	case j.reader != nil:
		return j.look.chosen.Render(j.wait.View()) + " " + j.reader.name + " is reading the job. This is the quick check meanwhile."
	case j.record == nil || !j.record.Checked:
		return ""
	case j.record.NeedsReading():
		return j.look.dim.Render("Quick check without AI: it can miss details. Press a for the full check.")
	case !j.record.Verdict.Quick:
		return j.look.dim.Render("Full check: an AI read the ad, and fixed rules decided.")
	}
	return ""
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
