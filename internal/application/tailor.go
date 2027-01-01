package application

import (
	"slices"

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

// Tailoring asks what goes into a resume for one job. Its first question is what to do
// at all, with one of the values above.
type Tailoring struct {
	*ask.Questions
	Choice resume.Choice
	By     string // writes the headline and the summary: an AI, or ByMe
	last   resume.Choice
	desk   *Desk
	file   *Case
}

// Tailor offers to open files only where that works.
func (d *Desk) Tailor(c *Case, opens bool) *Tailoring {
	t := &Tailoring{Choice: c.Choice(), desk: d, file: c}
	t.last = t.Choice
	whether := ask.Question{Field: func() *ask.Field { return c.whether(opens) }, Take: func([]string) error { return nil }}
	t.Questions = ask.InOrder(whether, d.AskName(c.Profile, c.Reach(), false), d.AskReach(c.Profile, c.Reach(), false), t.entries(), t.skills(), t.pages(), t.top())
	return t
}

// ResumeNote says which resume this job has or needs.
func (c *Case) ResumeNote() string {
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
	f := &ask.Field{Ask: "You have a resume for this job", Hint: c.ResumeNote(), Options: []ask.Option{{Value: Done, Label: "Good, I send that one"}}}
	if own.Changed {
		f.Hint += ". You changed it yourself since then."
	}
	if opens {
		if own.PDF != "" {
			f.Options = append(f.Options, ask.Option{Value: OpenPDF, Label: "Look at the PDF"})
		}
		f.Options = append(f.Options, ask.Option{Value: OpenWord, Label: "Change it in Word"})
	}
	f.Options = append(f.Options, ask.Option{Value: MakeOne, Label: "Make a new one in its place"}, ask.Option{Value: RemoveIt, Label: "Remove it"})
	return f
}

func (t *Tailoring) entries() ask.Question {
	return ask.Question{
		Field: func() *ask.Field {
			hint := "I picked what fits this job best. Each line stays as you wrote it."
			if n := t.file.Need.Send; n != "" {
				hint = "I keep the order and the headings of " + n + ", and picked what fits this job best. Each line stays as you wrote it."
			}
			return &ask.Field{Ask: "What goes in?", Hint: hint, Many: true, Options: entries(t.file), Picked: t.Choice.Entries}
		},
		Take: func(v []string) error {
			t.Choice.Entries = v
			return nil
		},
	}
}

func (t *Tailoring) skills() ask.Question {
	return ask.Question{
		Field: func() *ask.Field {
			all := t.file.Plan().Skills()
			if len(all) == 0 {
				return nil
			}
			f := &ask.Field{Ask: "Which skills do you show?", Hint: "Leave out what you wouldn't want a question about.", Many: true, Optional: true, Picked: t.Choice.Skills}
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
			t.Choice.Skills = v
			return nil
		},
	}
}

func (t *Tailoring) pages() ask.Question {
	return ask.Question{
		Field: func() *ask.Field {
			picked := twoPages
			if t.Choice.Pages == 1 {
				picked = onePage
			}
			return &ask.Field{Ask: "How long may it be?", Hint: "What fits this job least goes first when there is no room.", Options: []ask.Option{{Value: twoPages, Label: "Two pages at most"}, {Value: onePage, Label: "One page"}}, Picked: []string{picked}}
		},
		Take: func(v []string) error {
			t.Choice.Pages = resume.MostPages
			if v[0] == onePage {
				t.Choice.Pages = 1
			}
			return nil
		},
	}
}

// top asks for the headline and the summary, the only words that aren't the user's lines.
func (t *Tailoring) top() ask.Question {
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
			if t.By != "" {
				picked = t.By
			}
			f.Picked = []string{picked}
			return f
		},
		Take: func(v []string) error {
			t.By = v[0]
			return nil
		},
	}
}

// Fill puts a headline and a summary in that are written already. It returns false when
// an AI or the user has to write them first.
func (t *Tailoring) Fill() bool {
	own, c := t.file.Plan().Sheet, &t.Choice
	c.Headline, c.Summary, c.TopBy, c.Confirmed = "", "", "", nil
	switch t.By {
	case Nobody:
	case fromOwn:
		c.Headline, c.Summary = own.Headline, own.Summary
	case fromLast:
		c.Headline, c.Summary, c.TopBy, c.Confirmed = t.last.Headline, t.last.Summary, t.last.TopBy, t.last.Confirmed
	default:
		return false
	}
	return true
}

// OwnTop is where the user starts to write a headline and a summary.
func (t *Tailoring) OwnTop() *Piece {
	start, own := t.Choice, t.file.Plan().Sheet
	start.Headline, start.Summary = own.Headline, own.Summary
	return t.file.TopPiece(start)
}

// AskTop asks for a yes to a headline and a summary, after the check looked at them.
func (t *Tailoring) AskTop(found []writing.Finding) *ask.Field {
	use, change := ask.Option{Value: UseTop, Label: "Yes, use it"}, ask.Option{Value: ChangeTop, Label: "Change it"}
	f := &ask.Field{Ask: "Is that right?", Options: []ask.Option{use, change}}
	if writing.ToFix(found) > 0 {
		use.Label = "All of it is true, use it"
		f.Ask, f.Hint = "What now?", "I can't find this in what you told me. Use it only if you could prove it in an interview."
		f.Options = []ask.Option{change, use}
	}
	if t.By != ByMe {
		f.Options = append(f.Options, ask.Option{Value: WriteAgain, Label: "Let the AI write it again"})
	}
	f.Options = append(f.Options, ask.Option{Value: LeaveTopOut, Label: "Leave both out"})
	return f
}

// UseTop takes them, with the user's word for what the check couldn't prove.
func (t *Tailoring) UseTop(top *Piece, found []writing.Finding) {
	for _, f := range writing.Fixes(found) {
		top.Confirm(f.Words)
	}
	t.Choice = top.WithTop(t.Choice)
}

// Ready says who wrote what in the finished resume.
func (t *Tailoring) Ready() string {
	if t.Choice.TopBy != "" {
		return "Your resume for this job is ready. " + t.Choice.TopBy + " wrote the headline and the summary, and every other line is your own."
	}
	return "Your resume for this job is ready. Every line is your own."
}

// AskOver protects what the user wrote into a file that jobproof made.
func AskOver(question string) *ask.Field {
	return ask.Sure(question, "You changed the Word file yourself after I made it. Your changes are gone then.", "No, keep my file", "Yes, my changes may go")
}

func (f *OwnFile) AskRemove() *ask.Field {
	hint := "This deletes " + f.Both() + "."
	if f.Changed {
		hint += " You changed the Word file yourself, and your changes are gone then."
	}
	return ask.Sure("Remove the resume for this job?", hint, "No, keep it", "Yes, delete the files")
}

// Both names the Word file and its PDF.
func (f *OwnFile) Both() string {
	if f.PDF == "" {
		return f.Name()
	}
	return f.Name() + " and its PDF"
}
