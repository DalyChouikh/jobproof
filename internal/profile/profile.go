// Package profile holds what the user told jobproof about themselves, in plain
// files that people and agents can both edit.
package profile

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/when"
	"github.com/goccy/go-yaml"
)

// Kinds of search. Only Internship has every rule finished.
const (
	Internship = "internship"
	FirstJob   = "first_job"
	Job        = "job"
	Freelance  = "freelance"
)

// Profile is profile.yaml.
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
	Resumes   []Resume   `yaml:"resumes,omitempty" json:"resumes,omitempty"`

	Skills []string `yaml:"-" json:"skills"` // kept in facts.md
	Rules  Rules    `yaml:"-" json:"rules"`  // kept in rules.yaml
}

// Study says where the user is enrolled.
type Study struct {
	School  string `yaml:"school" json:"school"`
	Country string `yaml:"country" json:"country"`
	Until   string `yaml:"until" json:"until"`
}

// Start is the months in which the user can begin.
type Start struct {
	From when.Month `yaml:"from,omitempty" json:"from,omitempty"`
	To   when.Month `yaml:"to,omitempty" json:"to,omitempty"`
}

// Length is how many months the user can stay.
type Length struct {
	Min int `yaml:"min,omitempty" json:"min,omitempty"`
	Max int `yaml:"max,omitempty" json:"max,omitempty"`
}

// Language is a spoken language with a CEFR level, or "native".
type Language struct {
	Name  string `yaml:"name" json:"name"`
	Level string `yaml:"level" json:"level"`
}

// Resume is one version of the user's resume and the kind of work it is for.
type Resume struct {
	Name string `yaml:"name" json:"name"`
	Area string `yaml:"area" json:"area"`
}

// Rules is rules.yaml.
type Rules struct {
	Points        Points   `yaml:"points" json:"points"`
	HideAfterDays int      `yaml:"hide_after_days" json:"hide_after_days"`
	MonthsMargin  int      `yaml:"months_margin" json:"months_margin"`
	NeverUnpaid   bool     `yaml:"never_unpaid" json:"never_unpaid"`
	Never         []string `yaml:"never" json:"never"`
}

// Points are the five parts of the score.
type Points struct {
	Skills   int `yaml:"skills" json:"skills"`
	Track    int `yaml:"track" json:"track"`
	Start    int `yaml:"start" json:"start"`
	Language int `yaml:"language" json:"language"`
	Location int `yaml:"location" json:"location"`
}

// DefaultRules is where every user starts.
func DefaultRules() Rules {
	return Rules{Points: Points{40, 20, 15, 15, 10}, HideAfterDays: 90, MonthsMargin: 1}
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

// ErrNone means that setup hasn't been done.
var ErrNone = errors.New("no profile yet: run \"jobproof setup\" first")

// Load reads the user's files. A missing profile returns ErrNone with an empty
// profile that has the default rules.
func Load(dir string) (*Profile, error) {
	p := &Profile{Rules: DefaultRules()}
	if b, err := os.ReadFile(filepath.Join(dir, "rules.yaml")); err == nil {
		if err := yaml.Unmarshal(clean(b), &p.Rules); err != nil {
			return p, fmt.Errorf("rules.yaml can't be read: %w", err)
		}
	}
	if b, err := os.ReadFile(filepath.Join(dir, "facts.md")); err == nil {
		p.Skills = readSkills(bufio.NewScanner(bytes.NewReader(clean(b))))
	}
	b, err := os.ReadFile(filepath.Join(dir, "profile.yaml"))
	if errors.Is(err, fs.ErrNotExist) {
		return p, ErrNone
	}
	if err != nil {
		return p, err
	}
	if err := yaml.Unmarshal(clean(b), p); err != nil {
		return p, fmt.Errorf("profile.yaml can't be read: %w", err)
	}
	return p, nil
}

const profileHead = "# Your jobproof profile. You can edit it here, or run \"jobproof setup\" again.\n"

const rulesHead = `# Your rules. Change them here or ask your agent to.
# points: how the score of 100 is shared.
# hide_after_days: older postings are hidden unless the employer still shows them.
# months_margin: how far outside your months or length still counts as "ask first".
# never: companies or words you don't want to see.
`

// Save writes profile.yaml and rules.yaml, and the skills in facts.md.
func (p *Profile) Save(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	b, err := yaml.Marshal(p)
	if err != nil {
		return err
	}
	if err := write(filepath.Join(dir, "profile.yaml"), profileHead+string(b)); err != nil {
		return err
	}
	if b, err = yaml.Marshal(p.Rules); err != nil {
		return err
	}
	if err := write(filepath.Join(dir, "rules.yaml"), rulesHead+string(b)); err != nil {
		return err
	}
	return saveSkills(filepath.Join(dir, "facts.md"), p.Skills)
}

// clean removes what some editors on Windows add: a mark at the start of the file
// and a second sign at the end of each line.
func clean(b []byte) []byte {
	return bytes.ReplaceAll(bytes.TrimPrefix(b, []byte("\ufeff")), []byte("\r"), nil)
}

// write replaces a file in one step, so a crash never leaves half a file.
func write(path, text string) error {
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
		return write(path, "# Facts about me\n\nOnly things that are true and that I can talk about in an interview.\n\n"+block+"\n## Experience\n\n## Projects\n")
	}
	if err != nil {
		return err
	}
	var before, after []string
	state := 0
	for _, line := range strings.Split(string(clean(old)), "\n") {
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
	return write(path, text)
}
