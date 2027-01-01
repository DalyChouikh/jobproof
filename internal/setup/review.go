package setup

import (
	"fmt"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/ask"
)

// Opening is what the user should see first, or "" when nothing waits for them.
type Opening string

const (
	OpenQuestions Opening = "questions"
	OpenFindings  Opening = "findings"
	OfferReading  Opening = "again"
)

func (s *Session) Opens() Opening {
	switch {
	case !s.Finished():
		return OpenQuestions
	case len(s.Waiting()) > 0:
		return OpenFindings
	case s.p.Outdated():
		return OfferReading
	}
	return ""
}

// Finished says that no question is open.
func (s *Session) Finished() bool {
	q, _, _ := s.Next()
	return q == nil
}

// What the user can do with everything that waits for a yes.
const (
	SaveFound = "save"
	LetAIRead = "read"
	KeepMine  = "keep"
)

func (s *Session) AskFound(withAI bool) *ask.Field {
	save := ask.Option{Value: SaveFound, Label: "Everything is right, save it"}
	for _, w := range s.Waiting() {
		if w.Missing != "" {
			save.Label = "The rest is right, save it. Ask me what is missing"
		}
	}
	f := &ask.Field{Ask: "Is that right?", Options: []ask.Option{save}}
	if withAI {
		f.Options = append(f.Options, ask.Option{Value: LetAIRead, Label: "Something is missing or wrong: let an AI read it too"})
	}
	if s.Finished() {
		f.Options = append(f.Options, ask.Option{Value: KeepMine, Label: "None of it. Keep what I have"})
	}
	return f
}

// Settle does what the user chose, apart from LetAIRead, and tells them.
func (s *Session) Settle(choice string) (said string, err error) {
	switch choice {
	case SaveFound:
		return "Saved.", s.ConfirmAll()
	case KeepMine:
		return "Nothing has changed.", s.Refuse()
	}
	return "", fmt.Errorf("there is no choice %q", choice)
}

// Postponed tells what happens to everything that waits when the user doesn't decide now.
func (s *Session) Postponed() string {
	if s.Finished() {
		return "Nothing saved yet. I show you this again the next time you start jobproof."
	}
	return "Nothing saved yet. I'll ask you, with these answers filled in."
}

// AskToReadAgain offers what this jobproof finds more in the resumes than an older one. It
// tells when that is nothing.
func (s *Session) AskToReadAgain(tell func(string)) ask.Question {
	return ask.Question{
		Field: func() *ask.Field {
			return &ask.Field{
				Ask:     "Shall I read your resume files again?",
				Hint:    "This jobproof finds more in them: the place, the tools and the links of each job and project, your certificates, your headline and your summary. A resume for a job needs that. You see everything before I save it.",
				Options: []ask.Option{{Value: ask.Yes, Label: "Yes, show me what you find"}, {Value: ask.No, Label: "No, keep what I have"}},
			}
		},
		Take: func(v []string) error {
			if v[0] == ask.No {
				return s.KeepReading()
			}
			err := s.ReadAgain()
			if err == nil && len(s.Waiting()) == 0 {
				tell("I found nothing new.")
			}
			return err
		},
	}
}

const mostDropped = 3

// News tells who read the resumes, and what of it can't be true.
func (x *Second) News() string {
	news := x.By + " read it too."
	if n := len(x.Dropped); n > 0 {
		news += fmt.Sprintf(" I dropped %d of its claims, because these words aren't in the file: %s.", n, strings.TrimRight(strings.Join(x.Dropped[:min(n, mostDropped)], "; "), "."))
	}
	return news
}
