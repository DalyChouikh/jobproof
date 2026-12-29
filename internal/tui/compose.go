package tui

import (
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/DalyChouikh/jobproof/internal/application"
	"github.com/DalyChouikh/jobproof/internal/career"
	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/setup"
	"github.com/DalyChouikh/jobproof/internal/writing"
)

const (
	byMe    = "me"
	inTheAd = "ad"
	byName  = "name"
)

// asker is a prompt or a box.
type asker interface {
	update(tea.Msg) (values []string, done bool)
	escape() bool
	view(width, height int) string
	keys() []key.Binding
}

// question returns nil when there is nothing to ask.
type question struct {
	ask  func() asker
	take func(values []string) error
}

// asking goes through questions one by one, and back with esc.
type asking struct {
	asker
	questions []question
	at        int
}

// step moves on or back to a question that has something to ask. It returns false
// when there is none.
func (a *asking) step(by int) bool {
	for i := a.at + by; i >= 0 && i < len(a.questions); i += by {
		if x := a.questions[i].ask(); x != nil {
			a.asker, a.at = x, i
			return true
		}
	}
	return false
}

func (a *asking) begin() bool {
	a.at = -1
	return a.step(1)
}

// answer returns finished after the last question, and back before the first one.
func (a *asking) answer(msg tea.Msg) (finished, back bool, err error) {
	if isEscape(msg) {
		if a.asker.escape() {
			return false, false, nil
		}
		return false, !a.step(-1), nil
	}
	values, done := a.asker.update(msg)
	if !done {
		return false, false, nil
	}
	if err := a.questions[a.at].take(values); err != nil {
		return false, false, err
	}
	return !a.step(1), false, nil
}

func (a *asking) keys() []key.Binding { return append(a.asker.keys(), bind("esc", "back", "esc")) }

// compose asks what only the user knows, then opens the text.
type compose struct {
	env   Env
	look  *look
	file  *application.Case
	order writing.Order
	by    *check.AI // nil when the user writes
	asking
}

func newCompose(env Env, l *look, c *application.Case, o writing.Order) *compose {
	x := &compose{env: env, look: l, file: c, order: o}
	if x.order.Language == "" {
		x.order.Language = c.Language
	}
	x.questions = slices.Concat(contact(env, l, c.Profile, c.Reach(), false, false), x.language(), x.about(), x.words())
	x.begin()
	return x
}

func (x *compose) line(f setup.Field, value *string) question {
	return question{
		ask: func() asker {
			f := f
			f.Picked = []string{*value}
			return newBox(x.look, &f, false)
		},
		take: func(v []string) error {
			*value = v[0]
			return nil
		},
	}
}

// language is only a question when the ad isn't in English.
func (x *compose) language() []question {
	if x.file.Language == writing.English {
		return nil
	}
	return []question{{
		ask: func() asker {
			var options []setup.Option
			for _, l := range writing.Languages {
				label := l
				if l == x.file.Language {
					label += ", like the ad"
				}
				options = append(options, setup.Option{Value: l, Label: label})
			}
			return newPrompt(x.look, &setup.Field{Ask: "In which language?", Options: options, Picked: []string{x.order.Language}})
		},
		take: func(v []string) error {
			if v[0] != x.order.Language {
				x.order.Language, x.order.Questions = v[0], nil
			}
			return nil
		},
	}}
}

func (x *compose) about() []question {
	switch x.order.Kind {
	case writing.Answer:
		return []question{
			x.line(setup.Field{Ask: "What does the form ask?", Hint: "Paste the question as it is.", Example: "Tell us about a project you are proud of."}, &x.order.Question),
			x.limit(),
		}
	case writing.Email:
		return []question{x.line(setup.Field{Ask: "What is the email about?", Example: "They asked for my transcript, and I get it next week."}, &x.order.Question)}
	case writing.Letter:
		return []question{x.line(setup.Field{Ask: "Why do you want this job?", Hint: "One true reason in your own words: a task in the ad, the field, the place. You can write in any language, and leave it empty to add it later.", Example: "I take the bus every day, so planning routes is something I think about anyway.", Optional: true}, &x.order.Why)}
	case writing.Question:
		return []question{x.openPoints()}
	}
	return nil
}

func (x *compose) limit() question {
	shown := ""
	switch l := x.order.Limit; {
	case l.Words > 0:
		shown = strconv.Itoa(l.Words) + " words"
	case l.Characters > 0:
		shown = strconv.Itoa(l.Characters) + " characters"
	}
	return question{
		ask: func() asker {
			return newPrompt(x.look, &setup.Field{Ask: "How long may the answer be?", Hint: "Leave it empty if the form doesn't say.", Example: "250 words, or 1000 characters", Optional: true, Picked: []string{shown}})
		},
		take: func(v []string) error {
			limit, err := writing.ParseLimit(v[0])
			if err == nil {
				x.order.Limit, shown = limit, v[0]
			}
			return err
		},
	}
}

func (x *compose) openPoints() question {
	return question{
		ask: func() asker {
			all := x.file.Questions(x.order.Language)
			picked := x.order.Questions
			if picked == nil {
				picked = x.file.FirstQuestions(x.order.Language)
			}
			f := &setup.Field{Ask: "What do you want to ask them?", Hint: "The ad doesn't say these things. I picked what decides if you can apply. The rest can wait until they answer.", Many: true, Add: true, Picked: picked}
			for _, q := range append(slices.Clone(all), picked...) {
				if !slices.ContainsFunc(f.Options, func(o setup.Option) bool { return o.Value == q }) {
					f.Options = append(f.Options, setup.Option{Value: q, Label: q})
				}
			}
			return newPrompt(x.look, f)
		},
		take: func(v []string) error {
			x.order.Questions = v
			return nil
		},
	}
}

// whoReads offers the contact person of the ad, and the greeting for when nobody is named.
func (x *compose) whoReads() []question {
	person := x.file.Person()
	picked := inTheAd
	switch {
	case x.order.To != "" && x.order.To != person:
		picked = byName
	case person == "":
		picked = nobody
	}
	return []question{
		{
			ask: func() asker {
				f := &setup.Field{Ask: "Who reads it?", Hint: "A name is best. Look for one in the ad or on the page of the team.", Picked: []string{picked}}
				if person != "" {
					f.Hint = "The ad names this contact. Check that it's the right person."
					f.Options = []setup.Option{{Value: inTheAd, Label: person}}
				}
				f.Options = append(f.Options,
					setup.Option{Value: nobody, Label: "I don't know a name  “" + writing.Greeting(x.order.Kind, x.order.Language, x.file.Posting.Company) + "”"},
					setup.Option{Value: byName, Label: "I know the name"})
				return newPrompt(x.look, f)
			},
			take: func(v []string) error {
				switch picked = v[0]; picked {
				case inTheAd:
					x.order.To = person
				case nobody:
					x.order.To = ""
				}
				return nil
			},
		},
		{
			ask: func() asker {
				if picked != byName {
					return nil
				}
				return newPrompt(x.look, &setup.Field{Ask: "What is their name?", Hint: "As you would greet them.", Example: "Ms Weber", Picked: []string{x.order.To}})
			},
			take: func(v []string) error {
				x.order.To = v[0]
				return nil
			},
		},
	}
}

func (x *compose) words() []question {
	own := func(ask, hint, example string, optional bool) question {
		return x.line(setup.Field{Ask: ask, Hint: hint, Example: example, Optional: optional}, &x.order.Own)
	}
	switch x.order.Kind {
	case writing.Letter:
		return slices.Concat([]question{x.use(), own("What should they know that your resume doesn't say?", "What was hard, what you decided, what came of it. Rough words are fine. Leave it empty if there is nothing.", "Nobody could stop working while I moved the reports, so I did it table by table.", true)}, x.whoReads(), []question{x.writer()})
	case writing.Answer:
		return []question{x.use(), own("What do you want to say?", "In your own words, as rough as you like. What you leave out here, nobody makes up.", "The bus never came on time, so I counted for a month.", true), x.writer()}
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
func (x *compose) use() question {
	return question{
		ask: func() asker {
			proofs := x.file.Proofs()
			if len(proofs) == 0 {
				return nil
			}
			picked := x.order.Use
			if picked == nil {
				picked = writing.Suggested(proofs)
			}
			return newPrompt(x.look, &setup.Field{Ask: "What do you want to talk about?", Hint: "Two are enough. The rest is in your resume.", Many: true, Options: entries(x.file), Picked: picked})
		},
		take: func(v []string) error {
			x.order.Use = v
			return nil
		},
	}
}

func entries(c *application.Case) []setup.Option {
	var out []setup.Option
	for _, p := range c.Proofs() {
		label := oneLine(p.Name())
		if len(p.Skills) > 0 {
			label += "  shows " + strings.Join(p.Skills, ", ")
		} else if p.Kind != career.Job {
			label += "  " + string(p.Kind)
		}
		if !slices.ContainsFunc(out, func(o setup.Option) bool { return o.Value == p.Name() }) {
			out = append(out, setup.Option{Value: p.Name(), Label: label})
		}
	}
	return out
}

func (x *compose) writer() question {
	return question{
		ask: func() asker {
			options := []setup.Option{{Value: byMe, Label: "I do. Show me my facts and where to start"}}
			picked, caution := byMe, ""
			for _, a := range check.Installed(x.env.Agents, x.file.Profile.AI.Models) {
				options = append(options, setup.Option{Value: a.ID(), Label: a.Label() + ", from what I said here"})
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
			return newPrompt(x.look, &setup.Field{Ask: "Who writes the first draft?", Hint: hint, Options: options, Picked: []string{picked}})
		},
		take: func(v []string) (err error) {
			x.by = nil
			if v[0] != byMe {
				x.by, err = check.Choose(x.env.Agents, v[0], x.file.Profile.AI.Models)
			}
			return err
		},
	}
}

func (x *compose) start() tea.Cmd { return nil }

func (x *compose) update(msg tea.Msg) tea.Cmd {
	switch msg.(type) {
	case tea.KeyPressMsg, tea.PasteMsg:
	default:
		return nil
	}
	finished, back, err := x.answer(msg)
	switch {
	case err != nil:
		return fail(err)
	case back:
		return leave("")
	case finished:
		return replace(newOrder(x.env, x.look, x.file, x.order, x.by))
	}
	return nil
}
