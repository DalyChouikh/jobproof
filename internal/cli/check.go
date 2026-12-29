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
	ai := ""
	fs.BoolFunc("ai", "", func(s string) error { ai = s; return nil })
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
	var by check.Agent
	if ai != "" {
		if by, err = a.agent(c, ai); err != nil {
			return err
		}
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

func (a *App) agent(c *check.Checker, id string) (check.Agent, error) {
	if id == flagWithoutValue {
		return check.Choose(a.Agents, c.PreferredAI())
	}
	return check.Choose(a.Agents, id)
}

func (a *App) readOrKeepQuick(c *check.Checker, by check.Agent, quick *check.Outcome) error {
	a.showProgress(by.Name() + " is reading the job…")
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
	from := fs.String("reading", "-", "")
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
	o, err := c.Judge(id, ai)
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
