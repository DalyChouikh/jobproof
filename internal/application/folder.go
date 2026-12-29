package application

import (
	"cmp"
	"os"
	"path/filepath"
)

// Folders are where letters and resumes go: the user's documents, where they look for
// files, or $JOBPROOF_HOME when they moved everything there. The spare one is for a
// Windows that lets no unknown program write in the documents.
func Folders() (first, spare string, err error) {
	if d := os.Getenv("JOBPROOF_HOME"); d != "" {
		d, err := filepath.Abs(d)
		return filepath.Join(d, "files"), "", err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", "", err
	}
	spare = filepath.Join(home, "jobproof")
	return filepath.Join(cmp.Or(documents(home), home), "jobproof"), spare, nil
}

func ifFolder(path string) string {
	if i, err := os.Stat(path); err != nil || !i.IsDir() {
		return ""
	}
	return path
}
