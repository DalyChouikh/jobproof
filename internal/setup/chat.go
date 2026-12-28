package setup

import (
	"bufio"
	"fmt"
	"io"
	"regexp"
	"strings"
)

// Style colours the chat. The zero value prints plain text.
type Style struct{ Bold, Dim, Good, Reset string }

var (
	yes  = regexp.MustCompile(`(?i)^\s*(y|yes|yep|yeah|ok|okay|right|correct|sure|oui|ja|si|sí|exactly|perfect)\b[\s.!]*$`)
	no   = regexp.MustCompile(`(?i)^\s*(n|no|nope|wrong|non|nein|not right)\b[\s.!]*$`)
	back = regexp.MustCompile(`(?i)^\s*(back|previous|go back)\s*$`)
	quit = regexp.MustCompile(`(?i)^\s*(quit|exit|stop|later)\s*$`)
)

// Chat runs the setup in the terminal. It returns false when the user stopped
// before the end; every confirmed answer is already saved.
func (s *Session) Chat(in io.Reader, out io.Writer, st Style) (bool, error) {
	r := bufio.NewScanner(in)
	r.Buffer(make([]byte, 64*1024), 1024*1024)
	ask := func(prompt string) (string, bool) {
		fmt.Fprint(out, prompt)
		if !r.Scan() {
			fmt.Fprintln(out)
			return "", false
		}
		return strings.TrimSpace(r.Text()), true
	}
	if len(s.state.Done) == 0 {
		fmt.Fprintf(out, "Let's set up jobproof. Answer in your own words; I'll say what I understood\nbefore I save anything. Type %sback%s or %squit%s at any time.\n", st.Bold, st.Reset, st.Bold, st.Reset)
	}
	for {
		q, step, of := s.Next()
		if q == nil {
			return true, nil
		}
		fmt.Fprintf(out, "\n%s%d of %d%s\n%s%s%s\n", st.Dim, step, of, st.Reset, st.Bold, q.Ask, st.Reset)
		for i, o := range q.Options {
			fmt.Fprintf(out, "  %d  %s\n", i+1, o.Label)
		}
		if q.Example != "" {
			fmt.Fprintf(out, "%s  For example: %s%s\n", st.Dim, q.Example, st.Reset)
		}
		text, ok := ask("> ")
		for {
			if !ok || quit.MatchString(text) {
				return false, nil
			}
			if back.MatchString(text) {
				if len(s.state.Done) > 0 {
					last := s.state.Done[len(s.state.Done)-1]
					if err := s.Redo(last); err != nil {
						return false, err
					}
				}
				break
			}
			u, err := s.AnswerText(q.ID, text)
			if err != nil {
				fmt.Fprintf(out, "%s\n", upper(err.Error())+".")
				text, ok = ask("> ")
				continue
			}
			if u.Saved {
				fmt.Fprintf(out, "%s✓%s %s\n", st.Good, st.Reset, u.Sentence)
				break
			}
			fmt.Fprintf(out, "\nI understood: %s%s%s\n", st.Bold, u.Sentence, st.Reset)
			text, ok = ask("Is that right? Say yes, or type it again: ")
			if ok && yes.MatchString(text) {
				if _, err := s.Confirm(q.ID); err != nil {
					return false, err
				}
				fmt.Fprintf(out, "%s✓%s Saved.\n", st.Good, st.Reset)
				break
			}
			if ok && (no.MatchString(text) || text == "") {
				text, ok = ask("Tell me again: ")
			}
		}
	}
}

func upper(s string) string {
	s = strings.TrimRight(s, ".")
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
