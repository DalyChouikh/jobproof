package application

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/ask"
	"github.com/DalyChouikh/jobproof/internal/profile"
)

// AskName asks for what goes under a letter. Without again, it leaves out what the user
// has told already.
func (d *Desk) AskName(p *profile.Profile, reach Reach, again bool) ask.Question {
	had := p.Contact.Name
	return ask.Question{
		Field: func() *ask.Field {
			if had != "" && !again {
				return nil
			}
			name := p.Contact.Name
			if name == "" {
				name = reach.Name
			}
			return &ask.Field{Ask: "What is your name?", Hint: "It goes at the end of your letters and on top of a resume. I keep it on this computer and give it to no AI.", Example: "Sami Ben Ali", Picked: []string{name}}
		},
		Take: func(v []string) error {
			p.Contact.Name = v[0]
			return d.SaveContact(p.Contact)
		},
	}
}

// AskReach asks for what goes next to the name.
func (d *Desk) AskReach(p *profile.Profile, reach Reach, again bool) ask.Question {
	had := p.Contact.Reach
	return ask.Question{
		Field: func() *ask.Field {
			if had != "" && !again {
				return nil
			}
			f := &ask.Field{Ask: "How can they reach you?", Hint: "This goes next to your name. No AI gets it. Your resume says these: leave out what you don't want there, and type what is missing.", Many: true, Add: true, Picked: ways(p.Contact)}
			if len(f.Picked) == 0 {
				f.Picked = slices.Clone(reach.Ways)
			}
			if len(reach.Ways) == 0 {
				f.Hint = "This goes next to your name. No AI gets it. Type your email and press enter, then a phone number or a town if you like."
			}
			for _, w := range reach.Ways {
				f.Options = append(f.Options, ask.Option{Value: w, Label: w})
			}
			return f
		},
		Take: func(v []string) error {
			v = slices.Clone(v)
			slices.SortStableFunc(v, func(a, b string) int { return placeIn(reach.Ways, a) - placeIn(reach.Ways, b) })
			p.Contact.Reach = strings.Join(v, profile.Between)
			return d.SaveContact(p.Contact)
		},
	}
}

func ways(c profile.Contact) []string {
	if c.Reach == "" {
		return nil
	}
	return strings.Split(c.Reach, profile.Between)
}

// placeIn puts what isn't in the list behind it.
func placeIn(list []string, x string) int {
	if i := slices.Index(list, x); i >= 0 {
		return i
	}
	return len(list)
}

const (
	usualFolder = "usual"
	spareFolder = "spare"
	ownFolder   = "own"
)

// folderLabel keeps the end of a long path, because that is where two folders differ.
func folderLabel(name, path string) string {
	const column, room = 16, 58
	if r := []rune(path); len(r) > room {
		path = "…" + string(r[len(r)-room+1:])
	}
	return fmt.Sprintf("%-*s%s", column, name, path)
}

// AskFolder asks where letters and resumes go.
func (d *Desk) AskFolder(now string) []ask.Question {
	picked := usualFolder
	return []ask.Question{
		{
			Field: func() *ask.Field {
				f := &ask.Field{Ask: "Where do your letters and resumes go?", Hint: "If Windows blocks a folder, choose another one here, or allow jobproof under “Controlled folder access” in Windows Security.", Options: []ask.Option{{Value: usualFolder, Label: folderLabel("The usual one", d.Files)}}}
				if d.Spare != "" && d.Spare != d.Files {
					f.Options = append(f.Options, ask.Option{Value: spareFolder, Label: folderLabel("In your home", d.Spare)})
				}
				label := "Another folder"
				switch now {
				case d.Files:
				case d.Spare:
					picked = spareFolder
				default:
					picked, label = ownFolder, folderLabel(label, now)
				}
				f.Options = append(f.Options, ask.Option{Value: ownFolder, Label: label})
				f.Picked = []string{picked}
				return f
			},
			Take: func(v []string) error {
				switch picked = v[0]; picked {
				case usualFolder:
					return d.ChooseFolder("")
				case spareFolder:
					return d.ChooseFolder(d.Spare)
				}
				return nil
			},
		},
		{
			Field: func() *ask.Field {
				if picked != ownFolder {
					return nil
				}
				return &ask.Field{Ask: "Which folder?", Hint: "I make it if it isn't there.", Input: ask.Folder, Example: filepath.Join(filepath.Dir(d.Files), "Applications")}
			},
			Take: func(v []string) error { return d.ChooseFolder(v[0]) },
		},
	}
}

const (
	pasteOwn = "paste"
	fromFile = "file"
	forgetIt = "forget"
)

// AskSample asks for a text that the user wrote on their own.
func (d *Desk) AskSample(saved string) []ask.Question {
	how := ""
	return []ask.Question{
		{
			Field: func() *ask.Field {
				f := &ask.Field{Ask: "Do you have a text that you wrote yourself?", Hint: "An old letter, a message or a post, without help from an AI. Your AI reads it to write the way you do. It takes no fact from it, and I send it only together with a draft that you ask for.", Options: []ask.Option{{Value: pasteOwn, Label: "Paste or type it"}, {Value: fromFile, Label: "Take it from a file"}}, Picked: []string{how}}
				if saved != "" {
					f.Ask, f.Options[0].Label = "What about the text of your own?", "See it and change it"
					f.Options = append(f.Options, ask.Option{Value: forgetIt, Label: "Forget it"})
				}
				return f
			},
			Take: func(v []string) error {
				if how = v[0]; how == forgetIt {
					return d.SaveSample("")
				}
				return nil
			},
		},
		{
			Field: func() *ask.Field {
				switch how {
				case pasteOwn:
					return &ask.Field{Ask: "Your own text", Hint: "Take out names and numbers that an AI shouldn't see.", Input: ask.Pages, Picked: []string{saved}}
				case fromFile:
					return &ask.Field{Ask: "Which file is it?", Hint: "PDF, Word, OpenDocument or text.", Input: ask.File, Example: "~/Documents/Letter 2025.docx"}
				}
				return nil
			},
			Take: func(v []string) error {
				if how == fromFile {
					return d.SampleFrom(v[0])
				}
				return d.SaveSample(v[0])
			},
		},
	}
}
