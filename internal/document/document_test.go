package document

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/DalyChouikh/jobproof/internal/link"
)

func file(name string) string { return filepath.Join("testdata", name) }

func TestRead(t *testing.T) {
	for name, want := range map[string][]string{
		"latex.pdf":   {"Backend Engineering Intern June 2026 – August 2026", "Finds efficient flights", "Institut Supérieur", "C/C++"},
		"sidebar.pdf": {"CONTACT", "COMPÉTENCES", "D'INTÉRÊT", "École Imaginaire de Lyon 2024 – 2027", "Python PyTorch\nFastAPI Docker SQL", "Anglais : courant (C1)"},
		"columns.pdf": {"Frontend Developer, Dummy Works 2023 – 2026", "Vue, TypeScript, CSS, Figma, Cypress"},
		"word.docx":   {"github.com/omar-sample", "DevOps Intern, Pretend Cloud 07/2026 - 09/2026", "• Terraform\n• Kubernetes", "Arabic: native English: B2", "In a text box: Ansible", "page 1"},
		"word.odt":    {"DevOps Intern, Pretend Cloud 07/2026 - 09/2026", "• Terraform\n• Kubernetes", "Arabic: native English: B2"},
	} {
		d, err := Read(file(name))
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}
		for _, w := range want {
			if !strings.Contains(d.Text, w) {
				t.Errorf("%s: no %q in\n%s", name, w, d.Text)
			}
		}
		if strings.Count(d.Text, "Ansible") > 1 || strings.Contains(d.Text, "COBOL") {
			t.Errorf("%s: a text box counted twice, or deleted text is back", name)
		}
	}
}

func TestLinksKeepTheirWords(t *testing.T) {
	for name, want := range map[string]link.Link{
		"latex.pdf": {Words: "github.com/sami-exemple", URL: "https://github.com/sami-exemple", Line: 1},
		"word.docx": {Words: "Portfolio", URL: "https://omar.example.org", Line: 4},
	} {
		d, err := Read(file(name))
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(d.Links, want) {
			t.Errorf("%s: %+v", name, d.Links)
		}
		if strings.ContainsFunc(d.Text, isSign) {
			t.Errorf("%s: a sign stayed in the text", name)
		}
	}
}

func TestReadSaysWhatIsWrong(t *testing.T) {
	dir := t.TempDir()
	put := func(name, text string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	for path, want := range map[string]string{
		file("scan.pdf"):                                      "scan",
		file("locked.pdf"):                                    "password",
		file("blank.pdf"):                                     "no text",
		file("cut.pdf"):                                       "isn't a working PDF",
		put("page.pdf", "<html>Sign in"):                      "isn't a working PDF",
		put("fake.docx", "PK no zip"):                         "isn't a working document",
		put("old.doc", "x"):                                   "save it as PDF or Word",
		put("photo.JPG", "x"):                                 "is a picture",
		put("empty.pdf", ""):                                  "is empty",
		put("short.txt", "My resume"):                         "almost no text",
		put("odd.txt", strings.Repeat("\ue001\ue002 ab", 60)): "scrambled",
		dir:                               "is a folder",
		filepath.Join(dir, "missing.pdf"): "there is no file",
	} {
		if _, err := Read(path); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", path, err, want)
		}
	}
}

func TestPlainTextInAnyEncoding(t *testing.T) {
	const text = "Élève ingénieure à Lyon, compétences en développement web"
	utf16LE := []byte{0xff, 0xfe}
	latin := []byte{}
	for _, r := range text {
		utf16LE = append(utf16LE, byte(r), byte(r>>8))
		latin = append(latin, byte(r))
	}
	for name, b := range map[string][]byte{"utf8.txt": []byte("\ufeff" + text), "notepad.txt": utf16LE, "old.md": latin} {
		path := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(path, b, 0o600); err != nil {
			t.Fatal(err)
		}
		if d, err := Read(path); err != nil || d.Text != text {
			t.Errorf("%s: %q %v", name, d.Text, err)
		}
	}
}

func TestTidy(t *testing.T) {
	for in, want := range map[string]string{
		"S K I L L S":                       "SKILLS",
		"C O N T A C T Lina Fictive":        "CONTACT Lina Fictive",
		"W O R K  H I S T O R Y":            "WORK HISTORY",
		"I am a B C student":                "I am a B C student",
		"C, C++, R, Go":                     "C, C++, R, Go",
		"a\u00a0b\r\n\r\n\r\n\r\nc\u200bd ": "a b\n\ncd",
	} {
		if got := tidy(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestClean(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	want := filepath.Join(home, "My CV.pdf")
	pasted := []string{want, `"` + want + `"`, " '" + want + "' ", "~/My CV.pdf"}
	if runtime.GOOS != "windows" {
		pasted = append(pasted, "file://"+strings.ReplaceAll(want, " ", "%20"), strings.ReplaceAll(want, " ", `\ `))
	}
	for _, p := range pasted {
		if got := Clean(p); got != want {
			t.Errorf("%s: %s, want %s", p, got, want)
		}
	}
}
