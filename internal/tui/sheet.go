package tui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/verdict"
	"github.com/DalyChouikh/jobproof/internal/when"
)

const (
	scoreBarWidth = 20
	checkColumn   = 17
	dayColumn     = len(when.Shown) + 1
)

// sheet shows everything about one job.
type sheet struct {
	look   *look
	record *check.Record
	page   viewport.Model
}

func (sh *sheet) scroll(msg tea.KeyPressMsg) {
	switch msg.String() {
	case "home":
		sh.page.GotoTop()
	case "end":
		sh.page.GotoBottom()
	default:
		sh.page, _ = sh.page.Update(msg)
	}
}

func (sh *sheet) draw(width, height int, note string) string {
	if sh.record == nil {
		return ""
	}
	sh.page.SetWidth(width)
	sh.page.SetHeight(height)
	sh.page.SetContent(sh.content(width, note))
	if sh.page.AtBottom() {
		return sh.page.View()
	}
	sh.page.SetHeight(height - 1)
	return sh.page.View() + "\n" + sh.look.dim.Render("↓ more below")
}

func (sh *sheet) content(width int, note string) string {
	r := sh.record
	head := []string{sh.look.title.Width(width).Render(oneLine(r.Job.Title))}
	if where := joined(r.Job.Company, r.Job.Location); where != "" {
		head = append(head, sh.look.dim.Width(width).Render(where))
	}
	parts := []string{strings.Join(head, "\n"), sh.decision(note)}
	if r.Checked {
		parts = append(parts, sh.proof(width))
		parts = append(parts, sh.warnings(width)...)
		parts = append(parts, sh.dropped(width)...)
		parts = append(parts, sh.goodToKnow(width)...)
		parts = append(parts, sh.questions(width)...)
		parts = append(parts, sh.resume(width)...)
		parts = append(parts, sh.section("Score", sh.score(width)))
	}
	parts = append(parts, sh.facts(width))
	if r.Job.Notes != "" {
		parts = append(parts, sh.section("Notes", lipgloss.NewStyle().Width(width).Render(when.InWords(plain(r.Job.Notes)))))
	}
	if len(r.History) > 0 {
		parts = append(parts, sh.section("History", sh.history(width)))
	}
	return strings.Join(parts, "\n\n")
}

func (sh *sheet) section(name, body string) string { return sh.look.strong.Render(name) + "\n" + body }

func (sh *sheet) decision(note string) string {
	r := sh.record
	line := sh.look.badge("")
	if r.Checked {
		line = sh.look.badge(r.Verdict.Verdict) + "   " + sh.look.bar(r.Score.Total, 100, scoreBarWidth) + fmt.Sprintf(" %d/100", r.Score.Total)
	}
	if r.Job.Status != "" {
		line += "   " + r.Job.Status
	}
	if note != "" {
		line += "\n" + note
	}
	return line
}

func (sh *sheet) proof(width int) string {
	var out []string
	for _, r := range sh.record.Verdict.Rows {
		style, sign := sh.look.level(r.Level)
		out = append(out, sh.row(style.Render(sign)+" "+r.Check, when.InWords(r.Why), r.Quote, width))
	}
	if p := sh.record.Verdict.Pay; p != nil {
		out = append(out, sh.row("· Pay", p.String(), p.Quote, width))
	}
	return strings.Join(out, "\n")
}

func (sh *sheet) row(name, why, quote string, width int) string {
	body := lipgloss.NewStyle().Width(max(1, width-checkColumn)).Render(oneLine(why))
	if quote != "" {
		body += "\n" + sh.quote(quote, width-checkColumn)
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, lipgloss.NewStyle().Width(checkColumn).Render(name), body)
}

func (sh *sheet) quote(s string, width int) string {
	const bar = "│ "
	text := sh.look.quote.Width(max(1, width-lipgloss.Width(bar))).Render("“" + oneLine(s) + "”")
	lines := strings.Split(text, "\n")
	for i := range lines {
		lines[i] = sh.look.dim.Render(bar) + lines[i]
	}
	return strings.Join(lines, "\n")
}

func (sh *sheet) warnings(width int) []string {
	var out []string
	for _, w := range sh.record.Verdict.Warnings {
		out = append(out, sh.look.item(sh.look.unsure.Render("!"), w, width))
	}
	for _, x := range sh.record.AppliedHere {
		out = append(out, sh.look.item(sh.look.unsure.Render("!"), fmt.Sprintf("You already applied to %s: %s (%s)", x.Company, x.Title, strings.ToLower(x.Status)), width))
	}
	if out == nil {
		return nil
	}
	return []string{strings.Join(out, "\n")}
}

func (sh *sheet) dropped(width int) []string {
	var out []string
	for _, d := range sh.record.Verdict.Dropped {
		out = append(out, sh.look.item("-", d.What+": "+d.Why, width))
	}
	if out == nil {
		return nil
	}
	return []string{sh.section("The AI also said this, but the ad doesn't prove it, so it doesn't count:", strings.Join(out, "\n"))}
}

func (sh *sheet) goodToKnow(width int) []string {
	var out []string
	for _, x := range sh.record.Verdict.GoodToKnow {
		out = append(out, sh.row(x.About, x.Says, x.Quote, width))
	}
	if out == nil {
		return nil
	}
	return []string{sh.section("Good to know", strings.Join(out, "\n"))}
}

func (sh *sheet) questions(width int) []string {
	var out []string
	for _, n := range sh.record.Verdict.Notes {
		out = append(out, sh.look.item("-", n.Question, width))
	}
	if out == nil {
		return nil
	}
	return []string{sh.section("The job doesn't say everything. You could ask:", strings.Join(out, "\n"))}
}

func (sh *sheet) resume(width int) []string {
	r := sh.record
	if r.Resume == "" || r.Verdict.Verdict == verdict.Cant {
		return nil
	}
	text := r.Resume
	if r.ResumeWhy != "" {
		text += ", because " + r.ResumeWhy
	}
	lines := lipgloss.NewStyle().Width(width).Render(oneLine(text))
	if r.ResumePath != "" {
		lines += "\n" + sh.look.dim.Width(width).Render(oneLine(r.ResumePath))
	}
	return []string{sh.section("Resume to send", lines)}
}

func (sh *sheet) score(width int) string {
	s := sh.record.Score
	var lines []string
	for _, p := range s.Parts {
		points := fmt.Sprintf("%d/%d", p.Got, p.Of)
		if p.Unknown {
			points = "–"
		}
		row := fmt.Sprintf("%-10s%-7s", p.Name, points)
		lines = append(lines, lipgloss.JoinHorizontal(lipgloss.Top, row, sh.look.dim.Width(max(1, width-lipgloss.Width(row))).Render(oneLine(p.Why))))
	}
	for _, l := range s.Lines() {
		lines = append(lines, lipgloss.NewStyle().Width(width).Render(oneLine(l)))
	}
	return strings.Join(lines, "\n")
}

func (sh *sheet) facts(width int) string {
	x := sh.record.Job
	var out []string
	for _, f := range [][2]string{{"Posted", x.PostedOn}, {"Deadline", x.Deadline}, {"Checked", x.CheckedOn}, {"Applied", x.AppliedOn}} {
		if f[1] != "" {
			out = append(out, sh.look.dim.Render(fmt.Sprintf("%-10s", f[0]))+when.InWords(f[1]))
		}
	}
	for _, l := range sh.record.Links {
		l = oneLine(l)
		out = append(out, sh.look.link.Hyperlink(l).Render(short(l, width)))
	}
	if len(out) == 0 {
		return sh.look.dim.Render("No link")
	}
	return strings.Join(out, "\n")
}

var spelled = strings.NewReplacer("cant_apply", "can't apply", "_", " ")

func (sh *sheet) history(width int) string {
	var out []string
	for _, e := range sh.record.History {
		day := fmt.Sprintf("%-*s", dayColumn, when.InWords(e.Day()))
		text := oneLine(e.What + "  " + spelled.Replace(e.Detail))
		out = append(out, sh.look.dim.Render(day)+"  "+short(text, width-dayColumn-margin))
	}
	return strings.Join(out, "\n")
}
