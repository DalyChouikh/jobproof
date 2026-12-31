package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/search"
	"github.com/DalyChouikh/jobproof/internal/source"
)

func loadSources() (*search.Sources, error) {
	dir, err := profile.Dir()
	if err != nil {
		return nil, err
	}
	return search.LoadSources(dir)
}

func (a *App) sources(args []string) error {
	fs := flag.NewFlagSet("sources", flag.ContinueOnError)
	as := fs.String("as", "", "")
	rest, err := parse(fs, args)
	if err != nil {
		return err
	}
	kind := source.Kind(*as)
	if kind != "" && kind != source.JobBoard && kind != source.OneCompany {
		return usageError{errors.New("--as is board or company")}
	}
	s, err := loadSources()
	if err != nil {
		return err
	}
	if len(rest) == 0 {
		return a.listSources(s)
	}
	do, what := rest[0], strings.Join(rest[1:], " ")
	if what == "" {
		return usageError{errors.New("tell me which one, or run \"jobproof help sources\"")}
	}
	switch do {
	case "add":
		return a.addSource(s, what, kind)
	case "on", "off":
		err = s.Switch(what, do == "on")
	case "remove":
		err = s.Remove(what)
	case "never":
		err = s.DontAsk(what)
	default:
		return usageError{fmt.Errorf("I don't know %q. Run \"jobproof help sources\"", do)}
	}
	if err != nil {
		return err
	}
	return a.listSources(s)
}

func (a *App) listSources(s *search.Sources) error {
	if a.json {
		list := []map[string]any{}
		for _, p := range s.Places() {
			list = append(list, map[string]any{"name": p.Name, "url": p.Link, "about": p.About, "yours": p.Own, "on": p.On})
		}
		return a.write(map[string]any{"sources": list, "never_ask": append([]string{}, s.NeverAsk...)})
	}
	for _, p := range s.Places() {
		box := "[ ]"
		if p.On {
			box = "[✓]"
		}
		fmt.Fprintf(a.Out, "%s %-24s  %s\n", box, p.Name, a.paint(dim, p.About))
	}
	fmt.Fprintln(a.Out, a.paint(dim, "Add your own: jobproof sources add <link>"))
	return nil
}

// addSource saves a site only when the user said what it is. Before that, it shows what
// a search there finds.
func (a *App) addSource(s *search.Sources, link string, kind source.Kind) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	a.showProgress("Finding out how to look for jobs there…")
	t, err := a.Reader.Try(ctx, link)
	a.showProgress("")
	if err != nil {
		return err
	}
	name := t.Site.Name
	if kind != "" {
		if name, err = s.Add(t.Site.As(kind)); err != nil {
			return err
		}
	}
	if a.json {
		read := []map[string]any{}
		for _, p := range t.Read {
			read = append(read, map[string]any{"title": p.Title, "company": p.Company, "location": p.Location, "url": p.URL})
		}
		return a.write(map[string]any{"name": name, "url": t.Site.Link, "looks_like": t.Site.Kind, "jobs": t.Jobs, "read": read, "caution": t.Caution(), "saved": kind != ""})
	}
	fmt.Fprintln(a.Out, t)
	for _, p := range t.Read {
		fmt.Fprintf(a.Out, "  · %s\n", joinFilled(p.Title, p.Company, p.Location))
	}
	if kind != "" {
		fmt.Fprintf(a.Out, "Added. I look for jobs on %s from now on.\n", name)
		return nil
	}
	if c := t.Caution(); c != "" {
		fmt.Fprintln(a.Out, c)
	}
	fmt.Fprintf(a.Out, "It isn't added yet. A job board, or the website of one company?\n  jobproof sources add %s --as board\n  jobproof sources add %[1]s --as company\n", link)
	return nil
}

// newSite returns the site of a job that was checked for the first time, if a search
// could look there too.
func newSite(o *check.Outcome) string {
	s, err := loadSources()
	if err != nil || !o.New {
		return ""
	}
	return s.NewSite(o.Posting.URL)
}
