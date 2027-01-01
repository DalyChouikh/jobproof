package profile

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/DalyChouikh/jobproof/internal/career"
)

func sample() *Profile {
	return &Profile{Looking: Internship, Country: "TN", WorkIn: []string{"TN"}, Study: &Study{School: "ISSAT Sousse", Country: "TN", Until: "2027"}, Mandatory: "yes",
		Start: Start{From: "2027-02", To: "2027-04"}, Length: Length{Min: 4, Max: 6}, Languages: []Language{{Name: "English", Level: "B2"}},
		Areas: []string{"backend"}, Places: []string{"DE"}, Degree: "master", Links: []string{"https://github.com/sami-exemple"},
		Resumes: []Resume{{Name: "Master.pdf", Area: "general", Path: "/home/sami/Master.pdf", Skills: []string{"Go"}, Date: "2026-12-01T10:00:00Z"}},
		Career:  []career.Entry{{Kind: career.Job, Title: "Intern: Fictive Labs", From: "2026-06", To: career.Now, Lines: []string{"- Built an API #1"}, File: "Master.pdf"}, {Kind: career.Project, Title: "Queue Watcher", From: "2025"}},
		Skills:  []string{"Go", "C++"}, Rules: DefaultRules()}
}

func TestSaveAndLoad(t *testing.T) {
	dir := t.TempDir()
	if err := sample().Save(dir); err != nil {
		t.Fatal(err)
	}
	got, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	got.Rules.Never = nil // an empty list is no list
	if want := sample(); !reflect.DeepEqual(got, want) {
		t.Errorf("\n got %+v\nwant %+v", got, want)
	}
}

// Notepad may save a file with Windows line endings and a mark at the start.
func TestFilesEditedOnWindows(t *testing.T) {
	dir := t.TempDir()
	if err := sample().Save(dir); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"profile.yaml", "rules.yaml", "facts.md", "career.yaml"} {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte("\ufeff"+strings.ReplaceAll(string(b), "\n", "\r\n")), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	got.Rules.Never = nil // an empty list is no list
	if want := sample(); !reflect.DeepEqual(got, want) {
		t.Errorf("\n got %+v\nwant %+v", got, want)
	}
}

func TestCareerWrittenByHand(t *testing.T) {
	dir := t.TempDir()
	if err := sample().Save(dir); err != nil {
		t.Fatal(err)
	}
	put := func(text string) (*Profile, error) {
		if err := os.WriteFile(filepath.Join(dir, "career.yaml"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return Load(dir)
	}
	p, err := put("- kind: job\n  title: Intern\n  from: 2025\n  to: 2026-06\n")
	if err != nil || len(p.Career) != 1 || p.Career[0].From != "2025" || p.Career[0].To != "2026-06" {
		t.Errorf("%+v %v", p.Career, err)
	}
	if _, err := put("- kind: job\n  title: Intern\n  from: last summer\n"); err == nil || !strings.Contains(err.Error(), "last summer") {
		t.Errorf("a date in words: %v", err)
	}
}

func TestLanguagesWrittenByHand(t *testing.T) {
	for in, want := range map[Language]Language{
		{"english", "c1"}: {"English", "C1"}, {" Anglais ", "Fluent"}: {"English", "C1"}, {"English", "C1/C2"}: {"English", "C1"},
		{"Arabic", "Native"}: {"Arabic", "native"}, {"French", "so-so"}: {"French", "so-so"}, {"Klingon", "B2"}: {"Klingon", "B2"},
	} {
		dir := t.TempDir()
		p := sample()
		p.Languages = []Language{in}
		if err := p.Save(dir); err != nil {
			t.Fatal(err)
		}
		if got, err := Load(dir); err != nil || got.Languages[0] != want {
			t.Errorf("%+v: got %+v, %v, want %+v", in, got.Languages, err, want)
		}
	}
}

func TestSkillsKeepTheRestOfFacts(t *testing.T) {
	dir := t.TempDir()
	mine := "# Facts about me\r\n\r\nMy own words.\r\n\r\n## Skills\r\n\r\n- Go\r\n\r\n## Projects\r\n\r\n- A thing I built\r\n"
	if err := os.WriteFile(filepath.Join(dir, "facts.md"), []byte(mine), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := sample().Save(dir); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "facts.md"))
	want := "# Facts about me\n\nMy own words.\n\n## Skills\n\n- Go\n- C++\n\n## Projects\n\n- A thing I built\n"
	if string(b) != want {
		t.Errorf("\n got %q\nwant %q", b, want)
	}
}

func TestEmptyRulesAreTheUsualOnes(t *testing.T) {
	dir := t.TempDir()
	if err := errors.Join(sample().Save(dir), os.WriteFile(filepath.Join(dir, "rules.yaml"), nil, 0o600)); err != nil {
		t.Fatal(err)
	}
	if p, err := Load(dir); err != nil || !reflect.DeepEqual(p.Rules, DefaultRules()) {
		t.Errorf("got %+v, %v", p.Rules, err)
	}
}

func TestNeverTakesALockedFileForAMissingOne(t *testing.T) {
	for _, name := range []string{"rules.yaml", "career.yaml", "facts.md", "profile.yaml"} {
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, name), 0o700); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(dir); err == nil || errors.Is(err, ErrNone) {
			t.Errorf("%s: a later save would replace what I couldn't read, got %v", name, err)
		}
	}
}
