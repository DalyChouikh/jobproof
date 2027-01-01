package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/profile"
)

const (
	usual = "usual"
	none  = "none"
)

// settings shows or changes what jobproof works with: the AI, the folder and the way the
// user writes.
func (a *App) settings(args []string) error {
	fs := flag.NewFlagSet("settings", flag.ContinueOnError)
	ai, model := fs.String("ai", "", ""), fs.String("model", "", "")
	folder, sample := fs.String("folder", "", ""), fs.String("sample", "", "")
	rest, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(rest) > 0 {
		return usageError{errors.New("say what to change, such as --folder <path>. Run \"jobproof help settings\"")}
	}
	d, err := a.Desk()
	if err != nil {
		return err
	}
	p, err := profile.Load(d.Dir)
	if err != nil {
		return err
	}
	programs := check.Look(context.Background(), a.Agents, p.AI.Models)
	if *ai != "" || *model != "" {
		saved, err := a.changedAI(p.AI, *ai, *model)
		if err != nil {
			return err
		}
		if err := d.SaveAI(saved); err != nil {
			return err
		}
	}
	switch *folder {
	case "":
	case usual:
		err = d.ChooseFolder("")
	default:
		err = d.ChooseFolder(*folder)
	}
	if err != nil {
		return err
	}
	switch *sample {
	case "":
	case none:
		err = d.SaveSample("")
	case "-":
		var b []byte
		if b, err = a.input("-"); err == nil {
			err = d.SaveSample(string(b))
		}
	default:
		err = d.SampleFrom(*sample)
	}
	if err != nil {
		return err
	}
	if p, err = profile.Load(d.Dir); err != nil {
		return err
	}
	where, err := d.Folder()
	if err != nil {
		return err
	}
	return a.showSettings(p, programs, where)
}

func (a *App) changedAI(saved profile.AI, id, model string) (profile.AI, error) {
	if id == none {
		return check.UseNone(saved), nil
	}
	if id == "" {
		id = saved.Use
	}
	by, err := check.Choose(a.Agents, id, saved.Models)
	if err != nil {
		return saved, err
	}
	saved.Use = by.ID()
	if model == "" {
		return saved, nil
	}
	return check.Remember(saved, check.With(by.Agent, model)), nil
}

func (a *App) showSettings(p *profile.Profile, programs []check.Program, folder string) error {
	if a.json {
		ais, more := []map[string]any{}, []map[string]any{}
		for _, x := range programs {
			if x.State == check.Missing {
				more = append(more, map[string]any{"id": x.ID(), "name": x.Name(), "needs": x.Setup().Needs, "steps": x.Setup().Steps(x.State)})
				continue
			}
			ai := check.With(x.Agent, p.AI.Models[x.ID()])
			ais = append(ais, map[string]any{
				"id": ai.ID(), "name": ai.Name(), "state": x.State, "model": ai.Model.Name, "models": modelNames(ai), "in_use": ai.ID() == p.AI.Use,
			})
		}
		return a.write(map[string]any{"ais": ais, "more": more, "folder": folder, "has_sample": p.Sample != ""})
	}
	fmt.Fprint(a.Out, "\nAI programs on this computer:\n")
	here := 0
	for _, x := range programs {
		if x.State == check.Missing {
			continue
		}
		here++
		ai, sign, state := check.With(x.Agent, p.AI.Models[x.ID()]), " ", ""
		if ai.ID() == p.AI.Use {
			sign = a.paint(colors["can_apply"], "✓")
		}
		if x.State == check.SignedOut {
			state = ". " + x.State.String() + ": run " + x.Setup().SignIn
		}
		fmt.Fprintf(a.Out, "  %s %-12s %s%s\n", sign, ai.ID(), ai.Label(), state)
		fmt.Fprintf(a.Out, "      %s\n", a.paint(dim, "Models: "+strings.Join(modelNames(ai), ", ")))
	}
	if here == 0 {
		fmt.Fprint(a.Out, "  none\n")
	}
	if here < len(programs) {
		fmt.Fprint(a.Out, "\nMore that you can install:\n")
		for _, x := range programs[here:] {
			fmt.Fprintf(a.Out, "    %-12s %s. Needs: %s. %s\n", x.ID(), x.Name(), x.Setup().Needs, a.paint(dim, x.Setup().Page))
		}
	}
	sample := "none. With one, a first draft sounds more like you"
	if p.Sample != "" {
		sample = "saved. Your AI reads it to write the way you do"
	}
	fmt.Fprintf(a.Out, "\nLetters and resumes go to: %s\nA text of your own: %s\n\n%s\n", folder, sample, a.paint(dim, "To change one of them: jobproof help settings"))
	return nil
}

func modelNames(ai check.AI) []string {
	var names []string
	for _, m := range ai.Models() {
		names = append(names, m.Name)
	}
	return names
}
