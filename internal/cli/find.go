package cli

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/order"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/search"
	"github.com/DalyChouikh/jobproof/internal/verdict"
)

const shownAtFirst = 30

func (a *App) find(args []string) error {
	fs := flag.NewFlagSet("find", flag.ContinueOnError)
	level, most, sorted := fs.String("verdict", "", ""), fs.Int("max", shownAtFirst, ""), fs.String("order", "", "")
	if rest, err := parse(fs, args); err != nil {
		return err
	} else if len(rest) > 0 {
		return usageError{errors.New("find looks for what your profile says. To change that: jobproof setup --redo areas")}
	}
	wanted, err := levelOf(*level)
	if err != nil {
		return err
	}
	by, err := order.Of(cmp.Or(*sorted, string(order.Best)))
	if err != nil {
		return usageError{err}
	}
	dir, err := profile.Dir()
	if err != nil {
		return err
	}
	s, err := search.New(dir, a.Reader, a.Now)
	if errors.Is(err, profile.ErrNone) {
		return errors.New("I don't know what you look for yet. Run: jobproof setup")
	} else if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if !a.json {
		fmt.Fprintf(a.Err, "Looking for: %s…\n", s.Wish())
	}
	found, err := s.Run(ctx, func([]search.Report) {})
	if err != nil {
		return err
	}
	if *sorted != "" {
		found.Sort(by)
	}
	var jobs []check.Assessment
	for _, x := range found.Jobs {
		if wanted == "" || x.Verdict.Verdict == wanted {
			jobs = append(jobs, x)
		}
	}
	left := max(0, len(jobs)-max(0, *most))
	jobs = jobs[:len(jobs)-left]
	if a.json {
		return a.write(foundData(found, jobs, left))
	}
	a.printFound(found, jobs, left)
	return nil
}

func levelOf(name string) (verdict.Level, error) {
	l := verdict.Level(strings.ReplaceAll(strings.ToLower(name), "-", "_"))
	if name != "" && l.Label() == "" {
		return "", usageError{errors.New("--verdict is can_apply, ask_first or cant_apply")}
	}
	return l, nil
}

func foundData(r *search.Result, jobs []check.Assessment, left int) map[string]any {
	list := make([]map[string]any, 0, len(jobs))
	for _, x := range jobs {
		p, open := x.Posting, []verdict.Row{}
		for _, row := range x.Verdict.Rows {
			if row.Level != verdict.Can {
				open = append(open, row)
			}
		}
		job := map[string]any{
			"url": p.URL, "source": p.Source, "title": p.Title, "company": p.Company, "location": p.Location, "posted_on": p.PostedOn, "deadline": p.Deadline,
			"verdict": x.Verdict.Verdict, "score": x.Score.Total, "open_points": open,
		}
		if len(x.Verdict.Warnings) > 0 {
			job["warnings"] = x.Verdict.Warnings
		}
		list = append(list, job)
	}
	count := map[verdict.Level]int{verdict.Can: 0, verdict.Ask: 0, verdict.Cant: 0}
	for _, x := range r.Jobs {
		count[x.Verdict.Verdict]++
	}
	sites := make([]map[string]any, 0, len(r.Reports))
	for _, s := range r.Reports {
		site := map[string]any{"name": s.Name, "jobs": s.Jobs}
		if s.Home != "" {
			site["url"] = s.Home
		}
		if missing := s.Missing(); missing != "" {
			site["problem"] = missing
		}
		sites = append(sites, site)
	}
	return map[string]any{"jobs": list, "more": left, "count": count, "order": r.Order, "already_in_list": r.Known, "sites": sites, "found_at": r.At}
}

func (a *App) printFound(r *search.Result, jobs []check.Assessment, left int) {
	for _, x := range jobs {
		p, level := x.Posting, x.Verdict.Verdict
		about := shorten(p.Title, 52) + " · " + shorten(p.Company, 26)
		if age := r.Age(p, a.Now()); age != "" {
			about += " · " + age
		}
		fmt.Fprintf(a.Out, "%3d  %s  %s\n     %s\n", x.Score.Total, a.paint(colors[level], fmt.Sprintf("%-11s", level.Label())), about, a.paint(dim, p.URL))
	}
	if len(jobs) == 0 {
		fmt.Fprintln(a.Out, "Nothing new fits you right now.")
	}
	if left > 0 {
		fmt.Fprintf(a.Out, "%d more: jobproof find --max %d\n", left, len(jobs)+left)
	}
	for _, s := range r.Reports {
		if missing := s.Missing(); missing != "" {
			fmt.Fprintf(a.Out, "%s: %s\n", s.Name, missing)
		}
	}
	if len(jobs) > 0 {
		fmt.Fprintln(a.Out, a.paint(dim, "Check one in detail and keep it: jobproof check <link>"))
	}
}
