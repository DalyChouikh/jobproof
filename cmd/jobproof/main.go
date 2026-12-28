// Command jobproof tells you if you can really apply to a job, and proves it.
package main

import (
	"os"
	"regexp"
	"runtime/debug"
	"strings"
	"time"

	"github.com/DalyChouikh/jobproof/internal/cli"
	"github.com/DalyChouikh/jobproof/internal/source"
)

// version is set by the release build.
var version = "dev"

func main() {
	if info, ok := debug.ReadBuildInfo(); ok && version == "dev" && regexp.MustCompile(`^v\d+\.\d+\.\d+$`).MatchString(info.Main.Version) {
		version = strings.TrimPrefix(info.Main.Version, "v") // go install
	}
	app := &cli.App{In: os.Stdin, Out: os.Stdout, Err: os.Stderr, Color: color(), Version: version, Now: time.Now, Reader: source.New(version)}
	os.Exit(app.Run(os.Args[1:]))
}

// color is on for a real terminal, unless the user turned it off.
func color() bool {
	if os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return false
	}
	i, err := os.Stdout.Stat()
	return err == nil && i.Mode()&os.ModeCharDevice != 0 && prepareConsole()
}
