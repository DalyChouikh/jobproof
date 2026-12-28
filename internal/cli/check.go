package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"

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
	link := ""
	if len(rest) == 1 {
		link = rest[0]
	}
	if *text == "" {
		return a.checkLink(c, link)
	}
	ad, err := a.input(*text)
	if err != nil {
		return err
	}
	o, err := c.Text(check.Pasted{Link: link, Text: string(ad), Title: *title, Company: *company, Location: *location, SeenOpen: *open})
	if err != nil {
		return err
	}
	return a.report(o)
}

func (a *App) checkLink(c *check.Checker, link string) error {
	if a.Color {
		fmt.Fprintf(a.Err, "%s\r", a.paint(dim, "Opening the job…"))
	}
	o, err := c.Link(context.Background(), link)
	if a.Color {
		fmt.Fprint(a.Err, "\x1b[K")
	}
	var unreadable *check.UnreadableError
	if errors.As(err, &unreadable) {
		return fmt.Errorf("%w. Copy its text into a file and run: jobproof check %s --text <file> --title \"…\" --company \"…\" --location \"…\"", err, unreadable.URL)
	}
	if errors.Is(err, source.ErrNeverOpened) {
		return fmt.Errorf("%w. Copy the text of the job and use --text", err)
	}
	if err != nil {
		return err
	}
	return a.report(o)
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
	if a.json {
		return a.write(outcomeData(o))
	}
	a.print(o)
	return nil
}
