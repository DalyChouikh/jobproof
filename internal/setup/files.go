package setup

import (
	"cmp"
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
	findFile   = "find"
	giveFile   = "give"
	noFile     = "none"
	done       = "done"
	remove     = "remove"
	readAgain  = "read_again"
	fileDate   = time.RFC3339
	fileColumn = 34
)

type files struct {
	Paths []string `json:"paths"`

	beside  bool // the other resumes stay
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

// interpret gives each file a name that no other resume has.
func (a *files) interpret(now time.Time, others ...profile.Resume) {
	for i, f := range a.found {
		name := f.Name()
		if slices.ContainsFunc(a.found[:i], func(o resumeFile) bool { return o.File == name }) ||
			slices.ContainsFunc(others, func(o profile.Resume) bool { return o.Name == name && o.Path != f.Path }) {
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
		name := resumeKey(r)
		if state := stateOf(r); state != "" {
			name += " (" + state + ")"
		}
		names = append(names, name)
	}
	for _, f := range a.found {
		names = append(names, f.Name())
	}
	return "Your resume: " + strings.Join(names, ", ") + "."
}

func (a *files) save(p *profile.Profile) {
	var list []profile.Resume
	if a.beside {
		list = slices.Clone(p.Resumes)
	}
	several := len(list)+len(a.found) > 1
	for _, f := range a.found {
		r := profile.Resume{Name: f.File, Path: f.Path, Area: generalArea, Skills: slices.Concat(f.Skills, f.Mentioned), Reader: career.Version}
		if d, err := document.Date(f.Path); err == nil {
			r.Date = d.Format(fileDate)
		}
		if several {
			r.Area = areaInName(f.Name(), p.Areas)
		}
		same := func(o profile.Resume) bool { return o.Path == f.Path }
		if i := slices.IndexFunc(p.Resumes, same); i >= 0 {
			r.Area = p.Resumes[i].Area
		}
		if i := slices.IndexFunc(list, same); i >= 0 {
			list[i] = r
		} else {
			list = append(list, r)
		}
	}
	p.Resumes = list
}

// areaInName is what the name of a file says about its kind of work.
func areaInName(name string, wanted []string) string {
	name = strings.NewReplacer("_", " ", "-", " ", ".", " ").Replace(name)
	if areas := append(terms.OwnAreasIn(name, wanted), terms.AreasIn(name)...); len(areas) == 1 {
		return areas[0]
	}
	return generalArea
}

// sameFiles leaves the resumes as they are, also one that was moved since.
type sameFiles struct{ files }

func (*sameFiles) check() error          { return nil }
func (*sameFiles) save(*profile.Profile) {}

// arranged changes one of the resumes, and leaves the others as they are.
type arranged struct {
	sameFiles
	key  string
	area string // none removes the resume
}

func (a *arranged) save(p *profile.Profile) {
	p.Resumes = slices.Clone(p.Resumes)
	i := slices.IndexFunc(p.Resumes, func(r profile.Resume) bool { return resumeKey(r) == a.key })
	switch {
	case i < 0:
	case a.area == "":
		p.Resumes = slices.Delete(p.Resumes, i, i+1)
	default:
		p.Resumes[i].Area = a.area
	}
}

func resumeKey(r profile.Resume) string { return cmp.Or(r.Path, r.Name) }

// CopiesIn is the folder for resumes that came without the place they are at.
func CopiesIn(dir string) string { return filepath.Join(dir, "resumes") }

func filesPlan(p *profile.Profile) plan {
	if len(p.Resumes) > 0 {
		return shelfPlan(p, true)
	}
	first := &ask.Field{
		Ask: "Where is your resume?", Hint: "I read it on this computer. PDF, Word, OpenDocument or text.",
		Options: []ask.Option{
			{Value: findFile, Label: "Find it for me  By file name, in Desktop, Documents and Downloads"},
			{Value: giveFile, Label: "I'll show you the file"}, {Value: noFile, Label: "I have no resume file"},
		},
	}
	pick := filePick(nil)
	return plan{
		field: func(got [][]string) *ask.Field {
			switch {
			case len(got) == 0:
				return first
			case len(got) > 1 || got[0][0] == noFile:
				return nil
			}
			return pick(got[0][0])
		},
		answer: func(got [][]string) answer {
			if got[0][0] == noFile {
				return &files{}
			}
			return &files{Paths: got[1]}
		},
	}
}

// filePick asks for files that aren't among the resumes yet.
func filePick(have []profile.Resume) func(way string) *ask.Field {
	var options []ask.Option
	searched := false
	return func(way string) *ask.Field {
		if way == giveFile {
			return &ask.Field{Ask: "Which file is it?", Input: ask.File, Many: true, Add: true}
		}
		if !searched {
			options, searched = found(document.Find(), have), true
		}
		f := &ask.Field{Ask: "Which of these are your resumes?", Input: ask.File, Options: options, Many: true, Add: true}
		switch {
		case len(options) > 0:
		case len(have) > 0:
			f.Ask, f.Hint = "I found no other file that is named like a resume", "Show me the file instead."
		default:
			f.Ask, f.Hint = "I found no file that is named like a resume", "Show me the file instead."
		}
		return f
	}
}

// shelfPlan shows the resumes, so that the user changes only the ones they want.
func shelfPlan(p *profile.Profile, whole bool) plan {
	shelf := &ask.Field{Ask: "Which kind of work is each resume for?", Picked: []string{done}}
	if whole {
		shelf.Ask = "Your resumes"
	}
	for _, r := range p.Resumes {
		shelf.Options = append(shelf.Options, ask.Option{Value: resumeKey(r), Label: fmt.Sprintf("%-*s  %s", fileColumn, r.Name, strings.Join(filled(areaName(r.Area), stateOf(r)), ", "))})
	}
	if whole {
		shelf.Options = append(shelf.Options,
			ask.Option{Value: findFile, Label: "Find more on this computer", Act: ask.Adds},
			ask.Option{Value: giveFile, Label: "Add a file", Act: ask.Adds})
	}
	shelf.Options = append(shelf.Options, ask.Option{Value: done, Label: "Done", Act: ask.Ends})
	pick := filePick(p.Resumes)
	adds := func(got [][]string) bool { return got[0][0] == findFile || got[0][0] == giveFile }
	return plan{
		field: func(got [][]string) *ask.Field {
			switch {
			case len(got) == 0:
				return shelf
			case got[0][0] == done || len(got) == 2 && got[1][0] != remove || len(got) > 2:
				return nil
			case len(got) == 2:
				return removeField(resumeAt(p, got[0][0]))
			case adds(got):
				return pick(got[0][0])
			}
			return resumeField(p, resumeAt(p, got[0][0]))
		},
		answer: func(got [][]string) answer {
			switch {
			case got[0][0] == done:
				return &sameFiles{files{resumes: p.Resumes}}
			case adds(got):
				return &files{Paths: got[1], beside: true}
			case got[1][0] == readAgain:
				return &files{Paths: got[0], beside: true}
			case got[1][0] == remove && got[2][0] == ask.No:
				return &sameFiles{files{resumes: p.Resumes}}
			case got[1][0] == remove:
				return &arranged{key: got[0][0]}
			}
			return &arranged{key: got[0][0], area: got[1][0]}
		},
		stays: func(got [][]string) bool { return got[0][0] != done },
	}
}

func resumeAt(p *profile.Profile, key string) profile.Resume {
	return p.Resumes[slices.IndexFunc(p.Resumes, func(r profile.Resume) bool { return resumeKey(r) == key })]
}

func removeField(r profile.Resume) *ask.Field {
	return ask.Sure("Remove "+r.Name+" from your resumes?", "Your own file stays where it is.", "No, keep it", "Yes, remove it")
}

func resumeField(p *profile.Profile, r profile.Resume) *ask.Field {
	f := &ask.Field{Ask: "Which kind of work is " + r.Name + " for?", Picked: []string{r.Area}}
	for _, area := range wantedFirst(p) {
		f.Options = append(f.Options, ask.Option{Value: area, Label: areaName(area)})
	}
	if stateOf(r) == changedSince {
		f.Options = append(f.Options, ask.Option{Value: readAgain, Label: "Read it again", Act: ask.Adds})
	}
	f.Options = append(f.Options, ask.Option{Value: remove, Label: "Remove", Act: ask.Removes})
	return f
}

// wantedFirst lists every kind of work that a resume can be for.
func wantedFirst(p *profile.Profile) []string {
	out := union([]string{generalArea}, p.AllAreas())
	for _, a := range terms.Areas {
		out = union(out, []string{a.ID})
	}
	return out
}

func areaName(area string) string {
	if area == generalArea {
		return "Any job"
	}
	return terms.AreaLabel(area)
}

const (
	lost         = "I can't find it any more"
	changedSince = "changed since I read it"
)

// stateOf says what is wrong with the file of a resume, if anything.
func stateOf(r profile.Resume) string {
	if r.Path == "" {
		return ""
	}
	switch d, err := document.Date(r.Path); {
	case err != nil:
		return lost
	case d.Format(fileDate) != r.Date:
		return changedSince
	}
	return ""
}

func found(list []document.Candidate, have []profile.Resume) []ask.Option {
	var options []ask.Option
	for _, c := range list {
		if !slices.ContainsFunc(have, func(r profile.Resume) bool { return r.Path == c.Path }) {
			options = append(options, ask.Option{Value: c.Path, Label: fmt.Sprintf("%-*s  %s, %s", fileColumn, filepath.Base(c.Path), c.Modified.Format(when.Shown), filepath.Base(filepath.Dir(c.Path)))})
		}
	}
	return options
}

type resumes struct {
	Resumes []profile.Resume `json:"resumes"`
	have    []profile.Resume
	areas   []string // that the user has, their own ones among them
}

func (a *resumes) read(text string, _ time.Time) error {
	parts := regexp.MustCompile(`\s*[,;\n]\s*`).Split(strings.TrimSpace(text), -1)
	if len(parts) != len(a.have) {
		return fmt.Errorf("name one kind of work for each of the %d resumes, in their order, with commas between them", len(a.have))
	}
	for i, p := range parts {
		areas := append(terms.OwnAreasIn(p, a.areas), terms.FindAreas(p)...)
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
		if terms.IsOwnArea(r.Area) && !slices.Contains(a.areas, r.Area) {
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
