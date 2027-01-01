package cli

import (
	"errors"
	"flag"
	"fmt"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/setup"
)

func (a *App) setup(args []string) error {
	fs := flag.NewFlagSet("setup", flag.ContinueOnError)
	next, show := fs.Bool("next", false, ""), fs.Bool("show", false, "")
	answer, values, text := fs.String("answer", "", ""), fs.String("values", "", ""), fs.String("text", "", "")
	confirm, redo := fs.String("confirm", "", ""), fs.String("redo", "", "")
	again := fs.Bool("read-again", false, "")
	rest, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(rest) > 0 {
		return usageError{fmt.Errorf("setup doesn't take %q", rest[0])}
	}
	dir, err := profile.Dir()
	if err != nil {
		return err
	}
	s, err := setup.Open(dir, a.Now())
	if err != nil {
		return err
	}
	switch {
	case *show:
		return a.showProfile(s)
	case *answer != "":
		return a.answerSetup(s, *answer, *values, *text)
	case *confirm != "":
		return a.confirmSetup(s, strings.Split(*confirm, ","))
	case *again:
		if err := s.ReadAgain(); err != nil {
			return err
		}
		if a.json {
			return a.write(waitingData(s, map[string]any{}))
		}
		if len(s.Waiting()) == 0 {
			fmt.Fprintln(a.Out, "I found nothing new.")
		}
		a.printWaiting(s)
		return nil
	case *redo != "":
		if err := s.Redo(*redo); err != nil {
			return err
		}
	}
	if *next || a.json {
		return a.write(nextQuestion(s))
	}
	return a.chat(s)
}

func (a *App) answerSetup(s *setup.Session, id, values, text string) error {
	var u setup.Understood
	var err error
	switch {
	case values == "-":
		b, readErr := a.input("-")
		if readErr != nil {
			return readErr
		}
		u, err = s.AnswerValues(id, b)
	case values != "":
		u, err = s.AnswerValues(id, []byte(values))
	case text != "":
		u, err = s.AnswerText(id, text)
	default:
		return usageError{errors.New("--answer needs --values or --text")}
	}
	if err != nil {
		return err
	}
	if a.json {
		out := map[string]any{"understood": u.Sentence, "saved": u.Saved}
		if !u.Saved {
			out["ask_user"] = "Show this sentence as it is and ask if it's right."
			out["after_yes"] = "jobproof setup --confirm " + u.ID + " --json"
		} else {
			out = waitingData(s, out)
		}
		return a.write(out)
	}
	fmt.Fprintln(a.Out, u.Sentence)
	if !u.Saved {
		fmt.Fprintf(a.Out, "Not saved yet. If it's right: jobproof setup --confirm %s\n", u.ID)
		return nil
	}
	a.printWaiting(s)
	return nil
}

func waitingData(s *setup.Session, out map[string]any) map[string]any {
	if found := s.Waiting(); len(found) > 0 {
		out["waiting"] = found
		out["ask_user"] = "Show each \"understood\" as it is and ask which ones are right. Those with \"missing\" come back as a question."
		out["after_yes"] = "jobproof setup --confirm " + strings.Join(complete(found), ",") + " --json"
	}
	return out
}

func (a *App) printWaiting(s *setup.Session) {
	ids := complete(s.Waiting())
	if len(ids) == 0 {
		return
	}
	for _, w := range s.Waiting() {
		fmt.Fprintf(a.Out, "\n%s: %s%s\n", w.ID, w.Sentence, w.Missing)
	}
	fmt.Fprintf(a.Out, "\nNot saved yet. If all of it is right: jobproof setup --confirm %s\n", strings.Join(ids, ","))
}

func complete(found []setup.Waiting) []string {
	var ids []string
	for _, w := range found {
		if w.Missing == "" {
			ids = append(ids, w.ID)
		}
	}
	return ids
}

func (a *App) confirmSetup(s *setup.Session, ids []string) error {
	var saved []string
	for _, id := range ids {
		u, err := s.Confirm(strings.TrimSpace(id))
		if err != nil {
			return err
		}
		saved = append(saved, u.Sentence)
	}
	if a.json {
		return a.write(map[string]any{"saved": saved, "next": nextQuestion(s)})
	}
	fmt.Fprintf(a.Out, "Saved: %s\n", strings.Join(saved, " "))
	return nil
}

func (a *App) chat(s *setup.Session) error {
	if q, _, _ := s.Next(); q == nil {
		fmt.Fprintln(a.Out, "Your setup is finished. Here is what I know:")
		return a.showProfile(s)
	}
	done, err := s.Chat(a.In, a.Out, a.style())
	if err != nil {
		return err
	}
	if !done {
		fmt.Fprintln(a.Out, "\nNo problem. Your answers so far are saved; run \"jobproof setup\" to continue.")
		return nil
	}
	fmt.Fprintf(a.Out, "\nAll set. Your files are in %s\nNow try: jobproof check <link to a job>\n", s.Dir())
	if limits := setup.Limits(s.Profile()); limits != "" {
		fmt.Fprintln(a.Out, "Note: "+limits)
	}
	return nil
}

func (a *App) showProfile(s *setup.Session) error {
	if a.json {
		return a.write(s.Profile())
	}
	for _, line := range s.Summary() {
		fmt.Fprintf(a.Out, "  %-10s %s\n", line.ID, line.Sentence)
	}
	fmt.Fprintf(a.Out, "\nChange one: jobproof setup --redo <name>. Your files: %s\n", s.Dir())
	return nil
}

func nextQuestion(s *setup.Session) map[string]any {
	q, step, of := s.Next()
	if q == nil {
		return map[string]any{"done": true, "folder": s.Dir()}
	}
	next := map[string]any{"done": false, "step": step, "of": of, "question": q}
	if found := s.Waiting(); len(found) > 0 {
		next["waiting"] = found
	}
	return next
}

func (a *App) style() setup.Style {
	if !a.Color {
		return setup.Style{}
	}
	return setup.Style{Bold: "\x1b[1m", Dim: "\x1b[2m", Good: "\x1b[32m", Reset: "\x1b[0m"}
}
