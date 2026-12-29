//go:build !windows

package application

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFilesGoWhereTheUserLooks(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("JOBPROOF_HOME", "")
	folder := func() string {
		t.Helper()
		f, spare, err := Folders()
		if err != nil {
			t.Fatal(err)
		}
		if want := filepath.Join(home, "jobproof"); spare != want && spare != "" {
			t.Errorf("the spare one is %s", spare)
		}
		return f
	}
	if got := folder(); got != filepath.Join(home, "jobproof") {
		t.Errorf("without a documents folder: %s", got)
	}
	config, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{"Documents", "Dokumente"} {
		if err := os.MkdirAll(filepath.Join(home, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if got := folder(); got != filepath.Join(home, "Documents", "jobproof") {
		t.Errorf("got %s", got)
	}
	if err := os.MkdirAll(config, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(config, "user-dirs.dirs"), []byte("XDG_DOCUMENTS_DIR=\"$HOME/Dokumente\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := folder(); got != filepath.Join(home, "Dokumente", "jobproof") {
		t.Errorf("in German: %s", got)
	}
	t.Setenv("JOBPROOF_HOME", filepath.Join(home, "x"))
	if got := folder(); got != filepath.Join(home, "x", "files") {
		t.Errorf("with a folder of their own: %s", got)
	}
}
