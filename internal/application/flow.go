package application

import (
	"context"

	"github.com/DalyChouikh/jobproof/internal/ask"
	"github.com/DalyChouikh/jobproof/internal/writing"
)

// Flow goes through the questions for one thing that the application needs, and works in
// between where that takes a while.
type Flow struct {
	Top     *Top   // waits for the user's yes
	Files   *Files // are ready
	Written *Piece // is saved, when it's over
	Said    string // when it's over

	questions *ask.Questions
	before    func()       // goes back from the first question
	finish    func() error // follows the last one
	side      *side
	task      *Task
	once      bool // no other answer would help after an error
	over      bool
	own       func() *OwnFile
	mine      string // the user's own file
}

// Top is a headline and a summary, with what the check found in them.
type Top struct {
	Piece *Piece
	Found []writing.Finding
}

// Files are a letter or a resume that was made.
type Files struct {
	*Made
	Title string
	About string
	Tips  []writing.Tip
}

// side is a question that only comes up because of something.
type side struct {
	field *ask.Field
	take  func(value string) error
	back  func() // nil when nothing was asked before
}

// Task is work that a flow waits for.
type Task struct {
	Says string
	Hint string
	By   string // the AI that works, if it's one
	do   func(ctx context.Context) (taken func() error, err error)
	flow *Flow
}

// Do works apart from the questions, until it's done or ctx ends. What it returns takes the
// result in, also after an error, and belongs to where the questions are asked.
func (t *Task) Do(ctx context.Context) (take func() error) {
	taken, err := t.do(ctx)
	return func() error {
		t.flow.task = nil
		if err == nil {
			err = taken()
		}
		if err != nil {
			t.flow.fail()
		}
		return err
	}
}

// Task returns nil while the flow waits for the user.
func (f *Flow) Task() *Task { return f.task }

// Field returns nil during a task, and when the flow is over.
func (f *Flow) Field() *ask.Field {
	switch {
	case f.over || f.task != nil:
		return nil
	case f.side != nil:
		return f.side.field
	}
	return f.questions.Field()
}

func (f *Flow) First() bool {
	if f.side != nil {
		return f.side.back == nil
	}
	return f.before == nil && f.questions.First()
}

func (f *Flow) Take(values []string) error {
	if f.side != nil {
		if err := f.side.field.Check(values); err != nil {
			return err
		}
		return f.side.take(values[0])
	}
	if err := f.questions.Take(values); err != nil {
		return err
	}
	return f.goOn()
}

// Back returns false when nothing was asked before.
func (f *Flow) Back() bool {
	switch {
	case f.side != nil && f.side.back != nil:
		f.side.back()
	case f.side != nil:
		return false
	case f.questions.Back():
	case f.before != nil:
		f.before()
	default:
		return false
	}
	return true
}

// Opens returns the file that an answer only opens, while its question stays.
func (f *Flow) Opens(values []string) string {
	if f.own == nil || f.side == nil || len(f.side.field.Options) == 0 || len(values) == 0 {
		return ""
	}
	switch own := f.own(); values[0] {
	case OpenOwn:
		return f.mine
	case OpenPDF:
		return own.PDF
	case OpenWord:
		return own.Word
	}
	return ""
}

func (f *Flow) goOn() error {
	if f.questions.Field() != nil {
		return nil
	}
	err := f.finish()
	if err != nil {
		f.fail()
	}
	return err
}

func (f *Flow) fail() {
	if f.once {
		f.end("")
		return
	}
	f.last()
}

// last goes back to the last question, with every answer still there.
func (f *Flow) last() {
	f.side, f.Top = nil, nil
	f.questions.Last()
}

func (f *Flow) ask(field *ask.Field, take func(value string) error, back func()) {
	f.Top, f.side = nil, &side{field, take, back}
}

// sure asks before something is lost.
func (f *Flow) sure(field *ask.Field, yes func() error, no, back func()) {
	f.ask(field, func(value string) error {
		if value == ask.No {
			no()
			return nil
		}
		err := yes()
		if err != nil {
			back()
		}
		return err
	}, back)
}

func (f *Flow) work(t Task, do func(ctx context.Context) (taken func() error, err error)) {
	t.do, t.flow = do, f
	f.Top, f.side, f.task = nil, nil, &t
}

func (f *Flow) end(said string) {
	f.over, f.Said = true, said
}

// show tells where the files are, and offers to open them.
func (f *Flow) show(files *Files, opens bool) {
	q := &ask.Field{Ask: "What now?"}
	if opens {
		q.Options = openMade(files.PDF)
	}
	q.Options = append(q.Options, ask.Option{Value: Done, Label: "Done"})
	f.ask(q, func(string) error {
		f.end("")
		return nil
	}, nil)
	f.Files = files
}

func openMade(pdf string) []ask.Option {
	word := ask.Option{Value: OpenWord, Label: "Change it in Word"}
	if pdf == "" {
		return []ask.Option{word}
	}
	return []ask.Option{{Value: OpenPDF, Label: "Look at the PDF"}, word}
}
