// Package agent asks one question to the AI program the user already has, in an
// empty folder and with its tools off. The program signs in by itself.
package agent

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/DalyChouikh/jobproof/internal/check"
)

const (
	longestAnswer  = 3 * time.Minute
	longestLook    = 12 * time.Second
	longestCleanup = 15 * time.Second
	timeToStop     = 2 * time.Second
	longestReason  = 300

	role = "You help one person with a job application. Read what you are given, and answer only with the form."
)

type Agent struct {
	id, name, program string
	caution           string
	models            []check.Model // until the program names its own
	setup             check.Setup
	install           map[string]string // by operating system
	command           func(q question) (*command, error)
	answer            func(out []byte) (answer []byte, problem string)
	usedModel         func(out []byte, asked string) string
	usage             string
	loginCheck        []string
	needsNoLogin      bool
	listModels        func(ctx context.Context, program string) []check.Model
	genuine           func(program string) bool

	named atomic.Pointer[[]check.Model]
}

type question struct {
	ctx                   context.Context
	program, dir          string // dir is empty, and only for this question
	model, prompt, schema string
}

type command struct {
	args, env []string
	prompt    string
	forget    func(ctx context.Context, out []byte) // removes what the program keeps
}

var all = []*Agent{claude, codex, opencode, copilot, antigravity}

func All() []*Agent { return all }

func (a *Agent) ID() string      { return a.id }
func (a *Agent) Name() string    { return a.name }
func (a *Agent) Caution() string { return a.caution }

func (a *Agent) Models() []check.Model {
	if named := a.named.Load(); named != nil {
		return *named
	}
	return a.models
}

func (a *Agent) Installed() bool {
	_, err := a.find()
	return err == nil
}

func (a *Agent) find() (string, error) {
	for _, dir := range append([]string{""}, installFolders()...) {
		program, err := exec.LookPath(filepath.Join(dir, a.program))
		if err == nil && (a.genuine == nil || a.genuine(program)) {
			return program, nil
		}
	}
	return "", fmt.Errorf("I can't find %s on this computer", a.name)
}

// installFolders are where the official installers put these programs. A program that was
// installed while jobproof runs is found only there, because PATH stays as it was.
func installFolders() []string {
	var out []string
	if home, err := os.UserHomeDir(); err == nil {
		out = append(out, filepath.Join(home, ".local", "bin"), filepath.Join(home, ".opencode", "bin"))
	}
	if roaming := os.Getenv("APPDATA"); roaming != "" {
		out = append(out, filepath.Join(roaming, "npm"))
	}
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		out = append(out, filepath.Join(local, "Microsoft", "WinGet", "Links"), filepath.Join(local, "agy", "bin"), filepath.Join(local, "Programs", "OpenAI", "Codex", "bin"))
	}
	return out
}

func (a *Agent) Ask(ctx context.Context, model, prompt, schema string) (*check.Answer, error) {
	program, err := a.find()
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "jobproof-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	limited, cancel := context.WithTimeout(ctx, longestAnswer)
	defer cancel()
	q := question{limited, program, dir, model, prompt, schema}
	c, err := a.command(q)
	if err != nil {
		return nil, err
	}
	out, used, problem := a.run(q, c)
	switch {
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case limited.Err() != nil:
		return nil, fmt.Errorf("%s didn't answer in %d minutes", a.name, int(longestAnswer.Minutes()))
	case problem != "":
		return nil, a.explain(ctx, program, model, problem)
	}
	return &check.Answer{Text: out, Model: used}, nil
}

func (a *Agent) run(q question, c *command) (answer []byte, used, problem string) {
	var out, errs bytes.Buffer
	cmd := start(q.ctx, q.program, c)
	cmd.Dir, cmd.Stdout, cmd.Stderr = q.dir, &out, &errs
	err := cmd.Run()
	if c.forget != nil {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(q.ctx), longestCleanup)
		defer cancel()
		c.forget(cleanup, out.Bytes())
	}
	answer, problem = a.answer(out.Bytes())
	if err == nil && (problem != "" || len(answer) > 0) {
		if a.usedModel != nil {
			used = a.usedModel(out.Bytes(), q.model)
		}
		return answer, used, problem
	}
	if problem == "" && a.usage != "" && strings.Contains(errs.String(), a.usage) {
		problem = "unknown option"
	}
	if problem == "" {
		problem = reason(errs.String())
	}
	if problem == "" && err != nil {
		problem = err.Error()
	}
	if problem == "" {
		problem = "it gave no answer"
	}
	return nil, "", problem
}

func start(ctx context.Context, program string, c *command) *exec.Cmd {
	cmd := exec.CommandContext(ctx, program, c.args...)
	cmd.Env, cmd.Stdin = append(os.Environ(), c.env...), strings.NewReader(c.prompt)
	cmd.WaitDelay = timeToStop
	cmd.Cancel = func() error { return stop(cmd.Process) }
	return cmd
}

// stop also ends what the program started: npm installs only a launcher, and
// killing that alone would leave the AI running.
func stop(p *os.Process) error {
	if runtime.GOOS != "windows" {
		return p.Signal(syscall.SIGTERM)
	}
	if exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(p.Pid)).Run() == nil {
		return nil
	}
	return p.Kill()
}

var (
	unknownOption = regexp.MustCompile(`(?i)unknown (option|configuration|feature)|unexpected argument|unrecognized flag`)
	noSignIn      = regexp.MustCompile(`(?i)not (logged|signed) in|no authentication information`)
	failedLogin   = regexp.MustCompile(`(?i)authentication (failed|required)`)
	refusedLogin  = regexp.MustCompile(`(?i)failed to authenticate|\b401\b`)
	refusedModel  = regexp.MustCompile(`(?i)\bmodel\b.*\b(not (?:supported|exist|found|available|have access)|may not exist|does(?:n't| not) exist|unsupported|unavailable|requires a newer version|invalid)\b|\b(?:invalid|unknown|unsupported) model\b|issue with the selected model`)
)

func (a *Agent) explain(ctx context.Context, program, model, problem string) error {
	switch {
	case model != "" && refusedModel.MatchString(problem):
		return fmt.Errorf("%s can't use the model %s with your version or your plan. Choose another model in your profile, or update %s. It said: %s", a.name, check.ModelNamed(a, model).Name, a.name, problem)
	case unknownOption.MatchString(problem):
		return fmt.Errorf("this version of %s doesn't fit this version of jobproof, so update both. It said: %s", a.name, problem)
	case noSignIn.MatchString(problem) && a.state(ctx, program) == check.Ready:
		// Claude Code plans to ignore plan logins when another program starts it.
		return fmt.Errorf("you are signed in to %s, but this version doesn't let another program use that login", a.name)
	case noSignIn.MatchString(problem), failedLogin.MatchString(problem) && a.state(ctx, program) != check.Ready:
		return fmt.Errorf("%s isn't signed in. Open it once, sign in there, then try again", a.name)
	case refusedLogin.MatchString(problem):
		return fmt.Errorf("%s refused your login. Open it once, sign in again, then try again. It said: %s", a.name, problem)
	}
	return fmt.Errorf("%s couldn't read it. It said: %s", a.name, problem)
}

var errorLine = regexp.MustCompile(`(?im)^\s*error:\s*(.+)$`)

// reason is the last error, or the last line without one.
func reason(s string) string {
	if all := errorLine.FindAllStringSubmatch(s, -1); all != nil {
		return shorten(all[len(all)-1][1])
	}
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return shorten(lines[len(lines)-1])
}

func shorten(s string) string {
	r := []rune(strings.TrimRight(strings.Join(strings.Fields(s), " "), "."))
	if len(r) > longestReason {
		return string(r[:longestReason]) + "…"
	}
	return string(r)
}
