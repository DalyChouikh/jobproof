package application

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/ask"
	"github.com/DalyChouikh/jobproof/internal/career"
	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/when"
	"github.com/DalyChouikh/jobproof/internal/writing"
)

// Who writes, when it isn't an AI.
const (
	ByMe   = "me"
	Nobody = "nobody"
)

const (
	inTheAd = "ad"
	byName  = "name"
)

const aiNeedsAWhile = "This takes about a minute. If the check finds something, the AI gets one more try."

// composing asks what only the user knows, before a text is written.
type composing struct {
	*Flow
	order writing.Order
	by    *check.AI // nil when the user writes
	desk  *Desk
	file  *Case
}

// Compose goes from what only the user knows to a saved text.
func (d *Desk) Compose(c *Case, o writing.Order) *Flow {
	x := &composing{order: o, desk: d, file: c}
	if x.order.Language == "" {
		x.order.Language = c.Language
	}
	questions := slices.Concat([]ask.Question{d.AskName(c.Profile, c.Reach(), false)}, x.language(), x.about(), x.words())
	x.Flow = &Flow{questions: ask.InOrder(questions...), finish: x.write}
	return x.Flow
}

// write starts with the text that is there already, if somebody worked on it.
func (x *composing) write() error {
	old := x.file.Replaces(x.order)
	if old == nil {
		return x.start()
	}
	x.sure(ask.Sure("You have this text already. Replace it?", "The one from "+when.InWords(old.Day())+" is gone then.", "No, keep what I have", "Yes, write a new one"), x.start, func() {
		x.Written = old
		x.end("")
	}, x.last)
	return nil
}

func (x *composing) start() error {
	if x.by == nil {
		p, err := x.file.Start(x.order)
		if err != nil {
			return err
		}
		return x.keep(p)
	}
	x.work(Task{Says: x.by.Label() + " is writing a first draft", Hint: aiNeedsAWhile, By: x.by.Label()}, func(ctx context.Context) (func() error, error) {
		p, err := x.file.Draft(ctx, x.order, x.by)
		return func() error { return x.keep(p) }, err
	})
	return nil
}

// keep saves a text over the one for the same purpose.
func (x *composing) keep(p *Piece) error {
	if old := x.file.Piece(p.Order); old != nil {
		p.ID = old.ID
	}
	if err := x.desk.Save(x.file.Job.ID, p); err != nil {
		return err
	}
	x.file.Keep(p)
	x.Written = p
	x.end("")
	return nil
}

func (x *composing) line(f ask.Field, value *string) ask.Question {
	return ask.Question{
		Field: func() *ask.Field {
			f := f
			f.Input, f.Picked = ask.Box, []string{*value}
			return &f
		},
		Take: func(v []string) error {
			*value = v[0]
			return nil
		},
	}
}

// language is only a question when the ad isn't in English.
func (x *composing) language() []ask.Question {
	if x.file.Language == writing.English {
		return nil
	}
	return []ask.Question{{
		Field: func() *ask.Field {
			var options []ask.Option
			for _, l := range writing.Languages {
				label := l
				if l == x.file.Language {
					label += ", like the ad"
				}
				options = append(options, ask.Option{Value: l, Label: label})
			}
			return &ask.Field{Ask: "In which language?", Options: options, Picked: []string{x.order.Language}}
		},
		Take: func(v []string) error {
			if v[0] != x.order.Language {
				x.order.Language, x.order.Questions = v[0], nil
			}
			return nil
		},
	}}
}

func (x *composing) about() []ask.Question {
	switch x.order.Kind {
	case writing.Answer:
		return []ask.Question{
			x.line(ask.Field{Ask: "What does the form ask?", Hint: "Paste the question as it is.", Example: "Tell us about a project you are proud of."}, &x.order.Question),
			x.limit(),
		}
	case writing.Email:
		return []ask.Question{x.line(ask.Field{Ask: "What is the email about?", Example: "They asked for my transcript, and I get it next week."}, &x.order.Question)}
	case writing.Letter:
		return []ask.Question{x.line(ask.Field{Ask: "Why do you want this job?", Hint: "One true reason in your own words: a task in the ad, the field, the place. You can write in any language, and leave it empty to add it later.", Example: "I take the bus every day, so planning routes is something I think about anyway.", Optional: true}, &x.order.Why)}
	case writing.Question:
		return []ask.Question{x.openPoints()}
	}
	return nil
}

func (x *composing) limit() ask.Question {
	shown := ""
	switch l := x.order.Limit; {
	case l.Words > 0:
		shown = strconv.Itoa(l.Words) + " words"
	case l.Characters > 0:
		shown = strconv.Itoa(l.Characters) + " characters"
	}
	return ask.Question{
		Field: func() *ask.Field {
			return &ask.Field{Ask: "How long may the answer be?", Hint: "Leave it empty if the form doesn't say.", Example: "250 words, or 1000 characters", Optional: true, Picked: []string{shown}}
		},
		Take: func(v []string) error {
			limit, err := writing.ParseLimit(v[0])
			if err == nil {
				x.order.Limit, shown = limit, v[0]
			}
			return err
		},
	}
}

func (x *composing) openPoints() ask.Question {
	return ask.Question{
		Field: func() *ask.Field {
			all := x.file.Questions(x.order.Language)
			picked := x.order.Questions
			if picked == nil {
				picked = x.file.FirstQuestions(x.order.Language)
			}
			f := &ask.Field{Ask: "What do you want to ask them?", Hint: "The ad doesn't say these things. I picked what decides if you can apply. The rest can wait until they answer.", Many: true, Add: true, Picked: picked}
			for _, q := range append(slices.Clone(all), picked...) {
				if !slices.ContainsFunc(f.Options, func(o ask.Option) bool { return o.Value == q }) {
					f.Options = append(f.Options, ask.Option{Value: q, Label: q})
				}
			}
			return f
		},
		Take: func(v []string) error {
			x.order.Questions = v
			return nil
		},
	}
}

// whoReads offers the contact person of the ad, and the greeting for when nobody is named.
func (x *composing) whoReads() []ask.Question {
	person := x.file.Person()
	picked := inTheAd
	switch {
	case x.order.To != "" && x.order.To != person:
		picked = byName
	case person == "":
		picked = Nobody
	}
	return []ask.Question{
		{
			Field: func() *ask.Field {
				f := &ask.Field{Ask: "Who reads it?", Hint: "A name is best. Look for one in the ad or on the page of the team.", Picked: []string{picked}}
				if person != "" {
					f.Hint = "The ad names this contact. Check that it's the right person."
					f.Options = []ask.Option{{Value: inTheAd, Label: person}}
				}
				f.Options = append(f.Options,
					ask.Option{Value: Nobody, Label: "I don't know a name  “" + writing.Greeting(x.order.Kind, x.order.Language, x.file.Posting.Company) + "”"},
					ask.Option{Value: byName, Label: "I know the name"})
				return f
			},
			Take: func(v []string) error {
				switch picked = v[0]; picked {
				case inTheAd:
					x.order.To = person
				case Nobody:
					x.order.To = ""
				}
				return nil
			},
		},
		{
			Field: func() *ask.Field {
				if picked != byName {
					return nil
				}
				return &ask.Field{Ask: "What is their name?", Hint: "As you would greet them.", Example: "Ms Weber", Picked: []string{x.order.To}}
			},
			Take: func(v []string) error {
				x.order.To = v[0]
				return nil
			},
		},
	}
}

func (x *composing) words() []ask.Question {
	own := func(question, hint, example string, optional bool) ask.Question {
		return x.line(ask.Field{Ask: question, Hint: hint, Example: example, Optional: optional}, &x.order.Own)
	}
	switch x.order.Kind {
	case writing.Letter:
		return slices.Concat([]ask.Question{x.use(), own("What should they know that your resume doesn't say?", "What was hard, what you decided, what came of it. Rough words are fine. Leave it empty if there is nothing.", "Nobody could stop working while I moved the reports, so I did it table by table.", true)}, x.whoReads(), []ask.Question{x.writer()})
	case writing.Answer:
		return []ask.Question{x.use(), own("What do you want to say?", "In your own words, as rough as you like. What you leave out here, nobody makes up.", "The bus never came on time, so I counted for a month.", true), x.writer()}
	case writing.Email:
		return append(x.whoReads(), own("What do you want to say?", "In your own words, as rough as you like.", "Is it fine to send it on Friday?", true), x.writer())
	case writing.Thanks:
		return append(x.whoReads(), own("What did you talk about that you liked?", "One thing that you really talked about. This is what makes the email yours.", "I liked how you explained the way you test new routes at night.", false))
	case writing.NewDate:
		return append(x.whoReads(), own("When can you talk to them?", "", "Tuesday or Wednesday, from 9:00 to 16:00", false))
	case writing.Question:
		return x.whoReads()
	}
	return append(x.whoReads(), own("Do you want to add anything?", "One or two sentences of your own. Leave it empty if not.", "", true))
}

// use offers jobs, projects and studies, with those that fit this job first.
func (x *composing) use() ask.Question {
	return ask.Question{
		Field: func() *ask.Field {
			proofs := x.file.Proofs()
			if len(proofs) == 0 {
				return nil
			}
			picked := x.order.Use
			if picked == nil {
				picked = writing.Suggested(proofs)
			}
			return &ask.Field{Ask: "What do you want to talk about?", Hint: "Two are enough. The rest is in your resume.", Many: true, Options: entries(x.file), Picked: picked}
		},
		Take: func(v []string) error {
			x.order.Use = v
			return nil
		},
	}
}

func entries(c *Case) []ask.Option {
	var out []ask.Option
	for _, p := range c.Proofs() {
		label := strings.Join(strings.Fields(p.Name()), " ")
		if len(p.Skills) > 0 {
			label += "  shows " + strings.Join(p.Skills, ", ")
		} else if p.Kind != career.Job {
			label += "  " + string(p.Kind)
		}
		if !slices.ContainsFunc(out, func(o ask.Option) bool { return o.Value == p.Name() }) {
			out = append(out, ask.Option{Value: p.Name(), Label: label})
		}
	}
	return out
}

func (x *composing) writer() ask.Question {
	return ask.Question{
		Field: func() *ask.Field {
			options := []ask.Option{{Value: ByMe, Label: "I do. Show me my facts and where to start"}}
			picked, caution := ByMe, ""
			for _, a := range check.Installed(x.desk.Agents, x.file.Profile.AI.Models) {
				options = append(options, ask.Option{Value: a.ID(), Label: a.Label() + ", from what I said here"})
				if a.ID() == x.file.Profile.AI.Use {
					picked, caution = a.ID(), " "+a.Caution()
				}
			}
			if len(options) == 1 {
				x.by = nil
				return nil
			}
			hint := "An AI gets the ad, your answers here, the jobs and projects you picked, and your school, dates, skills and languages. It doesn't get your name or your contact. I check every sentence, and you finish the text."
			if x.file.Profile.Sample != "" {
				hint += " It also reads your own text, to write the way you do."
			}
			hint += caution
			return &ask.Field{Ask: "Who writes the first draft?", Hint: hint, Options: options, Picked: []string{picked}}
		},
		Take: func(v []string) (err error) {
			x.by = nil
			if v[0] != ByMe {
				x.by, err = check.Choose(x.desk.Agents, v[0], x.file.Profile.AI.Models)
			}
			return err
		},
	}
}
