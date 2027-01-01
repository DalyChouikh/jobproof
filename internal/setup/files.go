package setup

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/DalyChouikh/jobproof/internal/ask"
	"github.com/DalyChouikh/jobproof/internal/career"
	"github.com/DalyChouikh/jobproof/internal/document"
	"github.com/DalyChouikh/jobproof/internal/place"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/terms"
	"github.com/DalyChouikh/jobproof/internal/when"
)

const (
	keepFiles  = "keep"
	findFile   = "find"
	giveFile   = "give"
	noFile     = "none"
	fileDate   = time.RFC3339
	fileColumn = 34
)

type files struct {
	Paths []string `json:"paths"`

	resumes []profile.Resume
	found   []resumeFile
}

type resumeFile struct {
	document.Document
	career.Found
}

var noResume = regexp.MustCompile(`(?i)^\s*(no|none|nothing|non|nein|aucun|i (?:don['’]t|do not) have (?:one|any|a resume)|no resume)\b[\s.!]*$`)

func (a *files) read(text string, _ time.Time) error {
	if noResume.MatchString(text) {
		return nil
	}
	if document.Reads(text) && !strings.Contains(strings.TrimSpace(text), "\n") {
		if _, err := document.Read(text); err == nil { // a comma can be a part of the name
			a.Paths = []string{text}
			return nil
		}
	}
	a.Paths = regexp.MustCompile(`\s*[,;\n]\s*`).Split(strings.TrimSpace(text), -1)
	if a.Paths[0] == "" {
		return errors.New("give the path of your resume, or say none")
	}
	return nil
}

// check reads the files, so that an answer with a file that can't be read is refused.
func (a *files) check() error {
	var paths []string
	a.found, a.resumes = nil, nil
	for _, p := range a.Paths {
		d, err := document.Read(p)
		if err != nil {
			return err
		}
		if slices.Contains(paths, d.Path) {
			continue
		}
		paths = append(paths, d.Path)
		a.found = append(a.found, resumeFile{Document: d})
	}
	a.Paths = paths
	return nil
}

func (a *files) interpret(now time.Time) {
	for i, f := range a.found {
		name := f.Name()
		if slices.ContainsFunc(a.found[:i], func(o resumeFile) bool { return o.File == name }) {
			name = filepath.Join(filepath.Base(filepath.Dir(f.Path)), name)
		}
		a.found[i].Found = career.Read(name, f.Text, f.Document.Links, now)
	}
}

func (a *files) sentence() string {
	if len(a.found)+len(a.resumes) == 0 {
		return "You have no resume file."
	}
	var names []string
	for _, r := range a.resumes {
		switch d, err := document.Date(r.Path); {
		case r.Path == "":
			names = append(names, r.Name)
		case err != nil:
			names = append(names, r.Path+" (I can't find it any more)")
		case d.Format(fileDate) != r.Date:
			names = append(names, r.Path+" (changed since I read it)")
		default:
			names = append(names, r.Path)
		}
	}
	for _, f := range a.found {
		names = append(names, f.Name())
	}
	return "Your resume: " + strings.Join(names, ", ") + "."
}

func (a *files) save(p *profile.Profile) {
	var list []profile.Resume
	for _, f := range a.found {
		r := profile.Resume{Name: f.File, Path: f.Path, Area: generalArea, Skills: slices.Concat(f.Skills, f.Mentioned), Reader: career.Version}
		if d, err := document.Date(f.Path); err == nil {
			r.Date = d.Format(fileDate)
		}
		if len(a.found) > 1 {
			if areas := terms.AreasIn(strings.NewReplacer("_", " ", "-", " ", ".", " ").Replace(f.Name())); len(areas) == 1 {
				r.Area = areas[0]
			}
		}
		if i := slices.IndexFunc(p.Resumes, func(o profile.Resume) bool { return o.Path == f.Path }); i >= 0 {
			r.Area = p.Resumes[i].Area
		}
		list = append(list, r)
	}
	p.Resumes = list
}

// sameFiles leaves the resumes as they are, also one that was moved since.
type sameFiles struct{ files }

func (*sameFiles) check() error          { return nil }
func (*sameFiles) save(*profile.Profile) {}

func filesPlan(p *profile.Profile) plan {
	first := ask.Field{
		Ask: "Where is your resume?", Hint: "I read it on this computer. PDF, Word, OpenDocument or text.",
		Options: []ask.Option{{Value: findFile, Label: "Find it for me, by file name, in Desktop, Documents and Downloads"}, {Value: giveFile, Label: "I'll show you the file"}, {Value: noFile, Label: "I have no resume file"}},
	}
	same := &sameFiles{files{resumes: p.Resumes}}
	if len(p.Resumes) > 0 {
		first.Ask, first.Picked = "Which resume should I use?", []string{keepFiles}
		first.Options = append([]ask.Option{{Value: keepFiles, Label: "Keep " + same.brief()}}, first.Options...)
	}
	var have []string
	for _, r := range p.Resumes {
		have = append(have, r.Path)
	}
	have = filled(have...)
	var options []ask.Option
	searched := false
	return plan{
		field: func(got [][]string) *ask.Field {
			switch {
			case len(got) == 0:
				return &first
			case len(got) > 1 || got[0][0] == noFile || got[0][0] == keepFiles:
				return nil
			case got[0][0] == giveFile:
				return &ask.Field{Ask: "Which file is it?", Input: ask.File, Many: true, Add: true, Picked: have}
			}
			if !searched {
				options, searched = found(document.Find()), true
			}
			f := &ask.Field{Ask: "Which of these are your resumes?", Input: ask.File, Options: options, Many: true, Add: true, Picked: have}
			if len(options) == 0 {
				f.Ask, f.Hint = "I found no file that is named like a resume", "Show me the file instead."
			}
			return f
		},
		answer: func(got [][]string) answer {
			switch got[0][0] {
			case keepFiles:
				return same
			case noFile:
				return &files{}
			}
			return &files{Paths: got[1]}
		},
	}
}

func found(list []document.Candidate) []ask.Option {
	options := make([]ask.Option, len(list))
	for i, c := range list {
		options[i] = ask.Option{Value: c.Path, Label: fmt.Sprintf("%-*s  %s, %s", fileColumn, filepath.Base(c.Path), c.Modified.Format(when.Shown), filepath.Base(filepath.Dir(c.Path)))}
	}
	return options
}

type resumes struct {
	Resumes []profile.Resume `json:"resumes"`
	have    []profile.Resume
}

func (a *resumes) read(text string, _ time.Time) error {
	parts := regexp.MustCompile(`\s*[,;\n]\s*`).Split(strings.TrimSpace(text), -1)
	if len(parts) != len(a.have) {
		return fmt.Errorf("name one kind of work for each of the %d resumes, in their order, with commas between them", len(a.have))
	}
	for i, p := range parts {
		areas := terms.FindAreas(p)
		if len(areas) != 1 {
			return fmt.Errorf("I don't know the kind of work %q; use one of %s", p, areaIDs())
		}
		a.Resumes = append(a.Resumes, profile.Resume{Name: a.have[i].Name, Area: areas[0]})
	}
	return nil
}

func (a *resumes) check() error {
	if len(a.Resumes) == 0 {
		return errors.New("say which kind of work each resume is for")
	}
	for i, r := range a.Resumes {
		if terms.AreaLabel(r.Area) == r.Area {
			return fmt.Errorf("%q isn't a kind of work I know for the resume %q", r.Area, r.Name)
		}
		if j := slices.IndexFunc(a.have, func(h profile.Resume) bool { return h.Name == r.Name }); j >= 0 {
			a.Resumes[i] = a.have[j]
			a.Resumes[i].Area = r.Area
		} else if len(a.have) > 0 {
			return fmt.Errorf("there is no resume named %q", r.Name)
		}
	}
	return nil
}

func (a *resumes) sentence() string {
	var l []string
	for _, r := range a.Resumes {
		if r.Area == generalArea {
			l = append(l, r.Name+" for any job")
			continue
		}
		l = append(l, r.Name+" for "+terms.AreaLabel(r.Area))
	}
	return "You send " + place.Join(l, "and") + "."
}

func (a *resumes) save(p *profile.Profile) { p.Resumes = a.Resumes }

func resumesPlan(p *profile.Profile) plan {
	options := []ask.Option{{Value: generalArea, Label: "Any job"}}
	for _, a := range terms.Areas {
		if a.ID != generalArea {
			options = append(options, ask.Option{Value: a.ID, Label: a.Label})
		}
	}
	return plan{
		field: func(got [][]string) *ask.Field {
			if len(got) == len(p.Resumes) {
				return nil
			}
			r := p.Resumes[len(got)]
			return &ask.Field{Ask: "Which kind of work is " + r.Name + " for?", Options: options, Picked: []string{r.Area}}
		},
		answer: func(got [][]string) answer {
			a := &resumes{have: p.Resumes}
			for i, r := range p.Resumes {
				a.Resumes = append(a.Resumes, profile.Resume{Name: r.Name, Area: got[i][0]})
			}
			return a
		},
	}
}
