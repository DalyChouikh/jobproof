package profile

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func sample() *Profile {
	return &Profile{Looking: Internship, Country: "TN", WorkIn: []string{"TN"}, Study: &Study{School: "ISSAT Sousse", Country: "TN", Until: "2027"}, Mandatory: "yes",
		Start: Start{From: "2027-02", To: "2027-04"}, Length: Length{Min: 4, Max: 6}, Languages: []Language{{Name: "English", Level: "B2"}},
		Areas: []string{"backend"}, Places: []string{"DE"}, Resumes: []Resume{{Name: "Master", Area: "general"}}, Skills: []string{"Go", "C++"}, Rules: DefaultRules()}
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
	for _, name := range []string{"profile.yaml", "rules.yaml", "facts.md"} {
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
