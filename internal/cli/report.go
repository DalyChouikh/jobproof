package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/reading"
	"github.com/DalyChouikh/jobproof/internal/store"
	"github.com/DalyChouikh/jobproof/internal/verdict"
	"github.com/DalyChouikh/jobproof/internal/when"
)

const (
	dim     = "2"
	warning = "1;33"
)

var (
	colors = map[verdict.Level]string{verdict.Can: "1;32", verdict.Ask: warning, verdict.Cant: "1;31"}
	marks  = map[verdict.Level]string{verdict.Can: "✓", verdict.Ask: "?", verdict.Cant: "✗"}
)

func outcomeData(o *check.Outcome) map[string]any {
	p := o.Posting
	out := map[string]any{
		"job": o.Job.ID, "new": o.New, "status": o.Job.Status,
		"title": p.Title, "company": p.Company, "location": p.Location, "url": p.URL, "source": p.Source,
		"verdict": o.Verdict.Verdict, "score": o.Score, "resume": o.Resume,
	}
	for key, value := range map[string]string{"resume_why": o.ResumeWhy, "resume_path": o.ResumePath, "posted_on": p.PostedOn, "deadline": p.Deadline} {
		if value != "" {
			out[key] = value
		}
	}
	if len(o.AppliedHere) > 0 {
		var jobs []string
		for _, j := range o.AppliedHere {
			jobs = append(jobs, describeApplied(j))
		}
		out["already_applied_here"] = jobs
	}
	if len(o.Verdict.Warnings) > 0 {
		out["warnings"] = o.Verdict.Warnings
	}
	if len(o.Verdict.Dropped) > 0 {
		out["dropped"] = o.Verdict.Dropped
	}
	if o.NeedsReading() {
		out["verdict_is"] = "quick check only; do next_step for the real one"
		out["next_step"] = nextStep(o)
		return out
	}
	out["rows"] = o.Verdict.Rows
	if o.ReadBy != "" {
		out["read_by"], out["read_on"] = o.ReadBy, o.ReadOn
	}
	if o.Verdict.Pay != nil {
		out["pay"] = o.Verdict.Pay
	}
	if len(o.Verdict.Notes) > 0 {
		out["ask_employer"] = o.Verdict.Notes
	}
	if len(o.Verdict.GoodToKnow) > 0 {
		out["good_to_know"] = o.Verdict.GoodToKnow
	}
	return out
}

func nextStep(o *check.Outcome) map[string]any {
	var form bytes.Buffer
	_ = json.Compact(&form, []byte(reading.Form))
	return map[string]any{
		"do":   "Read the text, fill the form with what it says, and send it. Quote exact words. Leave out what the text doesn't say.",
		"send": fmt.Sprintf("jobproof judge %d --reading - --json", o.Job.ID),
		"form": json.RawMessage(form.Bytes()),
		"text": reading.CutForAI(o.Posting.Text),
	}
}

func (a *App) print(o *check.Outcome) {
	w, p, v := a.Out, o.Posting, o.Verdict
	fmt.Fprintf(w, "\n%s\n", joinFilled(p.Title, p.Company, p.Location))
	fmt.Fprintf(w, "%s   %d/100", a.paint(colors[v.Verdict], strings.ToUpper(v.Verdict.Label())), o.Score.Total)
	if o.Resume != "" && v.Verdict != verdict.Cant {
		fmt.Fprintf(w, "   send: %s", o.Resume)
	}
	fmt.Fprint(w, "\n\n")
	for _, r := range v.Rows {
		fmt.Fprintf(w, "  %s %-13s  %s\n", a.paint(colors[r.Level], marks[r.Level]), r.Check, when.InWords(r.Why))
		if r.Quote != "" && r.Level != verdict.Can {
			fmt.Fprintf(w, "                   %s\n", a.paint(dim, "“"+shorten(r.Quote, 220)+"”"))
		}
	}
	if v.Pay != nil {
		fmt.Fprintf(w, "  · %-13s  %s\n", "Pay", v.Pay)
		if v.Pay.Quote != "" {
			fmt.Fprintf(w, "                   %s\n", a.paint(dim, "“"+shorten(v.Pay.Quote, 220)+"”"))
		}
	}
	for _, x := range v.Warnings {
		fmt.Fprintf(w, "\n  %s %s\n", a.paint(warning, "!"), x)
	}
	if len(o.AppliedHere) > 0 {
		fmt.Fprintf(w, "\n  %s You already applied to %s: %s\n", a.paint(warning, "!"), p.Company, describeApplied(o.AppliedHere[0]))
	}
	if len(v.Dropped) > 0 {
		fmt.Fprint(w, "\nThe AI also said this, but the ad doesn't prove it, so it doesn't count:\n")
		for _, d := range v.Dropped {
			fmt.Fprintf(w, "  - %s: %s\n", d.What, d.Why)
		}
	}
	if len(v.GoodToKnow) > 0 {
		fmt.Fprint(w, "\nGood to know:\n")
		for _, x := range v.GoodToKnow {
			fmt.Fprintf(w, "  %-17s  %s\n", x.About, x.Says)
			fmt.Fprintf(w, "                     %s\n", a.paint(dim, "“"+shorten(x.Quote, 220)+"”"))
		}
	}
	if len(v.Notes) > 0 {
		fmt.Fprint(w, "\nThe job doesn't say everything. You could ask:\n")
		for _, n := range v.Notes {
			fmt.Fprintf(w, "  - %s\n", n.Question)
		}
	}
	fmt.Fprint(w, "\nScore:\n")
	for _, p := range o.Score.Parts {
		points := fmt.Sprintf("%d/%d", p.Got, p.Of)
		if p.Unknown {
			points = "–"
		}
		fmt.Fprintf(w, "  %-9s %-6s %s\n", p.Name, points, p.Why)
	}
	for _, l := range o.Score.Lines() {
		fmt.Fprintf(w, "  %s\n", l)
	}
	if o.ResumeWhy != "" && v.Verdict != verdict.Cant {
		fmt.Fprintf(w, "\nResume: %s, because %s.\n", o.Resume, o.ResumeWhy)
	}
	if o.ResumePath != "" && v.Verdict != verdict.Cant {
		fmt.Fprintf(w, "The file: %s\n", o.ResumePath)
	}
	if how := o.How(); how != "" {
		if o.NeedsReading() {
			how += " For the full check, add --ai or ask your agent to check this link."
		}
		fmt.Fprintf(w, "\n%s\n", a.paint(dim, how))
	}
	verb := "Updated"
	if o.New {
		verb = "Saved as"
	}
	last := fmt.Sprintf("%s job %d (%s).", verb, o.Job.ID, strings.ToLower(o.Job.Status))
	if v.Verdict != verdict.Cant {
		last += fmt.Sprintf(" For its resume, letter and emails: jobproof write %d", o.Job.ID)
	}
	fmt.Fprintf(w, "%s\n", a.paint(dim, last))
}

func describeApplied(j *store.Job) string {
	s := fmt.Sprintf("%s (job %d, %s", j.Title, j.ID, strings.ToLower(j.Status))
	if j.AppliedOn != "" {
		s += ", applied " + when.InWords(j.AppliedOn)
	}
	return s + ")"
}

func (a *App) paint(code, s string) string {
	if !a.Color {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

func joinFilled(parts ...string) string {
	var filled []string
	for _, p := range parts {
		if p != "" {
			filled = append(filled, p)
		}
	}
	return strings.Join(filled, " · ")
}

func shorten(s string, longest int) string {
	r := []rune(strings.Join(strings.Fields(s), " "))
	if len(r) <= longest {
		return string(r)
	}
	return string(r[:longest]) + "…"
}
