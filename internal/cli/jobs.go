package cli

import (
	"errors"
	"flag"
	"fmt"
	"strconv"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/order"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/store"
	"github.com/DalyChouikh/jobproof/internal/verdict"
	"github.com/DalyChouikh/jobproof/internal/when"
)

func (a *App) tracker() (*store.Store, error) {
	dir, err := profile.Dir()
	if err != nil {
		return nil, err
	}
	return store.Open(dir, a.Now)
}

func (a *App) list(args []string) error {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	status, level, search := fs.String("status", "", ""), fs.String("verdict", "", ""), fs.String("search", "", "")
	lowest, sorted := fs.Int("min", 0, ""), fs.String("order", "", "")
	rest, err := parse(fs, args)
	if err != nil {
		return err
	}
	f := store.Filter{Search: strings.TrimSpace(*search + " " + strings.Join(rest, " ")), MinScore: *lowest}
	if *status != "" {
		if f.Status, err = store.Status(*status); err != nil {
			return usageError{err}
		}
	}
	wanted, err := levelOf(*level)
	if err != nil {
		return err
	}
	f.Verdict = string(wanted)
	rules, err := a.rules()
	if err != nil {
		return err
	}
	by := check.OrderOf(rules)
	if *sorted != "" {
		if by, err = order.Of(*sorted); err != nil {
			return usageError{err}
		}
	}
	st, err := a.tracker()
	if err != nil {
		return err
	}
	defer st.Close()
	jobs, err := st.List(f)
	if err != nil {
		return err
	}
	check.SortJobs(jobs, by, rules.Since(a.Now()))
	if a.json {
		return a.write(listData(jobs))
	}
	switch {
	case len(jobs) > 0:
		a.printList(jobs)
	case f == store.Filter{}:
		fmt.Fprintln(a.Out, "No jobs yet. Try: jobproof check <link>")
	default:
		fmt.Fprintln(a.Out, "No job fits.")
	}
	return nil
}

func (a *App) rules() (profile.Rules, error) {
	dir, err := profile.Dir()
	if err != nil {
		return profile.Rules{}, err
	}
	p, err := profile.Load(dir)
	if err != nil && !errors.Is(err, profile.ErrNone) {
		return profile.Rules{}, err
	}
	return p.Rules, nil
}

func listData(jobs []*store.Job) []map[string]any {
	out := make([]map[string]any, 0, len(jobs))
	for _, j := range jobs {
		out = append(out, map[string]any{
			"job": j.ID, "score": j.Score, "verdict": j.Verdict, "status": j.Status,
			"title": j.Title, "company": j.Company, "location": j.Location, "posted_on": j.PostedOn, "deadline": j.Deadline, "url": j.URL,
		})
	}
	return out
}

func (a *App) printList(jobs []*store.Job) {
	for _, j := range jobs {
		level := verdict.Level(j.Verdict)
		label, points := level.Label(), strconv.Itoa(j.Score)
		if label == "" {
			label = "Not checked"
		}
		if j.Score == 0 && j.Verdict == "" {
			points = "–"
		}
		fmt.Fprintf(a.Out, "%5d  %3s  %s  %-14s  %s · %s\n", j.ID, points, a.paint(colors[level], fmt.Sprintf("%-11s", label)), j.Status, shorten(j.Title, 52), shorten(j.Company, 26))
	}
	count := "1 job"
	if len(jobs) != 1 {
		count = fmt.Sprintf("%d jobs", len(jobs))
	}
	fmt.Fprintf(a.Out, "%s\n", a.paint(dim, count+". Details: jobproof show <number>"))
}

func (a *App) show(args []string) error {
	if len(args) != 1 {
		return usageError{errors.New("which job? Try: jobproof show 12")}
	}
	id, err := store.ID(args[0])
	if err != nil {
		return err
	}
	d, err := a.record(id)
	if err != nil {
		return err
	}
	if a.json {
		return a.write(recordData(d))
	}
	a.printDetail(d)
	return nil
}

func (a *App) record(id int64) (*check.Record, error) {
	st, err := a.tracker()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	return check.ReadRecord(st, id)
}

func recordData(d *check.Record) map[string]any {
	j := d.Job
	out := map[string]any{
		"job": j.ID, "title": j.Title, "company": j.Company, "location": j.Location, "status": j.Status,
		"applied_on": j.AppliedOn, "links": d.Links, "notes": j.Notes, "posted_on": j.PostedOn,
		"deadline": j.Deadline, "checked_on": j.CheckedOn, "history": d.History,
	}
	if d.Checked {
		v := d.Assessment.Verdict
		out["verdict"], out["rows"], out["ask_employer"], out["quick"] = v.Verdict, v.Rows, v.Notes, v.Quick
		if v.Pay != nil {
			out["pay"] = v.Pay
		}
		if len(v.GoodToKnow) > 0 {
			out["good_to_know"] = v.GoodToKnow
		}
		if len(v.Warnings) > 0 {
			out["warnings"] = v.Warnings
		}
		out["score"], out["resume"], out["resume_path"] = d.Assessment.Score, d.Assessment.Resume, d.Assessment.ResumePath
	}
	return out
}

func (a *App) printDetail(d *check.Record) {
	if d.Checked {
		a.print(&check.Outcome{Assessment: d.Assessment, Job: d.Job})
	} else {
		head := d.Job.Title + " · " + d.Job.Company
		if d.Job.Location != "" {
			head += " · " + d.Job.Location
		}
		fmt.Fprintf(a.Out, "\n%s\n%s, not checked by jobproof yet\n", head, d.Job.Status)
	}
	for _, l := range d.Links {
		fmt.Fprintf(a.Out, "\n%s", l)
	}
	if d.Job.Notes != "" {
		fmt.Fprintf(a.Out, "\n\nNotes:\n%s", when.InWords(d.Job.Notes))
	}
	fmt.Fprint(a.Out, "\n\nHistory:\n")
	for _, e := range d.History {
		fmt.Fprintf(a.Out, "  %-11s  %s  %s\n", when.InWords(e.Day()), e.What, strings.ReplaceAll(e.Detail, "_", " "))
	}
}

func (a *App) set(args []string) error {
	fs := flag.NewFlagSet("set", flag.ContinueOnError)
	note, dry := fs.String("note", "", ""), fs.Bool("dry-run", false, "")
	rest, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(rest) < 2 {
		return usageError{errors.New("say which job and which status: jobproof set 12 applied")}
	}
	id, err := store.ID(rest[0])
	if err != nil {
		return err
	}
	status, err := store.Status(strings.Join(rest[1:], " "))
	if err != nil {
		return usageError{err}
	}
	st, err := a.tracker()
	if err != nil {
		return err
	}
	defer st.Close()
	j, err := st.Get(id)
	if err != nil {
		return err
	}
	change := fmt.Sprintf("ob %d, %s at %s: %s → %s", id, j.Title, j.Company, j.Status, status)
	if *note != "" {
		change += ", with the note " + strconv.Quote(*note)
	}
	if !*dry {
		if _, err := st.SetStatus(id, status, *note); err != nil {
			return err
		}
	}
	switch {
	case a.json:
		return a.write(map[string]any{"understood": "J" + change + ".", "saved": !*dry})
	case *dry:
		fmt.Fprintf(a.Out, "Would change j%s.\n", change)
	default:
		fmt.Fprintf(a.Out, "J%s.\n", change)
	}
	return nil
}
