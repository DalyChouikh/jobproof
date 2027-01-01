package document

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestFolderAt(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	letters := filepath.Join(home, "Documents", "Letters")
	for _, f := range []string{letters, filepath.Join(home, ".secret")} {
		if err := os.MkdirAll(f, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(home, "notes.txt"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	documents := filepath.Dir(letters)
	if f := FolderAt(""); f.Path != home || f.Up != filepath.Dir(home) || !slices.Equal(f.Inside, []string{documents}) {
		t.Errorf("home: %+v", f)
	}
	if f := FolderAt(filepath.Join(documents, "not", "there yet")); f.Path != documents || !slices.Equal(f.Inside, []string{letters}) {
		t.Errorf("a folder that isn't there: %+v", f)
	}
	top := letters
	for f := FolderAt(top); f.Up != ""; f = FolderAt(top) {
		top = f.Up
	}
	if f := FolderAt(top); f.Path != top || f.Up != "" {
		t.Errorf("the top: %+v", f)
	}
}
