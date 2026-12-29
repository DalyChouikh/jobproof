package application

import (
	"cmp"
	"os"
	"path/filepath"
)

// Folder is where letters and resumes go: the user's documents, where they look for
// files, or $JOBPROOF_HOME when they moved everything there.
func Folder() (string, error) {
	if d := os.Getenv("JOBPROOF_HOME"); d != "" {
		d, err := filepath.Abs(d)
		return filepath.Join(d, "files"), err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cmp.Or(documents(home), home), "jobproof"), nil
}

func ifFolder(path string) string {
	if i, err := os.Stat(path); err != nil || !i.IsDir() {
		return ""
	}
	return path
}
