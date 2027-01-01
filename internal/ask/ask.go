// Package ask holds questions as data, so that every interface asks the same ones.
package ask

import (
	"errors"
	"slices"
	"strings"
)

// Option has a Label that may go on after two spaces, with words that only explain it.
type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
	Act   Act    `json:"act,omitempty"`
}

// Act is what an option does when it isn't one of the things to choose from.
type Act string

const (
	Adds    Act = "add"
	Removes Act = "remove"
	Ends    Act = "end"
)

// Input is what a typed answer looks like.
type Input string

const (
	Line   Input = ""
	Box    Input = "box"   // a few lines without line breaks
	Pages  Input = "pages" // as many lines as the user wants
	File   Input = "file"
	Folder Input = "folder"
)

// Field is one thing to pick or to type.
type Field struct {
	Ask      string   `json:"ask"`
	Hint     string   `json:"hint,omitempty"`
	Options  []Option `json:"options,omitempty"` // none: the answer is typed
	Many     bool     `json:"many,omitempty"`
	Optional bool     `json:"optional,omitempty"`
	Add      bool     `json:"add,omitempty"`    // values outside Options are welcome
	Picked   []string `json:"picked,omitempty"` // the answer so far
	Example  string   `json:"example,omitempty"`
	Input    Input    `json:"input,omitempty"`

	Alias func(string) string `json:"-"` // the value that another name stands for
}

func (f *Field) Typed() bool { return len(f.Options) == 0 && !f.Many }

// Matching puts an option known by another name first ("USA", "k8s"), then the
// labels that start with the query, then those that contain it.
func (f *Field) Matching(query string) []Option {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return f.Options
	}
	alias := ""
	if f.Alias != nil {
		alias = f.Alias(query)
	}
	var named, starts, contains []Option
	for _, o := range f.Options {
		label := strings.ToLower(o.Label)
		switch {
		case o.Value == alias || label == query:
			named = append(named, o)
		case strings.HasPrefix(label, query):
			starts = append(starts, o)
		case strings.Contains(label, query):
			contains = append(contains, o)
		}
	}
	return slices.Concat(named, starts, contains)
}

// Knows reports whether the text is one of the options, under any of its names.
func (f *Field) Knows(text string) bool {
	text = strings.TrimSpace(text)
	return slices.ContainsFunc(f.Options, func(o Option) bool {
		return strings.EqualFold(o.Label, text) || (f.Alias != nil && f.Alias(text) == o.Value)
	})
}

// Check says what is missing before the values can be taken.
func (f *Field) Check(values []string) error {
	if f.Optional || (len(values) > 0 && strings.TrimSpace(values[0]) != "") {
		return nil
	}
	if f.Typed() {
		return errors.New("type an answer first")
	}
	return errors.New("pick at least one")
}

const (
	Yes = "yes"
	No  = "no"
)

// Sure asks before something is lost, so the safe answer comes first.
func Sure(question, hint, no, yes string) *Field {
	return &Field{Ask: question, Hint: hint, Options: []Option{{Value: No, Label: no}, {Value: Yes, Label: yes}}}
}

// Question is one step of several. Its Field is nil when there is nothing to ask.
type Question struct {
	Field func() *Field
	Take  func(values []string) error
}

// Questions are asked one by one, and back.
type Questions struct {
	list  []Question
	at    int
	field *Field
}

func InOrder(list ...Question) *Questions {
	q := &Questions{list: list, at: -1}
	q.move(1)
	return q
}

// Field returns nil after the last question.
func (q *Questions) Field() *Field { return q.field }

// First is true while nothing was asked before.
func (q *Questions) First() bool {
	return !slices.ContainsFunc(q.list[:min(max(q.at, 0), len(q.list))], func(x Question) bool { return x.Field() != nil })
}

func (q *Questions) Take(values []string) error {
	if err := q.field.Check(values); err != nil {
		return err
	}
	if err := q.list[q.at].Take(values); err != nil {
		return err
	}
	if !q.move(1) {
		q.at, q.field = len(q.list), nil
	}
	return nil
}

// Back returns false when nothing was asked before.
func (q *Questions) Back() bool { return q.move(-1) }

// Last goes to the last question, and keeps the answers before it.
func (q *Questions) Last() bool {
	q.at = len(q.list)
	return q.move(-1)
}

// move stays where it is when there is nothing more to ask in that direction.
func (q *Questions) move(by int) bool {
	for i := q.at + by; i >= 0 && i < len(q.list); i += by {
		if f := q.list[i].Field(); f != nil {
			q.at, q.field = i, f
			return true
		}
	}
	return false
}
