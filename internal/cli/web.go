package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
)

// Page serves jobproof to a browser until nobody needs it any more. It tells the link that
// opens it, and opens a window too when it may.
type Page func(ctx context.Context, window bool, tell func(link string)) error

func (a *App) web(args []string) error {
	fs := flag.NewFlagSet("web", flag.ContinueOnError)
	onlyLink := fs.Bool("link", false, "")
	if rest, err := parse(fs, args); err != nil {
		return err
	} else if len(rest) > 0 || a.json {
		return usageError{errors.New("web opens a window for a person: it takes only --link, and has no --json")}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	return a.Page(ctx, !*onlyLink, func(link string) {
		if *onlyLink {
			fmt.Fprintf(a.Out, "Open this link in your browser, in the next 10 minutes:\n\n  %s\n\n", link)
		} else {
			fmt.Fprintf(a.Out, "jobproof opens in a window of its own. If you don't see it, open this link:\n\n  %s\n\n", link)
		}
		fmt.Fprintln(a.Out, a.paint(dim, "It stops by itself after you close the window. To stop it now, press ctrl+c."))
	})
}
