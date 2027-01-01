package application

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/ask"
	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/resume"
	"github.com/DalyChouikh/jobproof/internal/when"
	"github.com/DalyChouikh/jobproof/internal/writing"
)

// What to do about the resume for a job.
const (
	Done     = "done"
	MakeOne  = "make"
	OpenOwn  = "own"
	OpenPDF  = "pdf"
	OpenWord = "word"
	RemoveIt = "remove"
)

// What to do about a headline and a summary that somebody wrote.
const (
	UseTop      = "use"
	ChangeTop   = "change"
	WriteAgain  = "another"
	LeaveTopOut = Nobody
)

const (
	fromOwn  = "from-own"  // the headline and summary of the user's own file
	fromLast = "from-last" // of the resume made before
	onePage  = "1"
	twoPages = "2"
)

const topHint = "The headline in the first line, then an empty line, then the summary: three lines at most."

// tailoring asks what goes into a resume for one job.
type tailoring struct {
	*Flow
	choice resume.Choice
	by     string // writes the headline and the summary: an AI, or ByMe
	last   resume.Choice
	top    *Piece
	over   bool // the user's own changes in the last one may go
	opens  bool
	desk   *Desk
	file   *Case
}

// Tailor goes from which resume to send to the files of one for this job. It offers to
// open files only where that works.
func (d *Desk) Tailor(c *Case, opens bool) *Flow {
	t := &tailoring{choice: c.Choice(), opens: opens, desk: d, file: c}
	t.last = t.choice
	questions := ask.InOrder(d.AskName(c.Profile, c.Reach(), false), d.AskReach(c.Profile, c.Reach(), false), t.entries(), t.skills(), t.pages(), t.askTop())
	t.Flow = &Flow{questions: questions, finish: t.fillTop, before: func() { t.whether(MakeOne) }, own: func() *OwnFile { return c.OwnResume }, mine: c.ResumePath}
	t.whether("")
	return t.Flow
}

// whether asks what to do about the resume for this job.
func (t *tailoring) whether(picked string) {
	field := t.file.whether(t.opens)
	field.Picked = []string{picked}
	t.ask(field, func(value string) error {
		switch value {
		case MakeOne:
			if own := t.file.OwnResume; own != nil && own.Changed() && !t.over {
				t.replaceMine(func() error {
					t.side = nil
					return nil
				}, func() { t.whether(MakeOne) })
				return nil
			}
			t.side = nil
		case RemoveIt:
			back := func() { t.whether(RemoveIt) }
			t.sure(t.file.OwnResume.askRemove(), t.remove, back, back)
		default:
			t.end("")
		}
		return nil
	}, nil)
}

func (t *tailoring) remove() error {
	err := t.desk.RemoveResume(t.file, true)
	if err == nil {
		t.end("Removed the resume for this job.")
	}
	return err
}

// replaceMine protects what the user wrote into the file that jobproof made.
func (t *tailoring) replaceMine(yes func() error, back func()) {
	t.sure(askOver("Make a new one in its place?"), func() error {
		t.over = true
		return yes()
	}, back, back)
}

// resumeNote says which resume this job has or needs.
func (c *Case) resumeNote() string {
	if m := c.OwnResume; m != nil {
		return "You made one for this job on " + when.InWords(m.Day()) + ": " + m.Name()
	}
	return c.Need.Why
}

func (c *Case) whether(opens bool) *ask.Field {
	if c.OwnResume != nil {
		return c.aboutOwn(opens)
	}
	n := c.Need
	f := &ask.Field{Ask: "Send " + n.Send, Hint: n.Why, Options: []ask.Option{{Value: Done, Label: "Good, I send that one"}, {Value: MakeOne, Label: "Make one for this job anyway"}}}
	if n.Needed {
		f.Ask = "Make a resume for this job?"
		f.Options = []ask.Option{{Value: MakeOne, Label: "Yes, from the lines of my own resume"}, {Value: Done, Label: "No, I change my own file"}}
	}
	if len(c.Profile.Career) == 0 {
		f.Ask, f.Hint = "I know no job, project or study of yours yet", n.Why+" Add your resume in your profile first. Then I can pick the lines that fit a job."
		f.Options = []ask.Option{{Value: Done, Label: "Back"}}
	}
	if opens && c.ResumePath != "" {
		f.Options = append(f.Options, ask.Option{Value: OpenOwn, Label: "Open my own file"})
	}
	return f
}

func (c *Case) aboutOwn(opens bool) *ask.Field {
	own := c.OwnResume
	f := &ask.Field{Ask: "You have a resume for this job", Hint: c.resumeNote(), Options: []ask.Option{{Value: Done, Label: "Good, I send that one"}}}
	if own.Changed() {
		f.Hint += ". You changed it yourself since then."
	}
	if opens {
		f.Options = append(f.Options, openMade(own.PDF)...)
	}
	f.Options = append(f.Options, ask.Option{Value: MakeOne, Label: "Make a new one in its place"}, ask.Option{Value: RemoveIt, Label: "Remove it"})
	return f
}

func (t *tailoring) entries() ask.Question {
	return ask.Question{
		Field: func() *ask.Field {
			hint := "I picked what fits this job best. Each line stays as you wrote it."
			if n := t.file.Need.Send; n != "" {
				hint = "I keep the order and the headings of " + n + ", and picked what fits this job best. Each line stays as you wrote it."
			}
			return &ask.Field{Ask: "What goes in?", Hint: hint, Many: true, Options: entries(t.file), Picked: t.choice.Entries}
		},
		Take: func(v []string) error {
			t.choice.Entries = v
			return nil
		},
	}
}

func (t *tailoring) skills() ask.Question {
	return ask.Question{
		Field: func() *ask.Field {
			all := t.file.Plan().Skills()
			if len(all) == 0 {
				return nil
			}
			f := &ask.Field{Ask: "Which skills do you show?", Hint: "Leave out what you wouldn't want a question about.", Many: true, Optional: true, Picked: t.choice.Skills}
			for _, s := range all {
				label := s
				if slices.Contains(t.file.Need.Absent, s) {
					label += "  the ad names it, and it isn't in " + t.file.Need.Send
				}
				f.Options = append(f.Options, ask.Option{Value: s, Label: label})
			}
			return f
		},
		Take: func(v []string) error {
			t.choice.Skills = v
			return nil
		},
	}
}

func (t *tailoring) pages() ask.Question {
	return ask.Question{
		Field: func() *ask.Field {
			picked := twoPages
			if t.choice.Pages == 1 {
				picked = onePage
			}
			return &ask.Field{Ask: "How long may it be?", Hint: "What fits this job least goes first when there is no room.", Options: []ask.Option{{Value: twoPages, Label: "Two pages at most"}, {Value: onePage, Label: "One page"}}, Picked: []string{picked}}
		},
		Take: func(v []string) error {
			t.choice.Pages = resume.MostPages
			if v[0] == onePage {
				t.choice.Pages = 1
			}
			return nil
		},
	}
}

// top asks for the headline and the summary, the only words that aren't the user's lines.
func (t *tailoring) askTop() ask.Question {
	return ask.Question{
		Field: func() *ask.Field {
			own := t.file.Plan().Sheet
			f := &ask.Field{Ask: "What stands on top?", Hint: "A headline and two or three lines about you, for this one job."}
			add := func(value, label string) { f.Options = append(f.Options, ask.Option{Value: value, Label: label}) }
			ais := check.Installed(t.desk.Agents, t.file.Profile.AI.Models)
			picked, caution := Nobody, ""
			for _, a := range ais {
				add(a.ID(), a.Label()+" writes them for this job")
				if a.ID() == t.file.Profile.AI.Use {
					picked, caution = a.ID(), " "+a.Caution()
				}
			}
			if own.Headline+own.Summary != "" {
				add(fromOwn, "Those of "+t.file.Need.Send)
				if picked == Nobody {
					picked = fromOwn
				}
			}
			if t.last.Headline+t.last.Summary != "" && (t.last.Headline != own.Headline || t.last.Summary != own.Summary) {
				add(fromLast, "Those of the resume I made before")
				picked = fromLast
			}
			add(ByMe, "I write them myself")
			add(Nobody, "Nothing")
			if len(ais) > 0 {
				f.Hint += " An AI gets the ad and the facts of what you picked, not your name or your contact. I check what it writes, and you see it before it goes in." + caution
			}
			if t.by != "" {
				picked = t.by
			}
			f.Picked = []string{picked}
			return f
		},
		Take: func(v []string) error {
			t.by = v[0]
			return nil
		},
	}
}

// fillTop gets the headline and the summary the way the user wants them.
func (t *tailoring) fillTop() error {
	own, c := t.file.Plan().Sheet, &t.choice
	c.Headline, c.Summary, c.TopBy, c.Confirmed = "", "", "", nil
	switch t.by {
	case Nobody:
	case fromOwn:
		c.Headline, c.Summary = own.Headline, own.Summary
	case fromLast:
		c.Headline, c.Summary, c.TopBy, c.Confirmed = t.last.Headline, t.last.Summary, t.last.TopBy, t.last.Confirmed
	case ByMe:
		if t.top == nil {
			start := *c
			start.Headline, start.Summary = own.Headline, own.Summary
			t.top = t.file.TopPiece(start)
		}
		t.changeTop(t.Flow.last)
		return nil
	default:
		return t.draftTop()
	}
	t.make()
	return nil
}

func (t *tailoring) draftTop() error {
	by, err := check.Choose(t.desk.Agents, t.by, t.file.Profile.AI.Models)
	if err != nil {
		return err
	}
	order := t.file.Top(t.choice)
	t.work(Task{Says: by.Label() + " is writing a headline and a summary", Hint: aiNeedsAWhile, By: by.Label()}, func(ctx context.Context) (func() error, error) {
		p, err := t.file.Draft(ctx, order, by)
		return func() error { return t.review(p, "") }, err
	})
	return nil
}

// review asks for a yes to a headline and a summary, after the check looked at them.
func (t *tailoring) review(p *Piece, picked string) error {
	found, err := t.file.Check(p)
	if err != nil {
		return err
	}
	t.top = p
	field := t.askYes(found)
	field.Picked = []string{picked}
	t.ask(field, func(value string) error {
		switch value {
		case ChangeTop:
			t.changeTop(func() { _ = t.review(p, ChangeTop) })
			return nil
		case WriteAgain:
			return t.draftTop()
		case LeaveTopOut:
			t.by = Nobody
			return t.fillTop()
		}
		for _, f := range writing.Fixes(found) {
			p.Confirm(f.Words)
		}
		t.choice = p.WithTop(t.choice)
		t.make()
		return nil
	}, t.Flow.last)
	t.Top = &Top{p, found}
	return nil
}

func (t *tailoring) askYes(found []writing.Finding) *ask.Field {
	use, change := ask.Option{Value: UseTop, Label: "Yes, use it"}, ask.Option{Value: ChangeTop, Label: "Change it"}
	f := &ask.Field{Ask: "Is that right?", Options: []ask.Option{use, change}}
	if writing.ToFix(found) > 0 {
		use.Label = "All of it is true, use it"
		f.Ask, f.Hint = "What now?", "I can't find this in what you told me. Use it only if you could prove it in an interview."
		f.Options = []ask.Option{change, use}
	}
	if t.by != ByMe {
		f.Options = append(f.Options, ask.Option{Value: WriteAgain, Label: "Let the AI write it again"})
	}
	f.Options = append(f.Options, ask.Option{Value: LeaveTopOut, Label: "Leave both out"})
	return f
}

func (t *tailoring) changeTop(back func()) {
	before := t.top
	t.ask(&ask.Field{Ask: "Your headline and your summary", Hint: topHint, Input: ask.Pages, Picked: []string{strings.TrimSpace(before.Text)}}, func(text string) error {
		p := *before
		p.Text = strings.TrimSpace(text)
		return t.review(&p, "")
	}, back)
}

func (t *tailoring) make() {
	t.work(Task{Says: "Making your resume"}, func(ctx context.Context) (func() error, error) {
		made, err := t.desk.Resume(ctx, t.file, t.choice, t.over)
		if errors.Is(err, ErrChanged) {
			return func() error {
				t.replaceMine(func() error {
					t.make()
					return nil
				}, t.Flow.last)
				return nil
			}, nil
		}
		return func() error {
			t.show(&Files{made, t.ready(), writing.UserTips(writing.Summary)}, t.opens)
			return nil
		}, err
	})
}

// ready says who wrote what in the finished resume.
func (t *tailoring) ready() string {
	if t.choice.TopBy != "" {
		return "Your resume for this job is ready. " + t.choice.TopBy + " wrote the headline and the summary, and every other line is your own."
	}
	return "Your resume for this job is ready. Every line is your own."
}

func askOver(question string) *ask.Field {
	return ask.Sure(question, "You changed the Word file yourself after I made it. Your changes are gone then.", "No, keep my file", "Yes, my changes may go")
}

func (f *OwnFile) askRemove() *ask.Field {
	hint := "This deletes " + f.both() + "."
	if f.Changed() {
		hint += " You changed the Word file yourself, and your changes are gone then."
	}
	return ask.Sure("Remove the resume for this job?", hint, "No, keep it", "Yes, delete the files")
}

// both names the Word file and its PDF.
func (f *OwnFile) both() string {
	if f.PDF == "" {
		return f.Name()
	}
	return f.Name() + " and its PDF"
}
