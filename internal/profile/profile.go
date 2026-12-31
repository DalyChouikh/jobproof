// Package profile holds what the user told jobproof about themselves, in plain
// files that people and agents can both edit.
package profile

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/DalyChouikh/jobproof/internal/career"
	"github.com/DalyChouikh/jobproof/internal/pay"
	"github.com/DalyChouikh/jobproof/internal/terms"
	"github.com/DalyChouikh/jobproof/internal/when"
	"github.com/goccy/go-yaml"
)

// Only Internship has every rule finished.
const (
	Internship = "internship"
	FirstJob   = "first_job"
	Job        = "job"
	Freelance  = "freelance"
)

type Profile struct {
	Looking   string     `yaml:"looking" json:"looking"`
	Country   string     `yaml:"country" json:"country"`
	WorkIn    []string   `yaml:"work_in,flow" json:"work_in"`
	Study     *Study     `yaml:"study,omitempty" json:"study,omitempty"`
	Mandatory string     `yaml:"mandatory,omitempty" json:"mandatory,omitempty"`
	Start     Start      `yaml:"start,omitempty" json:"start"`
	Length    Length     `yaml:"length,omitempty" json:"length"`
	Languages []Language `yaml:"languages" json:"languages"`
	Areas     []string   `yaml:"areas,flow" json:"areas"`
	Places    []string   `yaml:"places,flow" json:"places"`
	Office    *int       `yaml:"office_days,omitempty" json:"office_days,omitempty"` // the most days a week; 0 is remote only
	Pay       *pay.Least `yaml:"pay,omitempty" json:"pay,omitempty"`
	Degree    string     `yaml:"degree,omitempty" json:"degree,omitempty"` // finished, or the one they study for
	Resumes   []Resume   `yaml:"resumes,omitempty" json:"resumes,omitempty"`
	Links     []string   `yaml:"links,omitempty" json:"links,omitempty"`
	Contact   Contact    `yaml:"contact,omitempty" json:"-"`
	Folder    string     `yaml:"folder,omitempty" json:"-"` // for letters and resumes, when it isn't the usual one
	AI        AI         `yaml:"ai,omitempty" json:"-"`     // for the app and --ai; an agent that asks for the profile is itself the AI

	Skills []string       `yaml:"-" json:"skills"` // kept in facts.md
	Career []career.Entry `yaml:"-" json:"career"` // kept in career.yaml
	Rules  Rules          `yaml:"-" json:"rules"`  // kept in rules.yaml
	Sample string         `yaml:"-" json:"-"`      // kept in my-writing.txt: how the user writes
}

// AnyOfficeDays is a whole week.
const AnyOfficeDays = 5

func (p *Profile) PicksOnlyRemote() bool { return len(p.Places) == 1 && p.Places[0] == "remote" }

// OfficeDays returns known false when the user never said how many days they could come.
func (p *Profile) OfficeDays() (most int, known bool) {
	switch {
	case p.PicksOnlyRemote():
		return 0, true
	case p.Office == nil:
		return 0, false
	}
	return *p.Office, true
}

type Study struct {
	School  string `yaml:"school" json:"school"`
	Country string `yaml:"country" json:"country"`
	Until   string `yaml:"until" json:"until"`
}

type Start struct {
	From when.Month `yaml:"from,omitempty" json:"from,omitempty"`
	To   when.Month `yaml:"to,omitempty" json:"to,omitempty"`
}

type Length struct {
	Min int `yaml:"min,omitempty" json:"min,omitempty"`
	Max int `yaml:"max,omitempty" json:"max,omitempty"`
}

type Language struct {
	Name  string `yaml:"name" json:"name"`
	Level string `yaml:"level" json:"level"`
}

// Tidy understands what people write in the file by hand, such as "anglais" and "Fluent".
func (l Language) Tidy() Language {
	l.Name, l.Level = strings.TrimSpace(l.Name), strings.TrimSpace(l.Level)
	if name := terms.Language(l.Name); name != "" {
		l.Name = name
	}
	switch level, _ := terms.Level(l.Level); {
	case strings.EqualFold(l.Level, "native"):
		l.Level = "native"
	case terms.Rank(l.Level) > 0:
		l.Level = strings.ToUpper(l.Level)
	case level != "":
		l.Level = level
	}
	return l
}

type Resume struct {
	Name   string   `yaml:"name" json:"name"`
	Area   string   `yaml:"area" json:"area"`
	Path   string   `yaml:"path,omitempty" json:"path,omitempty"`
	Skills []string `yaml:"skills,flow,omitempty" json:"skills,omitempty"` // the ones the file names
	Date   string   `yaml:"date,omitempty" json:"date,omitempty"`          // of the file, when it was read
	Reader int      `yaml:"reader,omitempty" json:"-"`                     // the career.Version that read it
}

// Outdated says that reading the resumes again can find more in them.
func (p *Profile) Outdated() bool {
	return slices.ContainsFunc(p.Resumes, func(r Resume) bool { return r.Path != "" && r.Reader < career.Version })
}

// Contact goes under a letter and on top of a resume. The user types it, and no AI gets it.
type Contact struct {
	Name  string `yaml:"name,omitempty"`
	Reach string `yaml:"reach,omitempty"` // email, phone or town, as one line
}

// Between stands between the ways to reach the user.
const Between = " · "

// Reach is every way to reach the user, as one line.
func (p *Profile) Reach() string {
	ways := p.Links
	if p.Contact.Reach != "" {
		ways = append([]string{p.Contact.Reach}, ways...)
	}
	return strings.Join(ways, Between)
}

type AI struct {
	Use    string            `yaml:"use,omitempty"`
	Always bool              `yaml:"always,omitempty"`
	Models map[string]string `yaml:"models,omitempty"` // by AI, when it isn't the usual one
}

// WithModel forgets the choice for an AI when the model is empty.
func (a AI) WithModel(id, model string) AI {
	models := maps.Clone(a.Models)
	if models == nil {
		models = map[string]string{}
	}
	models[id] = model
	if model == "" {
		delete(models, id)
	}
	a.Models = models
	return a
}

type Rules struct {
	Points        Points   `yaml:"points" json:"points"`
	HideAfterDays int      `yaml:"hide_after_days" json:"hide_after_days"`
	MonthsMargin  int      `yaml:"months_margin" json:"months_margin"`
	NeverUnpaid   bool     `yaml:"never_unpaid" json:"never_unpaid"`
	Never         []string `yaml:"never" json:"never"`
	NeverAreas    []string `yaml:"never_areas,omitempty" json:"never_areas,omitempty"`
	Order         string   `yaml:"order" json:"order"`
}

// Since is the day from which a job isn't old.
func (r Rules) Since(now time.Time) string {
	return now.AddDate(0, 0, -r.HideAfterDays).Format(time.DateOnly)
}

type Points struct {
	Skills   int `yaml:"skills" json:"skills"`
	Track    int `yaml:"track" json:"track"`
	Start    int `yaml:"start" json:"start"`
	Language int `yaml:"language" json:"language"`
	Location int `yaml:"location" json:"location"`
}

func DefaultRules() Rules {
	return Rules{Points: Points{40, 20, 15, 15, 10}, HideAfterDays: 90, MonthsMargin: 1, Order: "best"}
}

// Dir returns the user's folder: $JOBPROOF_HOME, or the system's config folder.
func Dir() (string, error) {
	if d := os.Getenv("JOBPROOF_HOME"); d != "" {
		return filepath.Abs(d)
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("can't find your config folder: set JOBPROOF_HOME to a folder: %w", err)
	}
	return filepath.Join(base, "jobproof"), nil
}

var ErrNone = errors.New("no profile yet: run \"jobproof setup\" first")

// Load reads the user's files. A missing profile returns ErrNone with an empty
// profile that has the default rules.
func Load(dir string) (*Profile, error) {
	p := &Profile{Rules: DefaultRules()}
	if b, err := os.ReadFile(filepath.Join(dir, "rules.yaml")); err == nil {
		if err := yaml.Unmarshal(Clean(b), &p.Rules); err != nil {
			return p, fmt.Errorf("rules.yaml can't be read: %w", err)
		}
	}
	if b, err := os.ReadFile(filepath.Join(dir, "facts.md")); err == nil {
		p.Skills = readSkills(bufio.NewScanner(bytes.NewReader(Clean(b))))
	}
	if b, err := os.ReadFile(filepath.Join(dir, "career.yaml")); err == nil {
		if err := yaml.Unmarshal(Clean(b), &p.Career); err != nil {
			return p, fmt.Errorf("career.yaml can't be read: %w", err)
		}
		for _, e := range p.Career {
			for _, d := range []career.Date{e.From, e.To} {
				if !d.Valid() {
					return p, fmt.Errorf("career.yaml: %q isn't a date I know; write 2026-06, 2026 or now", d)
				}
			}
		}
	}
	if b, err := os.ReadFile(filepath.Join(dir, sampleFile)); err == nil {
		p.Sample = strings.TrimSpace(string(Clean(b)))
	}
	b, err := os.ReadFile(filepath.Join(dir, "profile.yaml"))
	if errors.Is(err, fs.ErrNotExist) {
		return p, ErrNone
	}
	if err != nil {
		return p, err
	}
	if err := yaml.Unmarshal(Clean(b), p); err != nil {
		return p, fmt.Errorf("profile.yaml can't be read: %w", err)
	}
	for i, l := range p.Languages {
		p.Languages[i] = l.Tidy()
	}
	return p, nil
}

const profileHead = "# Your jobproof profile. You can edit it here, or run \"jobproof setup\" again.\n"

const rulesHead = `# Your rules. Change them here or ask your agent to.
# points: how the score of 100 is shared.
# hide_after_days: older postings are hidden unless the employer still shows them.
# months_margin: how far outside your months or length still counts as "ask first".
# never: companies or words you don't want to see.
# never_areas: kinds of work you don't want to see, such as security.
# order: how lists are sorted: best, newest or score. "best" puts jobs older than hide_after_days last.
`

const careerHead = `# Your jobs, projects, studies and certificates. You can edit them here.
# kind: job, project, education, certificate or other.
# from, to: 2026-06, 2026 or now.
`

func (p *Profile) Save(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	b, err := yaml.Marshal(p)
	if err != nil {
		return err
	}
	if err := WriteFile(filepath.Join(dir, "profile.yaml"), profileHead+string(b)); err != nil {
		return err
	}
	if b, err = yaml.Marshal(p.Rules); err != nil {
		return err
	}
	if err := WriteFile(filepath.Join(dir, "rules.yaml"), rulesHead+string(b)); err != nil {
		return err
	}
	if len(p.Career) > 0 {
		if b, err = yaml.Marshal(p.Career); err != nil {
			return err
		}
		if err := WriteFile(filepath.Join(dir, "career.yaml"), careerHead+string(b)); err != nil {
			return err
		}
	} else if err := os.Remove(filepath.Join(dir, "career.yaml")); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return saveSkills(filepath.Join(dir, "facts.md"), p.Skills)
}

const sampleFile = "my-writing.txt"

// SaveSample keeps a text that the user wrote on their own. An empty one takes it away.
func SaveSample(dir, text string) error {
	path := filepath.Join(dir, sampleFile)
	if text = strings.TrimSpace(text); text != "" {
		return WriteFile(path, text+"\n")
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// Clean removes what some editors on Windows add: a mark at the start of the file
// and a second sign at the end of each line.
func Clean(b []byte) []byte {
	return bytes.ReplaceAll(bytes.TrimPrefix(b, []byte("\ufeff")), []byte("\r"), nil)
}

// WriteFile replaces a file in one step, so a crash never leaves half a file.
func WriteFile(path, text string) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(text), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func readSkills(sc *bufio.Scanner) []string {
	var out []string
	in := false
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "#") {
			in = strings.EqualFold(strings.TrimSpace(strings.TrimLeft(line, "#")), "skills")
			continue
		}
		if in && (strings.HasPrefix(line, "- ") || strings.HasPrefix(line, "* ")) {
			out = append(out, strings.TrimSpace(line[2:]))
		}
	}
	return out
}

// saveSkills rewrites only the "Skills" part of facts.md and keeps the rest.
func saveSkills(path string, skills []string) error {
	block := "## Skills\n\n"
	for _, s := range skills {
		block += "- " + s + "\n"
	}
	old, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return WriteFile(path, "# Facts about me\n\nOnly things that are true and that I can talk about in an interview.\n\n"+block)
	}
	if err != nil {
		return err
	}
	var before, after []string
	state := 0
	for _, line := range strings.Split(string(Clean(old)), "\n") {
		head := strings.HasPrefix(line, "#")
		switch {
		case state == 0 && head && strings.EqualFold(strings.TrimSpace(strings.TrimLeft(line, "#")), "skills"):
			state = 1
		case state == 1 && head:
			state = 2
			after = append(after, line)
		case state == 0:
			before = append(before, line)
		case state == 2:
			after = append(after, line)
		}
	}
	text := strings.TrimRight(strings.Join(before, "\n"), "\n") + "\n\n" + block
	if len(after) > 0 {
		text += "\n" + strings.Join(after, "\n")
	}
	return WriteFile(path, text)
}
