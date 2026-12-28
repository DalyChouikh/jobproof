package cli

import (
	"errors"
	"flag"
	"fmt"
	"strconv"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/store"
	"github.com/DalyChouikh/jobproof/internal/verdict"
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
	lowest := fs.Int("min", 0, "")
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
	if *level != "" {
		f.Verdict = strings.ReplaceAll(strings.ToLower(*level), "-", "_")
		if verdict.Level(f.Verdict).Label() == "" {
			return usageError{errors.New("--verdict is can_apply, ask_first or cant_apply")}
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

func listData(jobs []*store.Job) []map[string]any {
	out := make([]map[string]any, 0, len(jobs))
	for _, j := range jobs {
		out = append(out, map[string]any{
			"job": j.ID, "score": j.Score, "verdict": j.Verdict, "status": j.Status,
			"title": j.Title, "company": j.Company, "location": j.Location, "deadline": j.Deadline, "url": j.URL,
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
	fmt.Fprintf(a.Out, "%s\n", a.paint(dim, fmt.Sprintf("%d jobs. Details: jobproof show <number>", len(jobs))))
}

type jobDetail struct {
	job      *store.Job
	links    []string
	history  []store.Event
	assessed check.Assessment
	checked  bool
}

func (a *App) show(args []string) error {
	if len(args) != 1 {
		return usageError{errors.New("which job? Try: jobproof show 12")}
	}
	id, err := store.ID(args[0])
	if err != nil {
		return err
	}
	d, err := a.detail(id)
	if err != nil {
		return err
	}
	if a.json {
		return a.write(d.data())
	}
	a.printDetail(d)
	return nil
}

func (a *App) detail(id int64) (*jobDetail, error) {
	st, err := a.tracker()
	if err != nil {
		return nil, err
	}
	defer st.Close()
	var d jobDetail
	if d.job, err = st.Get(id); err != nil {
		return nil, err
	}
	if d.history, err = st.History(id); err != nil {
		return nil, err
	}
	if d.links, err = st.Links(id); err != nil {
		return nil, err
	}
	d.assessed, d.checked = check.Stored(d.job)
	return &d, nil
}

func (d *jobDetail) data() map[string]any {
	j := d.job
	out := map[string]any{
		"job": j.ID, "title": j.Title, "company": j.Company, "location": j.Location, "status": j.Status,
		"applied_on": j.AppliedOn, "links": d.links, "notes": j.Notes, "posted_on": j.PostedOn,
		"deadline": j.Deadline, "checked_on": j.CheckedOn, "history": d.history,
	}
	if d.checked {
		v := d.assessed.Verdict
		out["verdict"], out["rows"], out["ask_employer"], out["quick"] = v.Verdict, v.Rows, v.Notes, v.Quick
		out["score"], out["resume"] = d.assessed.Score, d.assessed.Resume
	}
	return out
}

func (a *App) printDetail(d *jobDetail) {
	if d.checked {
		a.print(&check.Outcome{Assessment: d.assessed, Job: d.job})
	} else {
		head := d.job.Title + " · " + d.job.Company
		if d.job.Location != "" {
			head += " · " + d.job.Location
		}
		fmt.Fprintf(a.Out, "\n%s\n%s, not checked by jobproof yet\n", head, d.job.Status)
	}
	for _, l := range d.links {
		fmt.Fprintf(a.Out, "\n%s", l)
	}
	if d.job.Notes != "" {
		fmt.Fprintf(a.Out, "\n\nNotes:\n%s", d.job.Notes)
	}
	fmt.Fprint(a.Out, "\n\nHistory:\n")
	for _, e := range d.history {
		fmt.Fprintf(a.Out, "  %s  %s  %s\n", e.At[:min(len(e.At), len("2006-01-02"))], e.What, strings.ReplaceAll(e.Detail, "_", " "))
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
