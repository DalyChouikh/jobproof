package cli

import (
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
	return a.showSettings(p, where)
}

func (a *App) changedAI(saved profile.AI, id, model string) (profile.AI, error) {
	if id == none {
		saved.Use, saved.Always = "", false
		return saved, nil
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
	if len(by.Models()) == 0 {
		return saved, fmt.Errorf("choose the model of %s inside the program itself", by.Name())
	}
	return check.Remember(saved, check.With(by.Agent, model)), nil
}

func (a *App) showSettings(p *profile.Profile, folder string) error {
	installed := check.Installed(a.Agents, p.AI.Models)
	if a.json {
		ais := []map[string]any{}
		for _, x := range installed {
			models := []string{}
			for _, m := range x.Models() {
				models = append(models, m.Name)
			}
			ais = append(ais, map[string]any{"id": x.ID(), "name": x.Name(), "model": x.Model.Name, "models": models, "in_use": x.ID() == p.AI.Use})
		}
		return a.write(map[string]any{"ais": ais, "folder": folder, "has_sample": p.Sample != ""})
	}
	fmt.Fprint(a.Out, "\nAI programs on this computer:\n")
	for _, x := range installed {
		sign := " "
		if x.ID() == p.AI.Use {
			sign = a.paint(colors["can_apply"], "✓")
		}
		fmt.Fprintf(a.Out, "  %s %-12s %s\n", sign, x.ID(), x.Label())
		if len(x.Models()) > 0 {
			var names []string
			for _, m := range x.Models() {
				names = append(names, m.Name)
			}
			fmt.Fprintf(a.Out, "      %s\n", a.paint(dim, "Models: "+strings.Join(names, ", ")))
		}
	}
	if len(installed) == 0 {
		fmt.Fprint(a.Out, "  none\n")
	}
	sample := "none. With one, a first draft sounds more like you"
	if p.Sample != "" {
		sample = "saved. Your AI reads it to write the way you do"
	}
	fmt.Fprintf(a.Out, "\nLetters and resumes go to: %s\nA text of your own: %s\n\n%s\n", folder, sample, a.paint(dim, "To change one of them: jobproof help settings"))
	return nil
}
