package application

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/document"
	"github.com/DalyChouikh/jobproof/internal/profile"
)

const copiesFolder = "resumes"

func (d *Desk) copies() string { return filepath.Join(d.Dir, copiesFolder) }

// KeepCopy takes a file from a page, which never tells where the file is. A resume is read
// again later, so it has to stay. A copy with the same name is replaced only when it's
// neither a resume of the user nor one of the new ones.
func (d *Desk) KeepCopy(name string, content []byte, fresh []string) (path string, err error) {
	name = strings.Join(strings.Fields(strings.Trim(notInNames.ReplaceAllString(name, " "), " .")), " ")
	ext := filepath.Ext(name)
	stem := []rune(strings.TrimSuffix(name, ext))
	if len(stem) == 0 || !document.Reads(name) {
		return "", fmt.Errorf("I can't read “%s”; save it as PDF or Word (.docx) first", name)
	}
	p, err := profile.Load(d.Dir)
	if err != nil && !errors.Is(err, profile.ErrNone) {
		return "", err
	}
	if err := os.MkdirAll(d.copies(), 0o700); err != nil {
		return "", err
	}
	number := ""
	for n := 2; ; n++ {
		path = filepath.Join(d.copies(), string(stem[:min(len(stem), longestName)])+number+ext)
		old, err := os.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) || bytes.Equal(old, content) || !slices.Contains(fresh, path) && !isResume(p, path) {
			break
		}
		number = fmt.Sprintf(" (%d)", n)
	}
	if err := os.WriteFile(path, content, 0o600); err != nil {
		return "", err
	}
	if _, err := document.Read(path); err != nil {
		d.dropCopy(path)
		return "", err
	}
	return path, nil
}

func isResume(p *profile.Profile, path string) bool {
	return slices.ContainsFunc(p.Resumes, func(r profile.Resume) bool { return r.Path == path })
}

// dropCopy forgets a copy that was needed once.
func (d *Desk) dropCopy(path string) {
	p, err := profile.Load(d.Dir)
	if (err == nil || errors.Is(err, profile.ErrNone)) && filepath.Dir(path) == d.copies() && !isResume(p, path) {
		_ = os.Remove(path)
	}
}
