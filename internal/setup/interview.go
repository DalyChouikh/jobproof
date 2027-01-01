package setup

import (
	"slices"

	"github.com/DalyChouikh/jobproof/internal/ask"
)

// Interview asks the questions that are still open, one after another, or a single one
// again. It saves an answer only after a yes to what it understood.
type Interview struct {
	session    *Session
	guide      *Guide
	one        bool
	opened     string // the question that greets the user
	field      *ask.Field
	understood string // waits for a yes
	found      bool
}

// Interview has no field when every question is answered.
func (s *Session) Interview() (*Interview, error) {
	i := &Interview{session: s}
	if q, _, _ := s.Next(); q != nil {
		i.opened = q.ID
	}
	return i, i.Continue()
}

// Change asks one question again. The old answer stays until the new one is saved.
func (s *Session) Change(id string) (*Interview, error) {
	i := &Interview{session: s, one: true}
	return i, i.ask(id)
}

// Field returns nil when the interview is over, or when the user should first look at what
// was found in their files.
func (i *Interview) Field() *ask.Field { return i.field }

// Understood is what a yes would save.
func (i *Interview) Understood() string { return i.understood }

// Found says that the user's files answered more, which the user should see first.
func (i *Interview) Found() bool { return i.found }

// Continue goes on to the next open question, also after the findings answered some.
func (i *Interview) Continue() error {
	i.found = false
	if q, _, _ := i.session.Next(); q != nil {
		return i.ask(q.ID)
	}
	i.field = nil
	return nil
}

func (i *Interview) ask(id string) error {
	g, err := i.session.Guide(id)
	if err != nil {
		return err
	}
	i.guide = g
	i.next()
	return nil
}

// next returns false when the question has no field left.
func (i *Interview) next() bool {
	f := i.guide.Field()
	if f == nil {
		return false
	}
	i.field, i.understood = f, ""
	return true
}

func (i *Interview) Take(values []string) error {
	if err := i.field.Check(values); err != nil {
		return err
	}
	if i.understood != "" {
		if values[0] == ask.Yes {
			return i.save()
		}
		for i.guide.Back() {
		}
		i.next()
		return nil
	}
	i.guide.Take(values)
	if i.next() {
		return nil
	}
	if !i.guide.NeedsYes() {
		return i.save()
	}
	understood, err := i.guide.Sentence()
	if err != nil {
		return i.again(err)
	}
	i.understood = understood
	i.field = &ask.Field{Ask: "Is that right?", Options: []ask.Option{{Value: ask.Yes, Label: "Yes, save it"}, {Value: ask.No, Label: "No, change it"}}}
	return nil
}

// again goes back one field only, so the values before it stay.
func (i *Interview) again(err error) error {
	if i.guide.Back() {
		i.next()
	}
	return err
}

func (i *Interview) save() error {
	if err := i.session.Save(i.guide); err != nil {
		return i.again(err)
	}
	i.found = i.guide.Question().Kind == File && len(i.session.Waiting()) > 0
	if i.found || i.one {
		i.field = nil
		return nil
	}
	return i.Continue()
}

// Back returns false when nothing was asked before.
func (i *Interview) Back() bool {
	if i.guide.Back() {
		return i.next()
	}
	before := i.before()
	return before != nil && i.ask(before.ID) == nil
}

func (i *Interview) First() bool { return len(i.guide.got) == 0 && i.before() == nil }

func (i *Interview) before() *Question {
	list := i.session.Questions()
	if at := i.place(list); at > 0 && !i.one {
		return list[at-1]
	}
	return nil
}

func (i *Interview) place(list []*Question) int {
	return slices.IndexFunc(list, func(q *Question) bool { return q.ID == i.guide.question.ID })
}

// Step is the place of the question, counted from 1. A single question has none.
func (i *Interview) Step() (at, of int) {
	if i.one {
		return 0, 0
	}
	list := i.session.Questions()
	of = len(list)
	if i.session.p.Looking == "" { // this answer decides which questions follow
		of = len(Questions())
	}
	return i.place(list) + 1, of
}

// Greeting comes with the first question only.
func (i *Interview) Greeting() string {
	switch {
	case i.guide.question.ID != i.opened:
		return ""
	case i.session.p.Looking == "":
		return "Hello! A few questions about you, then I can check any job. Everything stays on this computer."
	case i.First():
		return "I can read your resume now, and I only ask what I don't know yet. Your other answers and your jobs are kept."
	}
	return "Welcome back. I only ask what I don't know yet. Your other answers and your jobs are kept."
}
