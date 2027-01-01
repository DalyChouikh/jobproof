package check

import (
	"slices"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/ask"
	"github.com/DalyChouikh/jobproof/internal/profile"
)

const (
	noAI       = "nobody"
	everyCheck = "always"
	whenAsked  = "asked"
)

// AskAI asks which AI reads the jobs, with which model, and when.
func AskAI(agents []Agent, saved profile.AI, save func(profile.AI) error) []ask.Question {
	var by *AI
	return []ask.Question{
		{
			Field: func() *ask.Field { return whichAI(agents, saved) },
			Take: func(v []string) (err error) {
				if by = nil; v[0] == noAI {
					return save(profile.AI{Models: saved.Models})
				}
				by, err = Choose(agents, v[0], saved.Models)
				return err
			},
		},
		{
			Field: func() *ask.Field {
				if by == nil || len(by.Models()) == 0 {
					return nil
				}
				return by.askModel()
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
				if saved.Always {
					when = everyCheck
				}
				return &ask.Field{
					Ask: "When should " + by.Label() + " read a job?", Hint: by.Caution(), Picked: []string{when},
					Options: []ask.Option{{Value: whenAsked, Label: "Only when I ask for it"}, {Value: everyCheck, Label: "After every check"}},
				}
			},
			Take: func(v []string) error {
				ai := Remember(saved, *by)
				ai.Use, ai.Always = by.ID(), v[0] == everyCheck
				return save(ai)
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

func whichAI(agents []Agent, saved profile.AI) *ask.Field {
	f := &ask.Field{Ask: "Which AI should read the jobs?", Picked: []string{saved.Use}}
	f.Hint = "I start the program you already use, under your own account. For a check I send it the text of the ad and nothing about you. Fixed rules still make the decision."
	for _, x := range Installed(agents, saved.Models) {
		f.Options = append(f.Options, ask.Option{Value: x.ID(), Label: x.Label()})
	}
	if len(f.Options) == 0 {
		f.Ask, f.Hint = "I found no AI on this computer", "Quick checks work without one. For full checks, install one of these and sign in there once."
	}
	var missing []string
	for _, a := range agents {
		if !a.Installed() {
			missing = append(missing, a.Name())
		}
	}
	if len(missing) > 0 {
		f.Hint += " Not found: " + strings.Join(missing, ", ") + "."
	}
	f.Options = append(f.Options, ask.Option{Value: noAI, Label: "No AI, only quick checks"})
	return f
}

func (a *AI) askModel() *ask.Field {
	f := &ask.Field{
		Ask: "Which model should " + a.Name() + " use?", Picked: []string{a.Model.ID},
		Hint: "The first one is what I suggest. If your plan or your version of " + a.Name() + " doesn't have it, I tell you, and you can choose another one here.",
	}
	for _, m := range a.Models() {
		f.Options = append(f.Options, ask.Option{Value: m.ID, Label: m.Name})
	}
	if !slices.ContainsFunc(f.Options, func(o ask.Option) bool { return o.Value == a.Model.ID }) {
		f.Options = append(f.Options, ask.Option{Value: a.Model.ID, Label: a.Model.Name})
	}
	return f
}
