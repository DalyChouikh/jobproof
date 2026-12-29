// Package writing helps with the texts of one application. It knows what the user
// can truly say, what the guides of career services advise, and what isn't proven.
package writing

import (
	"cmp"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type Kind string

const (
	Letter      Kind = "letter"
	Answer      Kind = "answer"
	Email       Kind = "email"
	Application Kind = "application"
	Question    Kind = "question"
	FollowUp    Kind = "follow-up"
	Thanks      Kind = "thanks"
	NewDate     Kind = "new-date"
	Withdraw    Kind = "withdraw"
	Decline     Kind = "decline"

	// Summary is the headline and the summary on top of a resume. It goes into a file, so
	// it isn't one of the texts to pick from.
	Summary Kind = "summary"
)

var Kinds = []Kind{Letter, Answer, Application, Question, FollowUp, Thanks, NewDate, Withdraw, Decline, Email}

var kinds = map[Kind]struct {
	label string
	longs int    // words; more than this is too long for its reader
	needs string // what only the user knows
}{
	Letter:      {"Cover letter", 350, ""},
	Answer:      {"Answer to a question in the form", 0, "the question, as the form asks it"},
	Email:       {"Another email", 200, "what the email is about"},
	Application: {"Email to send your application with", 150, ""},
	Question:    {"Email with a question about the job", 150, "a question to ask them"},
	FollowUp:    {"Email to ask how it's going", 120, ""},
	Thanks:      {"Email to say thanks after an interview", 150, "a sentence about something you talked about"},
	NewDate:     {"Email to ask for another interview date", 150, "days and times that work for you"},
	Withdraw:    {"Email to withdraw your application", 120, ""},
	Decline:     {"Email to turn down an offer", 120, ""},
	Summary:     {"Headline and summary of a resume", 75, ""},
}

func KindOf(s string) (Kind, error) {
	k := Kind(strings.ReplaceAll(strings.ToLower(strings.TrimSpace(s)), "_", "-"))
	if slices.Contains(Kinds, k) {
		return k, nil
	}
	return "", fmt.Errorf("I can't write %q; use one of: %s", s, strings.Join(names(), ", "))
}

func names() []string {
	out := make([]string, len(Kinds))
	for i, k := range Kinds {
		out[i] = string(k)
	}
	return out
}

func (k Kind) Label() string { return kinds[k].label }

// Ready tells the texts that fixed rules write whole. The others need the user or
// their AI.
func (k Kind) Ready() bool { return !slices.Contains([]Kind{Letter, Answer, Email, Summary}, k) }

// Limit is what a form allows. Zero means that it doesn't say.
type Limit struct {
	Words      int `json:"words,omitempty"`
	Characters int `json:"characters,omitempty"`
}

// Order is what the user wants written, with what only they can say.
type Order struct {
	Kind      Kind     `json:"kind"`
	Language  string   `json:"language,omitempty"`
	Question  string   `json:"question,omitempty"` // of the form, or what an email is about
	Questions []string `json:"questions,omitempty"`
	Limit     Limit    `json:"limit,omitzero"`
	To        string   `json:"to,omitempty"`
	Use       []string `json:"use,omitempty"`       // names of jobs and projects
	Why       string   `json:"why,omitempty"`       // their reason, in their words
	Own       string   `json:"say,omitempty"`       // anything else, in their words
	Confirmed []string `json:"confirmed,omitempty"` // words of the text that the user says are true
}

// Missing says what the user still has to give.
func (o Order) Missing() string {
	given := map[Kind]string{Answer: o.Question, Email: o.Question, Question: strings.Join(o.Questions, ""), Thanks: o.Own, NewDate: o.Own}
	if text, needed := given[o.Kind]; needed && strings.TrimSpace(text) == "" {
		return kinds[o.Kind].needs
	}
	return ""
}

// Same tells whether two orders are for the same text of a job. A form has several
// questions, and the other texts exist once.
func (o Order) Same(x Order) bool {
	if o.Kind != x.Kind {
		return false
	}
	return o.Kind != Answer && o.Kind != Email || strings.EqualFold(strings.TrimSpace(o.Question), strings.TrimSpace(x.Question))
}

// With changes an order by what the user says now, and keeps the rest.
func (o Order) With(now Order) Order {
	for _, f := range [][2]*string{{&o.Language, &now.Language}, {&o.To, &now.To}, {&o.Why, &now.Why}, {&o.Own, &now.Own}} {
		*f[0] = cmp.Or(*f[1], *f[0])
	}
	o.Limit = cmp.Or(now.Limit, o.Limit)
	if len(now.Use) > 0 {
		o.Use = now.Use
	}
	if len(now.Questions) > 0 {
		o.Questions = now.Questions
	}
	return o
}

func (o Order) language() string { return cmp.Or(o.Language, English) }

var amount = regexp.MustCompile(`(?i)^\s*(\d{1,5})\s*(words?|mots?|wörter|palabras?|characters?|chars?|zeichen|caractères?|caracteres?|signs?)?\s*$`)

// ParseLimit reads "250 words" and "1000 characters". A bare number means words.
func ParseLimit(s string) (Limit, error) {
	if strings.TrimSpace(s) == "" {
		return Limit{}, nil
	}
	m := amount.FindStringSubmatch(s)
	if m == nil {
		return Limit{}, fmt.Errorf("I don't understand %q; write 250 words or 1000 characters", s)
	}
	n, _ := strconv.Atoi(m[1])
	if n == 0 {
		return Limit{}, errors.New("a limit is at least 1")
	}
	if unit := strings.ToLower(m[2]); unit != "" && !strings.HasPrefix(unit, "w") && !strings.HasPrefix(unit, "mot") && !strings.HasPrefix(unit, "pal") {
		return Limit{Characters: n}, nil
	}
	return Limit{Words: n}, nil
}
