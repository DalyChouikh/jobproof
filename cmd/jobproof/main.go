// Command jobproof tells you if you can really apply to a job, and proves it.
package main

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"runtime/debug"
	"strings"
	"time"

	"github.com/atotto/clipboard"
	"github.com/charmbracelet/x/term"

	"github.com/DalyChouikh/jobproof/internal/agent"
	"github.com/DalyChouikh/jobproof/internal/application"
	"github.com/DalyChouikh/jobproof/internal/browser"
	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/cli"
	"github.com/DalyChouikh/jobproof/internal/source"
	"github.com/DalyChouikh/jobproof/internal/tui"
	"github.com/DalyChouikh/jobproof/internal/web"
)

// version is set by the release build.
var version = "dev"

func main() {
	if info, ok := debug.ReadBuildInfo(); ok && version == "dev" && regexp.MustCompile(`^v\d+\.\d+\.\d+$`).MatchString(info.Main.Version) {
		version = strings.TrimPrefix(info.Main.Version, "v") // go install
	}
	files, spare, err := application.Folders()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	app := &cli.App{In: os.Stdin, Out: os.Stdout, Err: os.Stderr, Color: color(), Version: version, Now: time.Now, Reader: source.New(version), Agents: agents(), Files: files, Spare: spare}
	if b := browser.Find(); b != nil {
		app.Reader.Browser, app.Printer = b, b
	}
	app.Page = func(ctx context.Context, window bool, tell func(link string)) error {
		desk, err := app.Desk()
		if err != nil {
			return err
		}
		env := web.Env{Dir: desk.Dir, Version: version, Now: app.Now, Reader: app.Reader, Desk: desk, Show: browser.Show}
		if window {
			env.Window = browser.Window
		}
		return web.Run(ctx, env, tell)
	}
	if interactive() {
		app.Screen = func() error {
			desk, err := app.Desk()
			if err != nil {
				return err
			}
			return tui.Run(tui.Env{Dir: desk.Dir, Now: app.Now, Reader: app.Reader, Show: browser.Show, Copy: clipboard.WriteAll, Desk: desk})
		}
	}
	os.Exit(app.Run(os.Args[1:]))
}

func agents() []check.Agent {
	var out []check.Agent
	for _, a := range agent.All() {
		out = append(out, a)
	}
	return out
}

func interactive() bool {
	return os.Getenv("TERM") != "dumb" && term.IsTerminal(os.Stdin.Fd()) && term.IsTerminal(os.Stdout.Fd())
}

func color() bool {
	if os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return false
	}
	i, err := os.Stdout.Stat()
	return err == nil && i.Mode()&os.ModeCharDevice != 0 && prepareConsole()
}
