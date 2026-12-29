// Package agent asks one question to the AI program the user already has, in an
// empty folder and with its tools off. The program signs in by itself.
package agent

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/DalyChouikh/jobproof/internal/check"
)

const (
	longestAnswer     = 3 * time.Minute
	longestLoginCheck = 15 * time.Second
	longestCleanup    = 15 * time.Second
	timeToStop        = 2 * time.Second
	longestReason     = 300

	role = "You help one person with a job application. Read what you are given, and answer only with the form."
)

type Agent struct {
	id, name, program string
	caution           string
	models            []check.Model
	command           func(dir, model, schema string) (args, env []string, err error)
	question          func(prompt, schema string) string
	answer            func(out []byte) (answer []byte, problem string)
	usedModel         func(out []byte, asked string) string
	usage             string
	loginCheck        []string
	genuine           func(program string) bool
	forget            func(ctx context.Context, program string, out []byte)
}

var all = []*Agent{claude, codex, opencode, antigravity}

func All() []*Agent { return all }

func (a *Agent) ID() string      { return a.id }
func (a *Agent) Name() string    { return a.name }
func (a *Agent) Caution() string { return a.caution }

func (a *Agent) Models() []check.Model { return a.models }

func (a *Agent) Installed() bool {
	_, err := a.find()
	return err == nil
}

func (a *Agent) find() (program string, err error) {
	program, err = exec.LookPath(a.program)
	if err != nil || a.genuine != nil && !a.genuine(program) {
		return "", fmt.Errorf("I can't find %s on this computer", a.name)
	}
	return program, nil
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
	args, env, err := a.command(dir, model, schema)
	if err != nil {
		return nil, err
	}
	if a.question != nil {
		prompt = a.question(prompt, schema)
	}
	limited, cancel := context.WithTimeout(ctx, longestAnswer)
	defer cancel()
	out, used, problem := a.run(limited, dir, model, prompt, program, args, env)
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

func (a *Agent) run(ctx context.Context, dir, model, prompt, program string, args, env []string) (answer []byte, used, problem string) {
	var out, errs bytes.Buffer
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.Dir, cmd.Env = dir, append(os.Environ(), env...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = strings.NewReader(prompt), &out, &errs
	cmd.WaitDelay = timeToStop
	cmd.Cancel = func() error { return stop(cmd.Process) }
	err := cmd.Run()
	if a.forget != nil {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), longestCleanup)
		defer cancel()
		a.forget(cleanup, program, out.Bytes())
	}
	answer, problem = a.answer(out.Bytes())
	if err == nil && (problem != "" || len(answer) > 0) {
		if a.usedModel != nil {
			used = a.usedModel(out.Bytes(), model)
		}
		return answer, used, problem
	}
	if problem == "" && a.usage != "" && strings.Contains(errs.String(), a.usage) {
		problem = "unknown option"
	}
	if problem == "" {
		problem = lastLine(errs.String())
	}
	if problem == "" && err != nil {
		problem = err.Error()
	}
	if problem == "" {
		problem = "it gave no answer"
	}
	return nil, "", problem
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
	noSignIn      = regexp.MustCompile(`(?i)not (logged|signed) in`)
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
	case noSignIn.MatchString(problem) && a.signedIn(ctx, program):
		// Claude Code plans to ignore plan logins when another program starts it.
		return fmt.Errorf("you are signed in to %s, but this version doesn't let another program use that login", a.name)
	case noSignIn.MatchString(problem), failedLogin.MatchString(problem) && !a.signedIn(ctx, program):
		return fmt.Errorf("%s isn't signed in. Open it once, sign in there, then try again", a.name)
	case refusedLogin.MatchString(problem):
		return fmt.Errorf("%s refused your login. Open it once, sign in again, then try again. It said: %s", a.name, problem)
	}
	return fmt.Errorf("%s couldn't read it. It said: %s", a.name, problem)
}

func (a *Agent) signedIn(ctx context.Context, program string) bool {
	if len(a.loginCheck) == 0 {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, longestLoginCheck)
	defer cancel()
	return exec.CommandContext(ctx, program, a.loginCheck...).Run() == nil
}

var errorMark = regexp.MustCompile(`(?i)^error:\s*`)

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return shorten(errorMark.ReplaceAllString(strings.TrimSpace(lines[len(lines)-1]), ""))
}

func shorten(s string) string {
	r := []rune(strings.TrimRight(strings.Join(strings.Fields(s), " "), "."))
	if len(r) > longestReason {
		return string(r[:longestReason]) + "…"
	}
	return string(r)
}
