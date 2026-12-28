package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/posting"
	"github.com/DalyChouikh/jobproof/internal/reading"
	"github.com/DalyChouikh/jobproof/internal/store"
	"github.com/DalyChouikh/jobproof/internal/verdict"
)

// About 3,500 tokens. Longer ads mostly repeat themselves, and the agent pays
// for every token.
const longestTextForAgent = 14000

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
	for key, value := range map[string]string{"resume_why": o.ResumeWhy, "posted_on": p.PostedOn, "deadline": p.Deadline} {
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
	if needsReading(o) {
		out["verdict_is"] = "quick check only; do next_step for the real one"
		out["next_step"] = nextStep(o)
		return out
	}
	out["rows"] = o.Verdict.Rows
	if len(o.Verdict.Notes) > 0 {
		out["ask_employer"] = o.Verdict.Notes
	}
	return out
}

func needsReading(o *check.Outcome) bool {
	return o.Verdict.Quick && o.Posting.Status != posting.Closed && o.Posting.Text != ""
}

func nextStep(o *check.Outcome) map[string]any {
	text := []rune(o.Posting.Text)
	var form bytes.Buffer
	_ = json.Compact(&form, []byte(reading.Form))
	return map[string]any{
		"do":   "Read the text, fill the form with what it says, and send it. Quote exact words. Leave out what the text doesn't say.",
		"send": fmt.Sprintf("jobproof judge %d --reading - --json", o.Job.ID),
		"form": json.RawMessage(form.Bytes()),
		"text": string(text[:min(len(text), longestTextForAgent)]),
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
		fmt.Fprintf(w, "  %s %-13s  %s\n", a.paint(colors[r.Level], marks[r.Level]), r.Check, r.Why)
		if r.Quote != "" && r.Level != verdict.Can {
			fmt.Fprintf(w, "                   %s\n", a.paint(dim, "“"+shorten(r.Quote, 220)+"”"))
		}
	}
	for _, x := range v.Warnings {
		fmt.Fprintf(w, "\n  %s %s\n", a.paint(warning, "!"), x)
	}
	if len(o.AppliedHere) > 0 {
		fmt.Fprintf(w, "\n  %s You already applied to %s: %s\n", a.paint(warning, "!"), p.Company, describeApplied(o.AppliedHere[0]))
	}
	if len(v.Notes) > 0 {
		fmt.Fprint(w, "\nThe job doesn't say everything. You could ask:\n")
		for _, n := range v.Notes {
			fmt.Fprintf(w, "  - %s\n", n.Question)
		}
	}
	if o.ResumeWhy != "" && v.Verdict != verdict.Cant {
		fmt.Fprintf(w, "\nResume: %s, because %s.\n", o.Resume, o.ResumeWhy)
	}
	if needsReading(o) {
		fmt.Fprintf(w, "\n%s\n", a.paint(dim, "Quick check without AI: I can miss details in long sentences. For the full check, ask your agent to check this link."))
	}
	verb := "Updated"
	if o.New {
		verb = "Saved as"
	}
	fmt.Fprintf(w, "%s\n", a.paint(dim, fmt.Sprintf("%s job %d (%s).", verb, o.Job.ID, strings.ToLower(o.Job.Status))))
}

func describeApplied(j *store.Job) string {
	s := fmt.Sprintf("%s (job %d, %s", j.Title, j.ID, strings.ToLower(j.Status))
	if j.AppliedOn != "" {
		s += ", applied " + j.AppliedOn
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
