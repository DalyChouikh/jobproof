package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"

	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/reading"
	"github.com/DalyChouikh/jobproof/internal/source"
	"github.com/DalyChouikh/jobproof/internal/store"
)

func (a *App) checker() (*check.Checker, error) {
	dir, err := profile.Dir()
	if err != nil {
		return nil, err
	}
	return check.New(dir, a.Reader, a.Now)
}

func (a *App) check(args []string) error {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	text, title := fs.String("text", "", ""), fs.String("title", "", "")
	company, location := fs.String("company", "", ""), fs.String("location", "", "")
	open := fs.Bool("open", false, "")
	choose := aiFlags(fs)
	rest, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(rest) > 1 {
		return usageError{errors.New("check one link at a time")}
	}
	if len(rest) == 0 && *text == "" {
		return usageError{errors.New("which job? Try: jobproof check <link>")}
	}
	c, err := a.checker()
	if err != nil {
		return err
	}
	by, err := choose(a.Agents, c.PreferredAI())
	if err != nil {
		return err
	}
	link := ""
	if len(rest) == 1 {
		link = rest[0]
	}
	var o *check.Outcome
	if *text == "" {
		o, err = a.checkLink(c, link)
	} else {
		var ad []byte
		if ad, err = a.input(*text); err != nil {
			return err
		}
		o, err = c.Text(check.Pasted{Link: link, Text: string(ad), Title: *title, Company: *company, Location: *location, SeenOpen: *open})
	}
	if err != nil {
		return err
	}
	if by != nil && o.NeedsReading() {
		return a.readOrKeepQuick(c, by, o)
	}
	return a.report(o)
}

const flagWithoutValue = "true"

// aiFlags return no AI when the user asked for none.
func aiFlags(fs *flag.FlagSet) func([]check.Agent, profile.AI) (*check.AI, error) {
	id, model := "", fs.String("model", "", "")
	fs.BoolFunc("ai", "", func(s string) error { id = s; return nil })
	return func(agents []check.Agent, saved profile.AI) (*check.AI, error) {
		switch id {
		case "":
			if *model != "" {
				return nil, usageError{errors.New("--model goes with --ai")}
			}
			return nil, nil
		case flagWithoutValue:
			id = saved.Use
		}
		by, err := check.Choose(agents, id, saved.Models)
		if err != nil || *model == "" {
			return by, err
		}
		if len(by.Models()) == 0 {
			return nil, fmt.Errorf("choose the model of %s inside the program itself", by.Name())
		}
		by.Model = check.ModelNamed(by.Agent, *model)
		return by, nil
	}
}

func (a *App) readOrKeepQuick(c *check.Checker, by *check.AI, quick *check.Outcome) error {
	a.showProgress(by.Label() + " is reading the job…")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	full, err := c.Read(ctx, quick.Job.ID, by)
	a.showProgress("")
	if err != nil && ctx.Err() != nil {
		err = errors.New("stopped")
	}
	if err == nil {
		full.New = quick.New
		return a.report(full)
	}
	if !a.json {
		a.print(quick)
	}
	return fmt.Errorf("%w. The quick check is saved as job %d", err, quick.Job.ID)
}

func (a *App) showProgress(s string) {
	if a.Color {
		fmt.Fprintf(a.Err, "\r\x1b[K%s", a.paint(dim, s))
	}
}

func (a *App) checkLink(c *check.Checker, link string) (*check.Outcome, error) {
	a.showProgress("Opening the job…")
	o, err := c.Link(context.Background(), link)
	a.showProgress("")
	var unreadable *check.UnreadableError
	if errors.As(err, &unreadable) {
		return nil, fmt.Errorf("%w. Copy its text into a file and run: jobproof check %s --text <file> --title \"…\" --company \"…\" --location \"…\"", err, unreadable.URL)
	}
	if errors.Is(err, source.ErrNeverOpened) {
		return nil, fmt.Errorf("%w. Copy the text of the job and use --text", err)
	}
	return o, err
}

func (a *App) judge(args []string) error {
	fs := flag.NewFlagSet("judge", flag.ContinueOnError)
	from, by := fs.String("reading", "-", ""), fs.String("by", anAgent, "")
	rest, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(rest) != 1 {
		return usageError{errors.New("which job? Try: jobproof judge 12 --reading reading.json")}
	}
	id, err := store.ID(rest[0])
	if err != nil {
		return err
	}
	b, err := a.input(*from)
	if err != nil {
		return err
	}
	ai, err := reading.Parse(b)
	if err != nil {
		return err
	}
	c, err := a.checker()
	if err != nil {
		return err
	}
	o, err := c.Judge(id, ai, *by)
	if err != nil {
		return err
	}
	return a.report(o)
}

func (a *App) report(o *check.Outcome) error {
	site := newSite(o)
	if a.json {
		data := outcomeData(o)
		if site != "" {
			data["new_source"] = map[string]string{"site": site, "try": fmt.Sprintf("jobproof sources add %q --json", o.Posting.URL)}
		}
		return a.write(data)
	}
	a.print(o)
	if site != "" {
		fmt.Fprintf(a.Out, "%s\n", a.paint(dim, "I don't look for jobs on "+site+" yet. To try it: jobproof sources add "+o.Posting.URL))
	}
	return nil
}
