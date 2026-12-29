package tui

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/DalyChouikh/jobproof/internal/application"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/setup"
)

// few asks one or two things on a screen of their own.
type few struct{ asking }

func newFew(questions []question) *few {
	f := &few{asking{questions: questions}}
	f.begin()
	return f
}

func (f *few) start() tea.Cmd { return nil }

func (f *few) update(msg tea.Msg) tea.Cmd {
	switch msg.(type) {
	case tea.KeyPressMsg, tea.PasteMsg:
	default:
		return nil
	}
	finished, back, err := f.answer(msg)
	switch {
	case err != nil:
		return fail(err)
	case back:
		return leave("")
	case finished:
		return leave("Saved.")
	}
	return nil
}

// contact asks for what goes under a letter and on top of a resume. Without again, it
// leaves out what the user has told already.
func contact(env Env, l *look, p *profile.Profile, reach application.Reach, withReach, again bool) []question {
	had := p.Contact
	save := func(change func(*profile.Contact)) error {
		change(&p.Contact)
		return env.Desk.SaveContact(p.Contact)
	}
	list := []question{{
		ask: func() asker {
			if had.Name != "" && !again {
				return nil
			}
			name := p.Contact.Name
			if name == "" {
				name = reach.Name
			}
			return newPrompt(l, &setup.Field{Ask: "What is your name?", Hint: "It goes at the end of your letters and on top of a resume. I keep it on this computer and give it to no AI.", Example: "Sami Ben Ali", Picked: []string{name}})
		},
		take: func(v []string) error { return save(func(x *profile.Contact) { x.Name = v[0] }) },
	}}
	if !withReach {
		return list
	}
	return append(list, question{
		ask: func() asker {
			if had.Reach != "" && !again {
				return nil
			}
			f := &setup.Field{Ask: "How can they reach you?", Hint: "This goes next to your name. No AI gets it. Your resume says these: leave out what you don't want there, and type what is missing.", Many: true, Add: true, Picked: ways(p.Contact)}
			if len(f.Picked) == 0 {
				f.Picked = slices.Clone(reach.Ways)
			}
			if len(reach.Ways) == 0 {
				f.Hint = "This goes next to your name. No AI gets it. Type your email and press enter, then a phone number or a town if you like."
			}
			for _, w := range reach.Ways {
				f.Options = append(f.Options, setup.Option{Value: w, Label: w})
			}
			return newPrompt(l, f)
		},
		take: func(v []string) error {
			v = slices.Clone(v)
			slices.SortStableFunc(v, func(a, b string) int { return placeIn(reach.Ways, a) - placeIn(reach.Ways, b) })
			return save(func(x *profile.Contact) { x.Reach = strings.Join(v, profile.Between) })
		},
	})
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

func contactSentence(c profile.Contact) string {
	if s := joined(c.Name, c.Reach); s != "" {
		return s
	}
	return "Nothing yet. I ask when a letter or a resume needs it."
}

const (
	usualFolder = "usual"
	spareFolder = "spare"
	ownFolder   = "own"
)

// folder asks where letters and resumes go.
// folderLabel keeps the end of a long path, because that is where two folders differ.
func folderLabel(name, path string) string {
	const column, room = 16, 58
	if hidden := ansi.StringWidth(path) - room; hidden > 0 {
		path = ansi.TruncateLeft(path, hidden+1, "…")
	}
	return fmt.Sprintf("%-*s%s", column, name, path)
}

func folder(env Env, l *look, now string) []question {
	picked := usualFolder
	return []question{
		{
			ask: func() asker {
				f := &setup.Field{Ask: "Where do your letters and resumes go?", Hint: "If Windows blocks a folder, choose another one here, or allow jobproof under “Controlled folder access” in Windows Security.", Options: []setup.Option{{Value: usualFolder, Label: folderLabel("The usual one", env.Desk.Files)}}}
				if env.Desk.Spare != "" && env.Desk.Spare != env.Desk.Files {
					f.Options = append(f.Options, setup.Option{Value: spareFolder, Label: folderLabel("In your home", env.Desk.Spare)})
				}
				label := "Another folder"
				switch now {
				case env.Desk.Files:
				case env.Desk.Spare:
					picked = spareFolder
				default:
					picked, label = ownFolder, folderLabel(label, now)
				}
				f.Options = append(f.Options, setup.Option{Value: ownFolder, Label: label})
				f.Picked = []string{picked}
				return newPrompt(l, f)
			},
			take: func(v []string) error {
				switch picked = v[0]; picked {
				case usualFolder:
					return env.Desk.ChooseFolder("")
				case spareFolder:
					return env.Desk.ChooseFolder(env.Desk.Spare)
				}
				return nil
			},
		},
		{
			ask: func() asker {
				if picked != ownFolder {
					return nil
				}
				return newPrompt(l, &setup.Field{Ask: "Which folder?", Hint: "You can drag the folder into this window. I make it if it isn't there.", Example: filepath.Join(filepath.Dir(env.Desk.Files), "Applications")})
			},
			take: func(v []string) error { return env.Desk.ChooseFolder(v[0]) },
		},
	}
}

const (
	pasteOwn = "paste"
	fromFile = "file"
	forgetIt = "forget"
)

// sample asks for a text that the user wrote on their own.
func sample(env Env, l *look, saved string) []question {
	how := ""
	return []question{
		{
			ask: func() asker {
				f := &setup.Field{Ask: "Do you have a text that you wrote yourself?", Hint: "An old letter, a message or a post, without help from an AI. Your AI reads it to write the way you do. It takes no fact from it, and I send it only together with a draft that you ask for.", Options: []setup.Option{{Value: pasteOwn, Label: "Paste or type it"}, {Value: fromFile, Label: "Take it from a file"}}, Picked: []string{how}}
				if saved != "" {
					f.Ask, f.Options[0].Label = "What about the text of your own?", "See it and change it"
					f.Options = append(f.Options, setup.Option{Value: forgetIt, Label: "Forget it"})
				}
				return newPrompt(l, f)
			},
			take: func(v []string) error {
				if how = v[0]; how == forgetIt {
					return env.Desk.SaveSample("")
				}
				return nil
			},
		},
		{
			ask: func() asker {
				switch how {
				case pasteOwn:
					return newBox(l, &setup.Field{Ask: "Your own text", Hint: "Take out names and numbers that an AI shouldn't see.", Picked: []string{saved}}, true)
				case fromFile:
					return newPrompt(l, &setup.Field{Ask: "What is its path?", Hint: "You can drag the file into this window. PDF, Word, OpenDocument or text.", Example: "~/Documents/Letter 2025.docx"})
				}
				return nil
			},
			take: func(v []string) error {
				if how == fromFile {
					return env.Desk.SampleFrom(v[0])
				}
				return env.Desk.SaveSample(v[0])
			},
		},
	}
}

func sampleSentence(saved string) string {
	if saved == "" {
		return "None. With a text of your own, a draft sounds more like you."
	}
	return "“" + short(oneLine(saved), nameColumn*4) + "”"
}
