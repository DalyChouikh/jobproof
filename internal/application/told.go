package application

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/ask"
	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/setup"
)

// Told is one thing that the user told jobproof, and can change.
type Told struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Ask    string `json:"ask"`
	Answer string `json:"answer"`
	Brief  string `json:"brief"` // empty when it isn't set
}

// Section is a part of the profile.
type Section struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Rows []Told `json:"rows"`
}

// What the setup doesn't ask for.
const (
	ToldAI      = "ai" // has a screen of its own
	toldContact = "contact"
	toldSample  = "sample"
	toldFolder  = "folder"
)

// Told lists the answers of the setup, and what else jobproof knows about the user.
func (d *Desk) Told(s *setup.Session) ([]Section, error) {
	folder, err := d.Folder()
	if err != nil {
		return nil, err
	}
	answers := map[string]setup.Line{}
	for _, line := range s.Summary() {
		answers[line.ID] = line
	}
	rows := map[setup.Group][]Told{}
	for _, q := range s.Questions() {
		a := answers[q.ID]
		rows[q.Group] = append(rows[q.Group], Told{q.ID, q.Name, q.Ask, cmp.Or(a.Sentence, "Nothing"), a.Brief})
	}
	p := s.Profile()
	reads := Told{ToldAI, "AI", "Which AI should read the jobs, and with which model?", d.whoReads(p.AI), check.LabelOf(d.Agents, p.AI)}
	reads.Brief = cmp.Or(reads.Brief, "None")
	return []Section{
		{"job", string(setup.Wanted), rows[setup.Wanted]},
		{"you", string(setup.You), append(rows[setup.You],
			Told{toldContact, "Name and contact", "What goes on top of your letters and resumes?", contactSentence(p.Contact), p.Contact.Name})},
		{"papers", "Resumes and letters", append(rows[setup.Papers],
			Told{toldSample, "Your own writing", "A text you wrote yourself, for drafts that sound like you", sampleSentence(p.Sample), sampleShort(p.Sample)},
			Told{toldFolder, "Saved in", "Where do your letters and resumes go?", folder, folder})},
		{ToldAI, "AI", []Told{reads}},
	}, nil
}

// AskAgain returns the questions behind something that the setup doesn't ask for, or nil.
func (d *Desk) AskAgain(id string, p *profile.Profile) ([]ask.Question, error) {
	switch id {
	case toldContact:
		reach := d.Reach(p)
		return []ask.Question{d.AskName(p, reach, true), d.AskReach(p, reach, true)}, nil
	case toldSample:
		return d.AskSample(p.Sample), nil
	case toldFolder:
		folder, err := d.Folder()
		return d.AskFolder(folder), err
	}
	return nil, nil
}

func (d *Desk) whoReads(ai profile.AI) string {
	switch name := check.LabelOf(d.Agents, ai); {
	case ai.Use == "":
		return "Nobody, only quick checks."
	case ai.Always:
		return name + " reads every job you check."
	default:
		return name + " reads a job when you ask for it."
	}
}

func contactSentence(c profile.Contact) string {
	if c.Name == "" && c.Reach == "" {
		return "Nothing yet. I ask when a letter or a resume needs it."
	}
	return strings.Trim(c.Name+profile.Between+c.Reach, profile.Between)
}

const sampleShown = 48 // characters

func sampleSentence(saved string) string { return cmp.Or(sampleShort(saved), "None") }

func sampleShort(saved string) string {
	if saved == "" {
		return ""
	}
	text := strings.Join(strings.Fields(saved), " ")
	if r := []rune(text); len(r) > sampleShown {
		text = string(r[:sampleShown-1]) + "…"
	}
	return "“" + text + "”"
}

// AskToRead asks which AI may read the resumes, because their text leaves the computer
// with it. It asks once more when there is something to know about that AI.
func (d *Desk) AskToRead(p *profile.Profile, read func(check.AI)) []ask.Question {
	no := ask.Option{Value: ask.No, Label: "No, keep the resume on this computer"}
	installed := d.Readers(p)
	var by *check.AI
	return []ask.Question{
		{
			Field: func() *ask.Field {
				f := &ask.Field{
					Ask: "May an AI read your resume?", Options: []ask.Option{no},
					Hint: "The AI gets its whole text, with your name and contact, under your own account. I keep only what is in the file word for word.",
				}
				for _, a := range installed {
					f.Options = append(f.Options, ask.Option{Value: a.ID(), Label: "Yes, " + a.Label()})
				}
				return f
			},
			Take: func(v []string) error {
				i := slices.IndexFunc(installed, func(a check.AI) bool { return a.ID() == v[0] })
				if by = nil; i < 0 {
					if v[0] == ask.No {
						return nil
					}
					return fmt.Errorf("I don't know the AI %q", v[0])
				}
				if by = &installed[i]; by.Caution() == "" {
					read(*by)
				}
				return nil
			},
		},
		{
			Field: func() *ask.Field {
				if by == nil || by.Caution() == "" {
					return nil
				}
				return &ask.Field{
					Ask: "Let " + by.Label() + " read your resume?", Hint: by.Caution(),
					Options: []ask.Option{no, {Value: ask.Yes, Label: "Yes, go on"}},
				}
			},
			Take: func(v []string) error {
				if v[0] == ask.Yes {
					read(*by)
				}
				return nil
			},
		},
	}
}

// Readers are the AIs on this computer, each with the model that the user chose for it.
func (d *Desk) Readers(p *profile.Profile) []check.AI {
	return check.Installed(d.Agents, p.AI.Models)
}
