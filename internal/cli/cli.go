// Package cli is the command line: it reads the arguments, calls the packages
// that do the work, and prints for people or, with --json, for programs.
package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/DalyChouikh/jobproof/internal/application"
	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/source"
)

const largestInput = 16 << 20

var linkLike = regexp.MustCompile(`://|^[\w-]+(\.[\w-]+)+/`)

type App struct {
	In       io.Reader
	Out, Err io.Writer
	Color    bool
	Version  string
	Now      func() time.Time
	Reader   *source.Reader
	Agents   []check.Agent
	Files    string              // where letters and resumes go
	Spare    string              // when that folder can't be written
	Printer  application.Printer // nil when nothing here can make a PDF
	Screen   func() error        // opens the full-screen app; nil outside a terminal
	json     bool
}

type usageError struct{ error }

// Run runs one command and returns the exit code: 2 for a wrong command line, 1
// for any other error.
func (a *App) Run(args []string) int {
	if i := slices.Index(args, "--json"); i >= 0 {
		a.json = true
		args = slices.Concat(args[:i], args[i+1:])
	}
	err := a.run(args)
	if err == nil {
		return 0
	}
	if a.json {
		_ = a.write(map[string]any{"error": err.Error()})
	} else {
		fmt.Fprintln(a.Err, asSentence(err.Error()))
	}
	if errors.As(err, &usageError{}) {
		return 2
	}
	return 1
}

func (a *App) run(args []string) error {
	if len(args) == 0 {
		if a.Screen != nil && !a.json {
			return a.Screen()
		}
		return a.help(nil)
	}
	name, rest := args[0], args[1:]
	if usage[name] != "" && (slices.Contains(rest, "-h") || slices.Contains(rest, "--help")) {
		return a.help(args)
	}
	if command := a.command(name); command != nil {
		return command(rest)
	}
	if linkLike.MatchString(name) {
		return a.check(args)
	}
	return usageError{fmt.Errorf("there is no command %q%s. Run \"jobproof help\"", name, suggestion(name))}
}

func (a *App) command(name string) func([]string) error {
	switch name {
	case "setup":
		return a.setup
	case "find":
		return a.find
	case "sources":
		return a.sources
	case "check":
		return a.check
	case "judge":
		return a.judge
	case "list":
		return a.list
	case "show":
		return a.show
	case "resume":
		return a.resume
	case "write":
		return a.writeText
	case "set":
		return a.set
	case "settings":
		return a.settings
	case "import":
		return a.importFile
	case "export":
		return a.export
	case "skill":
		return a.skill
	case "version", "--version", "-v":
		return a.version
	case "help", "--help", "-h":
		return a.help
	}
	return nil
}

func (a *App) version([]string) error {
	if a.json {
		return a.write(map[string]string{"version": a.Version})
	}
	fmt.Fprintf(a.Out, "jobproof %s\n", a.Version)
	return nil
}

// parse accepts flags before and after the other arguments, which the flag
// package alone doesn't.
func parse(fs *flag.FlagSet, args []string) ([]string, error) {
	fs.SetOutput(io.Discard)
	var rest []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, usageError{fmt.Errorf("%w. Run \"jobproof help %s\"", err, fs.Name())}
		}
		if fs.NArg() == 0 {
			return rest, nil
		}
		rest = append(rest, fs.Arg(0))
		args = fs.Args()[1:]
	}
}

func (a *App) write(v any) error {
	e := json.NewEncoder(a.Out)
	e.SetEscapeHTML(false)
	if !a.json {
		e.SetIndent("", "  ")
	}
	return e.Encode(v)
}

func (a *App) input(name string) ([]byte, error) {
	if name == "-" {
		return io.ReadAll(io.LimitReader(a.In, largestInput))
	}
	b, err := os.ReadFile(name)
	if err != nil {
		return nil, fmt.Errorf("I can't open %s", name)
	}
	return b, nil
}

func asSentence(s string) string {
	if s == "" {
		return s
	}
	if !strings.HasSuffix(s, ".") && !strings.HasSuffix(s, "?") && !strings.HasSuffix(s, "\"") {
		s += "."
	}
	r := []rune(s)
	return strings.ToUpper(string(r[0])) + string(r[1:])
}
