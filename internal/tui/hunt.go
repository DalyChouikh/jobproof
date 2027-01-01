package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/search"
	"github.com/DalyChouikh/jobproof/internal/store"
)

const (
	siteColumn = 26
	mostSites  = 16
	keptNote   = "Added to your jobs."
	hiddenNote = "Hidden from now on. It's in your jobs as Skipped."
)

// hunt looks for new jobs and lists them.
type hunt struct {
	env     Env
	look    *look
	about   string
	reports []search.Report
	result  *search.Result
	list    jobList
	running *running
	wait    spinner.Model
}

// running is one search. Its answers can still come in after the user stopped it.
type running struct {
	stop     context.CancelFunc
	progress chan []search.Report
}

type (
	huntMsg struct {
		by      *running
		reports []search.Report
	}
	huntedMsg struct {
		by     *running
		result *search.Result
		err    error
	}
	keptMsg struct {
		link string
		id   int64
	}
	hiddenMsg struct{ link string }
)

func newHunt(env Env, l *look) *hunt {
	return &hunt{env: env, look: l, list: jobList{look: l}, wait: spinner.New(spinner.WithSpinner(spinner.MiniDot))}
}

func (h *hunt) start() tea.Cmd {
	if h.result != nil || h.running != nil {
		return nil
	}
	return h.run()
}

func (h *hunt) run() tea.Cmd {
	s, err := search.New(h.env.Dir, h.env.Reader, h.env.Now)
	if err != nil {
		return tea.Sequence(leave(""), fail(err))
	}
	ctx, cancel := context.WithCancel(context.Background())
	r := &running{cancel, make(chan []search.Report, mostSites)}
	h.about, h.running, h.reports, h.result = s.Wish().String(), r, nil, nil
	return tea.Batch(h.wait.Tick, func() tea.Msg {
		defer close(r.progress)
		result, err := s.Run(ctx, func(reports []search.Report) {
			select {
			case r.progress <- reports:
			case <-ctx.Done():
			}
		})
		return huntedMsg{r, result, err}
	}, r.next)
}

func (r *running) next() tea.Msg {
	if reports, more := <-r.progress; more {
		return huntMsg{r, reports}
	}
	return nil
}

func (h *hunt) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case huntMsg:
		if msg.by != h.running {
			return nil
		}
		h.reports = msg.reports
		return msg.by.next
	case huntedMsg:
		if msg.by != h.running {
			return nil
		}
		h.stop()
		if msg.err != nil {
			return tea.Sequence(leave(""), fail(msg.err))
		}
		h.result, h.reports = msg.result, msg.result.Reports
		h.show()
	case placesMsg:
		if h.running != nil {
			h.stop()
		}
		h.result = nil
	case siftedMsg:
		h.list.narrow(msg.picked)
	case orderMsg:
		if h.result != nil {
			h.result.Sort(msg.by)
			h.list.set(nil)
			h.show()
		}
	case keptMsg:
		h.forget(msg.link)
	case hiddenMsg:
		h.forget(msg.link)
		return say(hiddenNote)
	case spinner.TickMsg:
		if h.running == nil {
			return nil
		}
		var tick tea.Cmd
		h.wait, tick = h.wait.Update(msg)
		return tick
	case tea.KeyPressMsg:
		return h.press(msg.String())
	}
	return nil
}

func (h *hunt) stop() {
	h.running.stop()
	h.running = nil
}

func (h *hunt) press(name string) tea.Cmd {
	if name == "esc" && h.list.filtered() && h.running == nil {
		h.list.reset()
		return nil
	}
	if name == "esc" || name == "q" {
		if h.running != nil {
			h.stop()
		}
		return leave("")
	}
	if name == "w" {
		return open(newPlaces(h.env, h.look))
	}
	if h.running != nil || h.list.press(name, false) {
		return nil
	}
	if name == "r" {
		return h.run()
	}
	if name == "f" && h.result != nil && len(h.result.Jobs) > 0 {
		return openSifting(&h.list)
	}
	x, ok := h.chosen()
	if !ok {
		return nil
	}
	switch name {
	case "b":
		return open(newOrdering(h.env, h.look, h.result.Order))
	case "enter":
		return open(newLead(h.env, h.look, x))
	case "o":
		return h.env.visit(x.Posting.URL)
	case "x":
		return hide(h.env, x)
	}
	return nil
}

func (h *hunt) chosen() (check.Assessment, bool) {
	if i, ok := h.list.chosen(); ok && h.result != nil {
		return h.result.Jobs[i], true
	}
	return check.Assessment{}, false
}

func (h *hunt) forget(link string) {
	if h.result != nil {
		h.result.Jobs = slices.DeleteFunc(h.result.Jobs, func(a check.Assessment) bool { return a.Posting.URL == link })
		h.show()
	}
}

func (h *hunt) show() {
	lines := make([]jobLine, len(h.result.Jobs))
	for i, a := range h.result.Jobs {
		p := a.Posting
		lines[i] = jobLine{p.URL, p.Title, joined(p.Company, a.Verdict.Catch, p.Location, h.result.Age(p, h.env.Now())), p.Source, a.Verdict.Verdict, a.Score.Total, a.Tags(h.env.Now())}
	}
	h.list.set(lines)
}

func (h *hunt) keys() []key.Binding {
	back := bind("esc", "back", "esc")
	if h.running != nil {
		return []key.Binding{siteKey(), bind("esc", "stop", "esc")}
	}
	if h.list.filtered() {
		back = bind("esc", "show all", "esc")
	}
	again, sites := bind("r", "search again", "r"), siteKey()
	if _, ok := h.chosen(); !ok {
		return []key.Binding{bind("tab", "verdict", "tab"), siftKey(), again, sites, back}
	}
	page := bind("o", "open its page", "o")
	page.SetEnabled(h.env.Show != nil)
	return []key.Binding{bind("↑↓", "move", "up", "down"), bind("enter", "read", "enter"), bind("x", "not for me", "x"), page, bind("tab", "verdict", "tab"), siftKey(), orderKey(), again, sites, back}
}

func (h *hunt) view(width, height int) string {
	switch {
	case h.running != nil:
		return h.look.title.Render("Looking for jobs that fit you") + "\n" + h.look.hint(h.about, width) + "\n\n" + h.sites(width)
	case h.result == nil:
		return ""
	case len(h.reports) == 0:
		return h.look.title.Render("I have no place to look in") + "\n" + h.look.hint("Every place that has jobs for you is switched off. Press w to switch one on or to add a site.", width)
	case len(h.result.Jobs) == 0:
		return h.look.title.Render("Nothing new fits you right now") + "\n" + h.look.hint(h.counts(), width) + "\n\n" + h.sites(width)
	}
	head := h.list.tabLine() + "\n" + h.look.hint(h.counts(), width) + "\n"
	if s := h.trouble(width); s != "" {
		head += s + "\n"
	}
	if len(h.list.shown) == 0 {
		if len(h.list.picked) > 0 {
			return head + "\n" + h.look.dim.Render("No job fits. Press esc to see them all.")
		}
		return head + "\n" + h.look.dim.Render("None with this verdict. Press tab for the others.")
	}
	return head + "\n" + h.list.view(width, height-lipgloss.Height(head))
}

func (h *hunt) sites(width int) string {
	var out []string
	for _, r := range h.reports {
		sign, text := h.look.good.Render("✓"), fmt.Sprintf("%d that fit", r.Jobs)
		switch {
		case !r.Done:
			sign, text = h.look.chosen.Render(h.wait.View()), r.Slow
		case r.Missing() != "":
			sign = h.look.unsure.Render("!")
			text += ". " + said(r.Missing())
		}
		out = append(out, fmt.Sprintf("%s %-*s%s", sign, siteColumn, r.Name, h.look.dim.Render(short(text, width-siteColumn-margin))))
	}
	if h.running != nil && !slices.ContainsFunc(h.reports, func(r search.Report) bool { return !r.Done }) {
		out = append(out, "", h.look.chosen.Render(h.wait.View())+" Checking each one against your profile…")
	}
	return strings.Join(out, "\n")
}

func (h *hunt) counts() string {
	if s := h.list.narrowed(); s != "" {
		return joined(s, h.result.Order.Label())
	}
	parts := []string{h.about}
	if n := h.result.Known; n > 0 {
		parts = append(parts, fmt.Sprintf("%d already in your jobs", n))
	}
	if since := h.env.Now().Sub(h.result.At); since >= time.Minute {
		parts = append(parts, fmt.Sprintf("found %d min ago", int(since.Minutes())))
	}
	if len(h.result.Jobs) > 0 {
		parts = append(parts, h.result.Order.Label())
	}
	return joined(parts...)
}

// trouble names the sites that gave nothing or not everything.
func (h *hunt) trouble(width int) string {
	var out []string
	for _, r := range h.reports {
		if s := r.Missing(); s != "" {
			out = append(out, r.Name+": "+s)
		}
	}
	if out == nil {
		return ""
	}
	return h.look.item(h.look.unsure.Render("!"), "Not complete. "+strings.Join(out, ". ")+".", width)
}

// lead is a job that the search found. It isn't in the user's jobs yet.
type lead struct {
	*sheet
	env Env
	job check.Assessment
}

func newLead(env Env, l *look, a check.Assessment) *lead {
	return &lead{&sheet{look: l, record: a.Preview(), page: viewport.New()}, env, a}
}

func (l *lead) start() tea.Cmd { return nil }

func (l *lead) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case keptMsg:
		if msg.link == l.job.Posting.URL {
			j := newJob(l.env, l.look, msg.id)
			j.justChecked = true
			return tea.Sequence(replace(j), say(keptNote))
		}
	case hiddenMsg:
		if msg.link == l.job.Posting.URL {
			return leave(hiddenNote)
		}
	case tea.KeyPressMsg:
		switch msg.String() {
		case "esc", "left", "q":
			return leave("")
		case "enter":
			return keep(l.env, l.job)
		case "x":
			return hide(l.env, l.job)
		case "o":
			return l.env.visit(l.job.Posting.URL)
		default:
			l.scroll(msg)
		}
	}
	return nil
}

func (l *lead) keys() []key.Binding {
	page := bind("o", "open its page", "o")
	page.SetEnabled(l.env.Show != nil)
	return []key.Binding{bind("↑↓", "scroll", "up", "down"), bind("enter", "add to my jobs", "enter"), bind("x", "not for me", "x"), page, bind("esc", "back", "esc")}
}

func (l *lead) view(width, height int) string {
	return l.draw(width, height, l.look.dim.Width(width).Render("Quick check without AI: it can miss details. Press enter to add the job; then an AI can read it in full."))
}

func keep(env Env, a check.Assessment) tea.Cmd {
	return func() tea.Msg {
		c, err := env.checker()
		if err != nil {
			return fail(err)()
		}
		o, err := c.Keep(a.Posting)
		if err != nil {
			return fail(err)()
		}
		return keptMsg{a.Posting.URL, o.Job.ID}
	}
}

func hide(env Env, a check.Assessment) tea.Cmd {
	return func() tea.Msg {
		c, err := env.checker()
		if err == nil {
			_, err = c.Take(a.Posting, store.Skipped, "")
		}
		if err != nil {
			return fail(err)()
		}
		return hiddenMsg{a.Posting.URL}
	}
}
