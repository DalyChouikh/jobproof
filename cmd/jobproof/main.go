// Command jobproof tells you if you can really apply to a job, and proves it.
package main

import (
	"os"
	"regexp"
	"runtime/debug"
	"strings"
	"time"

	"github.com/charmbracelet/x/term"

	"github.com/DalyChouikh/jobproof/internal/agent"
	"github.com/DalyChouikh/jobproof/internal/browser"
	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/cli"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/source"
	"github.com/DalyChouikh/jobproof/internal/tui"
)

// version is set by the release build.
var version = "dev"

func main() {
	if info, ok := debug.ReadBuildInfo(); ok && version == "dev" && regexp.MustCompile(`^v\d+\.\d+\.\d+$`).MatchString(info.Main.Version) {
		version = strings.TrimPrefix(info.Main.Version, "v") // go install
	}
	reader := source.New(version)
	if b := browser.Find(); b != nil {
		reader.Browser = b
	}
	app := &cli.App{In: os.Stdin, Out: os.Stdout, Err: os.Stderr, Color: color(), Version: version, Now: time.Now, Reader: reader, Agents: agents()}
	if interactive() {
		app.Screen = func() error {
			dir, err := profile.Dir()
			if err != nil {
				return err
			}
			return tui.Run(tui.Env{Dir: dir, Now: app.Now, Reader: app.Reader, Agents: app.Agents, Show: browser.Show})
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
