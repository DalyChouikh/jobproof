package cli

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/application"
	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/resume"
	"github.com/DalyChouikh/jobproof/internal/when"
	"github.com/DalyChouikh/jobproof/internal/writing"
)

const doWithATop = "Write a headline and a summary for this job from these facts and rules, show them to the user, and send them when the user agrees. The rest of the resume stays in the user's own words."

const readAgain = "jobproof setup --read-again"

func (a *App) resume(args []string) error {
	fs := flag.NewFlagSet("resume", flag.ContinueOnError)
	saveContact, chooseAI := contactFlags(fs), aiFlags(fs)
	var use, skills, truths list
	for name, value := range map[string]*list{"use": &use, "skill": &skills, "true": &truths} {
		fs.Var(value, name, "")
	}
	headline, summary := fs.String("headline", "", ""), fs.String("summary", "", "")
	pages := fs.Int("pages", 0, "")
	makeIt, replace := fs.Bool("make", false, ""), fs.Bool("replace", false, "")
	remove, sure := fs.Bool("remove", false, ""), fs.Bool("yes", false, "")
	rest, err := parse(fs, args)
	if err != nil {
		return err
	}
	if *pages < 0 || *pages > resume.MostPages {
		return usageError{fmt.Errorf("a resume has one page or two, not %d", *pages)}
	}
	d, c, err := a.openCase(rest, "resume 12")
	if err != nil {
		return err
	}
	if *remove {
		if err := d.RemoveResume(c, *sure); err != nil {
			return changedByUser(err, "--yes")
		}
		return a.removed()
	}
	if err := saveContact(d, c); err != nil {
		return err
	}
	by, err := chooseAI(a.Agents, c.Profile.AI)
	if err != nil {
		return err
	}
	choice := c.Choice()
	if len(use) > 0 {
		choice.Entries = use
	}
	if len(skills) > 0 {
		choice.Skills = skills
	}
	if *pages > 0 {
		choice.Pages = *pages
	}
	if *headline != "" || *summary != "" {
		choice.Headline, choice.Summary = cmp.Or(*headline, choice.Headline), cmp.Or(*summary, choice.Summary)
		choice.TopBy = ""
	}
	choice.Confirmed = append(choice.Confirmed, truths...)
	if !*makeIt {
		return a.showResume(c, choice)
	}
	if err := contactMissing(c); err != nil {
		return err
	}
	if own := c.OwnResume; own != nil && !*replace {
		theirs := ""
		if own.Changed() {
			theirs = ", and you changed it yourself"
		}
		return fmt.Errorf("you have a resume for this job from %s%s: %s. Add --replace to make a new one in its place", when.InWords(own.Day()), theirs, own.Word)
	}
	var notes []string
	if by != nil {
		if choice, notes, err = a.draftTop(c, choice, by); err != nil {
			return err
		}
	}
	made, err := d.Resume(context.Background(), c, choice, *replace)
	if u := (&application.Unproven{}); errors.As(err, &u) {
		return fmt.Errorf("%w If the user says that it's true, add --true \"…\" with these words", err)
	}
	if err != nil {
		return err
	}
	made.Notes = append(made.Notes, notes...)
	if a.json {
		return a.write(map[string]any{"job": c.Job.ID, "files": made, "used": choice, "tips": writing.UserTips(writing.Summary)})
	}
	a.printFiles(made)
	own := "Every line is your own."
	if choice.TopBy != "" {
		own = "Every other line is your own."
		fmt.Fprintf(a.Out, "\n%s wrote this from your facts. Read it before you send it:\n  %s\n  %s\n\n", choice.TopBy, choice.Headline, choice.Summary)
	}
	fmt.Fprintln(a.Out, own+" Change the Word file as you like.")
	return nil
}

// draftTop takes the headline and the summary of an AI only when nothing in them is in
// doubt, because nobody is there to ask.
func (a *App) draftTop(c *application.Case, choice resume.Choice, by *check.AI) (resume.Choice, []string, error) {
	p, err := a.draftBy(c, c.Top(choice), by)
	if err != nil {
		return choice, nil, err
	}
	found, err := c.Check(p)
	if err != nil {
		return choice, nil, err
	}
	if wrong := writing.Fixes(found); len(wrong) > 0 {
		return choice, []string{fmt.Sprintf("%s wrote a headline and a summary, and I didn't use them, because %s", p.By, &application.Unproven{Found: wrong})}, nil
	}
	return p.WithTop(choice), nil, nil
}

func resumeData(c *application.Case) map[string]any {
	n := c.Need
	out := map[string]any{"new_one_helps": n.Needed && c.OwnResume == nil, "why": n.Why}
	if n.Send != "" {
		out["send"], out["path"] = n.Send, c.ResumePath
	}
	if len(n.Absent) > 0 {
		out["leaves_out"] = n.Absent
	}
	if c.Profile.Outdated() {
		out["read_again"] = readAgain + " --json"
	}
	if m := c.OwnResume; m != nil {
		out["made_for_this_job"] = map[string]any{"file": m.Name(), "path": m.Word, "on": m.Day(), "changed_by_user": m.Changed()}
	}
	return out
}

func (a *App) showResume(c *application.Case, choice resume.Choice) error {
	if a.json {
		entries := []map[string]any{}
		for _, p := range c.Proofs() {
			entries = append(entries, map[string]any{"name": p.Name(), "kind": p.Kind, "dates": p.Dates(), "shows": append([]string{}, p.Skills...)})
		}
		out := map[string]any{"job": c.Job.ID, "resume": resumeData(c), "entries": entries, "suggested": choice, "make": fmt.Sprintf("jobproof resume %d --make --json", c.Job.ID)}
		if len(choice.Entries) > 0 {
			b, err := c.Brief(c.Top(choice))
			if err != nil {
				return err
			}
			out["headline_and_summary"] = map[string]any{
				"do": doWithATop, "facts": b.Facts, "rules": b.Rules(), "ad": b.Ad(),
				"send": fmt.Sprintf("jobproof resume %d --make --headline \"…\" --summary \"…\" --json", c.Job.ID),
			}
		}
		return a.write(out)
	}
	fmt.Fprintf(a.Out, "\n%s\n", c.Need.Why)
	if c.Profile.Outdated() {
		fmt.Fprintf(a.Out, "I can find more in your resume files than before. First run: %s\n", readAgain)
	}
	if !c.Need.Needed {
		fmt.Fprintf(a.Out, "Send this one: %s\n", c.ResumePath)
	}
	if m := c.OwnResume; m != nil {
		fmt.Fprintf(a.Out, "\nYou have one for this job from %s: %s\nTo delete it: jobproof resume %d --remove\n", when.InWords(m.Day()), m.Word, c.Job.ID)
	}
	from := ""
	if c.Need.Send != "" {
		from = ", in the order of " + c.Need.Send
	}
	fmt.Fprintf(a.Out, "\nA resume for this job would have%s:\n", from)
	for _, line := range []string{choice.Headline, choice.Summary} {
		if line != "" {
			fmt.Fprintf(a.Out, "  · %s\n", shorten(line, 160))
		}
	}
	for _, name := range choice.Entries {
		fmt.Fprintf(a.Out, "  · %s\n", name)
	}
	fmt.Fprintf(a.Out, "  · Skills: %s\n\nTo make it: jobproof resume %d --make\n%s\n", strings.Join(choice.Skills, ", "), c.Job.ID,
		a.paint(dim, "With --ai, your own AI writes the headline and the summary for this job. Your own choice: --use \"<name>\" for each entry and --skill <skill> for each skill."))
	return nil
}
