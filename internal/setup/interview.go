package setup

import (
	"slices"

	"github.com/DalyChouikh/jobproof/internal/ask"
)

// Interview asks the questions that are still open, one after another, all of them once
// more, or a single one.
type Interview struct {
	session *Session
	guide   *Guide
	one     bool
	again   bool
	opened  string // the question that greets the user
	field   *ask.Field
	found   bool
}

// Interview has no field when every question is answered.
func (s *Session) Interview() (*Interview, error) {
	i := &Interview{session: s}
	if q, _, _ := s.Next(); q != nil {
		i.opened = q.ID
	}
	return i, i.Continue()
}

// Review asks the questions after this one again, with the saved answers picked. Without an
// ID, it starts at the first.
func (s *Session) Review(after string) (*Interview, error) {
	list := s.Questions()
	at := slices.IndexFunc(list, func(q *Question) bool { return q.ID == after }) + 1
	i := &Interview{session: s, again: true}
	if at == len(list) {
		return i, nil
	}
	return i, i.ask(list[at].ID)
}

// Change asks one question again. The old answer stays until the new one is saved.
func (s *Session) Change(id string) (*Interview, error) {
	i := &Interview{session: s, one: true}
	return i, i.ask(id)
}

// Field returns nil when the interview is over, or when the user should first look at what
// was found in their files.
func (i *Interview) Field() *ask.Field { return i.field }

// Found says that the user's files answered more, which the user should see first.
func (i *Interview) Found() bool { return i.found }

// Continue goes on to the next open question, also after the findings answered some.
func (i *Interview) Continue() error {
	i.found = false
	if q := i.following(); q != nil {
		return i.ask(q.ID)
	}
	i.field = nil
	return nil
}

func (i *Interview) following() *Question {
	if !i.again {
		q, _, _ := i.session.Next()
		return q
	}
	list := i.session.Questions()
	if at := i.place(list) + 1; at < len(list) {
		return list[at]
	}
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
	i.field = f
	return true
}

func (i *Interview) Take(values []string) error {
	if err := i.field.Check(values); err != nil {
		return err
	}
	i.guide.Take(values)
	if i.next() {
		return nil
	}
	return i.save()
}

func (i *Interview) save() error {
	if err := i.session.Save(i.guide); err != nil {
		if i.guide.Back() { // one field only, so the values before it stay
			i.next()
		}
		return err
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

// Asked is the question on the screen, or the last one.
func (i *Interview) Asked() string {
	if i.guide == nil {
		return ""
	}
	return i.guide.question.ID
}

// AsksAI says that the choice of the AI comes after the questions.
func (i *Interview) AsksAI() bool { return !i.one && (i.again || i.session.p.AI.Use == "") }

func (i *Interview) place(list []*Question) int {
	return slices.IndexFunc(list, func(q *Question) bool { return q.ID == i.Asked() })
}

// Stage is a part of the setup, with how many of its questions are behind the user.
type Stage struct {
	Name string `json:"name"`
	At   int    `json:"at"`
	Of   int    `json:"of"`
}

// Stages has none for a single question.
func (i *Interview) Stages() []Stage {
	if i.one {
		return nil
	}
	var out []Stage
	list := i.session.Questions()
	here := i.place(list)
	if i.field == nil && !i.found {
		here = len(list)
	}
	for at, q := range list {
		if len(out) == 0 || out[len(out)-1].Name != string(q.Group) {
			out = append(out, Stage{Name: string(q.Group)})
		}
		stage := &out[len(out)-1]
		stage.Of++
		if at < here {
			stage.At++
		}
		if i.found && at == here {
			stage.At++
			stage.Of++
		}
	}
	if i.AsksAI() {
		out = append(out, Stage{Name: "AI", Of: 1})
	}
	return out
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
