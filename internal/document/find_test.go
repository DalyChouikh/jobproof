package document

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestFind(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	now := time.Now()
	put := func(age int, parts ...string) {
		path := filepath.Join(append([]string{home}, parts...)...)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, now, now.Add(-time.Duration(age)*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	put(1, "Downloads", "Sami_CV_2026.pdf")
	put(2, "Documents", "jobs", "2027", "SamiCV.docx")
	put(3, "OneDrive - School", "Documents", "Lebenslauf Sami.pdf")
	put(4, "Bureau", "Résumé (final).PDF")
	put(5, "cv.md")
	for _, no := range []string{"CV cover letter.pdf", "cv.png", "~$SamiCV.docx", "discvery.pdf", "OpenCV tutorial.zip", "cvs-export.txt", "invoice.pdf"} {
		put(0, "Downloads", no)
	}
	put(0, "Documents", "node_modules", "resume.md")
	put(0, "Documents", ".git", "resume.md")
	put(0, "Documents", "1", "2", "3", "4", "5", "resume.pdf")
	put(0, "Music", "resume.pdf")
	var got []string
	for _, c := range Find() {
		got = append(got, filepath.Base(c.Path))
	}
	if want := []string{"Sami_CV_2026.pdf", "SamiCV.docx", "Lebenslauf Sami.pdf", "Résumé (final).PDF", "cv.md"}; !slices.Equal(got, want) {
		t.Errorf("found %v, want %v", got, want)
	}
}
