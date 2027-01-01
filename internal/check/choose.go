package check

import (
	"slices"

	"github.com/DalyChouikh/jobproof/internal/ask"
	"github.com/DalyChouikh/jobproof/internal/profile"
)

const (
	noAI       = "nobody"
	everyCheck = "always"
	whenAsked  = "asked"
)

// Choosing is what the questions about the AI need from a screen.
type Choosing struct {
	Programs []Program
	Saved    profile.AI
	Save     func(profile.AI) error
	SetUp    func(Program) // shows how to get a program that isn't ready
	Try      func(AI)      // nil asks no question about it
}

// AskAI asks which AI reads the jobs, with which model, and when.
func AskAI(c Choosing) []ask.Question {
	var by *AI
	return []ask.Question{
		{
			Field: func() *ask.Field { return c.whichAI() },
			Take: func(v []string) error {
				by = nil
				if v[0] == noAI {
					return c.Save(UseNone(c.Saved))
				}
				i := slices.IndexFunc(c.Programs, func(p Program) bool { return p.ID() == v[0] })
				if p := c.Programs[i]; p.State == Missing || p.State == SignedOut {
					c.SetUp(p)
				} else {
					by = &p.AI
				}
				return nil
			},
		},
		{
			Field: func() *ask.Field {
				if by == nil || len(by.Models()) < 2 {
					return nil
				}
				return by.AskModel()
			},
			Take: func(v []string) error {
				by.Model = ModelNamed(by.Agent, v[0])
				return nil
			},
		},
		{
			Field: func() *ask.Field {
				if by == nil {
					return nil
				}
				when := whenAsked
				if c.Saved.Always {
					when = everyCheck
				}
				return &ask.Field{
					Ask: "When should " + by.Label() + " read a job?", Hint: by.Caution(), Picked: []string{when},
					Options: []ask.Option{{Value: whenAsked, Label: "Only when I ask for it"}, {Value: everyCheck, Label: "After every check"}},
				}
			},
			Take: func(v []string) error { return c.Save(Use(c.Saved, *by, v[0] == everyCheck)) },
		},
		{
			Field: func() *ask.Field {
				if by == nil || c.Try == nil {
					return nil
				}
				return &ask.Field{
					Ask:     "Shall I test " + by.Label() + "?",
					Options: []ask.Option{{Value: ask.Yes, Label: "Yes, with one short question"}, {Value: ask.No, Label: "No"}},
				}
			},
			Take: func(v []string) error {
				if v[0] == ask.Yes {
					c.Try(*by)
				}
				return nil
			},
		},
	}
}

// LabelOf names the AI that the user chose, also when it's gone from this computer.
func LabelOf(agents []Agent, ai profile.AI) string {
	for _, a := range agents {
		if a.ID() == ai.Use {
			return With(a, ai.Models[a.ID()]).Label()
		}
	}
	return ai.Use
}

func (c Choosing) whichAI() *ask.Field {
	f := &ask.Field{
		Ask: "Which AI should read the jobs?", Picked: []string{c.Saved.Use},
		Hint: "For a check, it gets the text of the ad and nothing about you, under your own account.",
	}
	for _, p := range c.Programs {
		label := p.Label() + "  " + p.State.String()
		if p.State == Missing {
			label = p.Name() + "  " + p.State.String() + ". Needs: " + p.Setup().Needs
		}
		f.Options = append(f.Options, ask.Option{Value: p.ID(), Label: label})
	}
	f.Options = append(f.Options, ask.Option{Value: noAI, Label: "No AI, only quick checks"})
	return f
}

func (a AI) AskModel() *ask.Field {
	f := &ask.Field{Ask: "Which model should " + a.Name() + " use?", Picked: []string{a.Model.ID}}
	for _, m := range newestFirst(a.WithOwnModel()) {
		label := m.Name
		switch {
		case m.Usual && m.About != "":
			label += "  Suggested. " + m.About
		case m.Usual:
			label += "  Suggested"
		case m.About != "":
			label += "  " + m.About
		}
		f.Options = append(f.Options, ask.Option{Value: m.ID, Label: label})
	}
	return f
}
