package application

import (
	"fmt"
	"slices"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/ask"
	"github.com/DalyChouikh/jobproof/internal/when"
	"github.com/DalyChouikh/jobproof/internal/writing"
)

var (
	beforeApplying = []writing.Kind{writing.Letter, writing.Answer, writing.Application, writing.Question, writing.Email, writing.FollowUp, writing.Thanks, writing.NewDate, writing.Withdraw, writing.Decline}
	afterApplying  = []writing.Kind{writing.FollowUp, writing.Thanks, writing.NewDate, writing.Answer, writing.Email, writing.Withdraw, writing.Decline, writing.Letter, writing.Application, writing.Question}
)

// Item is one thing that a job can need.
type Item struct {
	Kind  writing.Kind // empty for the resume
	Piece *Piece       // when the text is there already
	Name  string
	Note  string // a few words
	Why   string
	Ready bool // it was made for this job
	Now   bool // this is the moment for it
}

// Items are the resume, what is saved, and all that can be written. What fits the status
// of the job comes first.
func (c *Case) Items() []Item {
	kinds := beforeApplying
	if c.Job.AppliedOn != "" {
		kinds = afterApplying
	}
	var now, later []Item
	for _, k := range kinds {
		saved := false
		for i := range c.Pieces {
			if p := &c.Pieces[i]; p.Order.Kind == k {
				later, saved = append(later, c.saved(p)), true
			}
		}
		if several := k == writing.Answer || k == writing.Email; saved && !several {
			continue
		}
		x := Item{Kind: k, Name: k.Label()}
		if i := slices.IndexFunc(c.Suggestions, func(s Suggestion) bool { return s.Kind == k }); i >= 0 {
			x.Note, x.Why, x.Now = "now", c.Suggestions[i].Why, true
			now = append(now, x)
		} else {
			later = append(later, x)
		}
	}
	return slices.Concat([]Item{c.resumeItem()}, now, later)
}

func (c *Case) resumeItem() Item {
	x := Item{Name: "Resume to send", Note: c.Need.Send, Why: c.resumeNote()}
	switch own := c.OwnResume; {
	case own != nil:
		x.Note, x.Ready = "made "+when.InWords(own.Day()), true
	case c.Need.Needed && c.Job.AppliedOn == "":
		x.Note, x.Now = "one for this job helps", true
	}
	return x
}

func (c *Case) saved(p *Piece) Item {
	x := Item{Kind: p.Order.Kind, Piece: p, Name: p.Order.Kind.Label(), Note: when.InWords(p.Day()), Ready: true}
	if q := strings.Join(strings.Fields(p.Order.Question), " "); q != "" {
		x.Name = "“" + q + "”"
	}
	if found, err := c.Check(p); err == nil {
		x.Note += ", " + Left(found)
	}
	return x
}

// Clean is the state of a text without anything to fix, and ThenSend what comes next.
const (
	Clean    = "Nothing to fix"
	ThenSend = "Read it once more, then send it yourself."
)

// MayAsk names what the ad wants and the user doesn't have, before a text goes out that an
// AI or the user wrote.
func MayAsk(b *writing.Brief) string {
	if len(b.Gaps) == 0 || b.Order.Kind.Ready() {
		return ""
	}
	return "The ad also names " + strings.Join(b.Gaps, ", ") + ", which you don't have. They may ask about it."
}

// Left says how much there is to fix.
func Left(found []writing.Finding) string {
	switch n := writing.ToFix(found); n {
	case 0:
		return "ready"
	case 1:
		return "1 thing to fix"
	default:
		return fmt.Sprintf("%d things to fix", n)
	}
}

// AskRemove asks before a text goes, and a letter with its files.
func (c *Case) AskRemove(p *Piece) *ask.Field {
	hint := "You can't get it back."
	if own := c.OwnLetter; p.Order.Kind == writing.Letter && own != nil {
		hint += " It also deletes " + own.both() + "."
		if own.Changed() {
			hint += " You changed that file yourself."
		}
	}
	return ask.Sure("Remove this text?", hint, "No, keep it", "Yes, remove it")
}
