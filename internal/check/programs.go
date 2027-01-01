package check

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/DalyChouikh/jobproof/internal/sentence"
)

// Readiness is what an AI program tells about itself.
type Readiness string

const (
	Missing   Readiness = "missing"
	SignedOut Readiness = "signed_out"
	Ready     Readiness = "ready"
	Untold    Readiness = "untold" // it's here, and doesn't tell if it's signed in
)

func (s Readiness) String() string {
	return map[Readiness]string{Missing: "Not installed", SignedOut: "Not signed in", Ready: "Ready", Untold: "Installed"}[s]
}

// Setup says how to get a program on this computer.
type Setup struct {
	Needs   string // such as "A ChatGPT account"
	Page    string
	Open    string // how to open the terminal
	Install string
	SignIn  string
}

// Step is one thing to do, with the line to paste when there is one.
type Step struct {
	Do   string `json:"do"`
	Line string `json:"line,omitzero"`
}

func (s Setup) Steps(now Readiness) []Step {
	if now != Missing {
		return []Step{{s.Open, ""}, {"Paste this line there, press Enter and sign in.", s.SignIn}}
	}
	return []Step{
		{s.Open, ""},
		{"Paste this line there and press Enter.", s.Install},
		{"When it's done, close that window and open a new one. Paste this line and sign in.", s.SignIn},
	}
}

// Program is an AI program with its state.
type Program struct {
	AI
	State Readiness
}

// Programs lists the ones on this computer first, without asking them anything.
func Programs(agents []Agent, models map[string]string) []Program {
	out := make([]Program, len(agents))
	for i, a := range agents {
		out[i] = Program{With(a, models[a.ID()]), Missing}
		if a.Installed() {
			out[i].State = Untold
		}
	}
	slices.SortStableFunc(out, func(a, b Program) int { return cmp.Compare(missing(a), missing(b)) })
	return out
}

func missing(p Program) int {
	if p.State == Missing {
		return 1
	}
	return 0
}

// atOnce is small, because each program takes as much memory as a browser.
const atOnce = 2

// Look asks the programs on this computer for their state and their models.
func Look(ctx context.Context, agents []Agent, models map[string]string) []Program {
	out := Programs(agents, models)
	var all sync.WaitGroup
	turns := make(chan struct{}, atOnce)
	for i, p := range out {
		if p.State != Missing {
			all.Go(func() {
				turns <- struct{}{}
				defer func() { <-turns }()
				state := p.Look(ctx)
				out[i] = Program{With(p.Agent, models[p.ID()]), state}
			})
		}
	}
	all.Wait()
	return out
}

const (
	trialForm = `{"type":"object","additionalProperties":false,"properties":{"works":{"type":"boolean"}},"required":["works"]}`
	trial     = "This is only a test of the connection. Set works to true."
)

// Try asks for the shortest answer there is, and returns the program with the model that
// gave it.
func (a AI) Try(ctx context.Context) (by string, err error) {
	answer, by, err := a.Ask(ctx, trial, trialForm)
	if err != nil {
		return "", err
	}
	var said struct{ Works bool }
	if json.Unmarshal(answer, &said) != nil || !said.Works {
		return "", fmt.Errorf("%s answered, but not in the form I need. Try another model", a.Label())
	}
	return by, nil
}

// Worked tells how the test went.
func Worked(by string, took time.Duration) string {
	seconds := max(1, int(math.Round(took.Seconds())))
	if seconds == 1 {
		return by + " works. It answered in 1 second."
	}
	return fmt.Sprintf("%s works. It answered in %d seconds.", by, seconds)
}

var (
	number   = regexp.MustCompile(`^\d+(\.\d+)?$`)
	initials = map[string]string{"gpt": "GPT", "glm": "GLM", "mai": "MAI", "ai": "AI"}
)

// NameOf reads a name out of the ID of a model: "gpt-6.1-sol" is GPT-6.1 Sol.
func NameOf(id string) string {
	id = id[strings.LastIndex(id, "/")+1:]
	var words []string
	for _, w := range strings.FieldsFunc(id, func(r rune) bool { return r == '-' || r == '_' }) {
		last := len(words) - 1
		switch {
		case last >= 0 && number.MatchString(w) && words[last] == "GPT":
			words[last] += "-" + w
		case last >= 0 && number.MatchString(w) && number.MatchString(words[last]):
			words[last] += "." + w
		default:
			words = append(words, cmp.Or(initials[w], sentence.Capital(w)))
		}
	}
	return strings.Join(words, " ")
}
