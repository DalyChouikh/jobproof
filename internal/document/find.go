package document

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	deepestFolder  = 4
	mostEntries    = 30_000
	searchTime     = 3 * time.Second
	mostCandidates = 40
)

type Candidate struct {
	Path     string
	Modified time.Time
}

var (
	resumeName = regexp.MustCompile(`(?i:resum[eé]|résumé|lebenslauf|curr[ií]cul)|(?:^|[^\pL])(?i:cv)(?:[^\pL]|$)|\p{Ll}CV(?:[^\p{Ll}]|$)|(?:^|[^\pL])CV\p{Lu}`)
	otherName  = regexp.MustCompile(`(?i)(cover[ _-]?letter|lettre|motivation|anschreiben|carta|template|modèle|vorlage)`)
	places     = []string{"Desktop", "Documents", "Downloads", "Bureau", "Téléchargements", "Schreibtisch", "Dokumente", "Escritorio", "Documentos", "Descargas"}
)

// Find lists the files that are named like a resume, the newest first. It looks at
// names only, in the folders where people keep such files, and opens nothing.
func Find() []Candidate {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	roots := []string{home}
	if clouds, err := filepath.Glob(filepath.Join(home, "OneDrive*")); err == nil {
		roots = append(roots, clouds...)
	}
	s := &search{until: time.Now().Add(searchTime), seen: map[string]bool{}}
	for _, r := range roots {
		for _, p := range places {
			s.folder(filepath.Join(r, p))
		}
	}
	s.files(home)
	slices.SortStableFunc(s.found, func(a, b Candidate) int { return b.Modified.Compare(a.Modified) })
	return s.found[:min(len(s.found), mostCandidates)]
}

type search struct {
	until   time.Time
	entries int
	seen    map[string]bool // a linked folder can show the same file twice
	found   []Candidate
}

func (s *search) folder(root string) {
	_ = filepath.WalkDir(root, func(path string, e fs.DirEntry, err error) error {
		s.entries++
		switch {
		case s.entries > mostEntries || time.Now().After(s.until):
			return filepath.SkipAll
		case err != nil:
			return nil
		case e.IsDir():
			below, _ := filepath.Rel(root, path)
			if path != root && (strings.HasPrefix(e.Name(), ".") || e.Name() == "node_modules" || strings.Count(below, string(filepath.Separator)) >= deepestFolder) {
				return filepath.SkipDir
			}
			return nil
		}
		s.file(path, e)
		return nil
	})
}

func (s *search) files(folder string) {
	list, _ := os.ReadDir(folder)
	for _, e := range list {
		if !e.IsDir() {
			s.file(filepath.Join(folder, e.Name()), e)
		}
	}
}

func (s *search) file(path string, e fs.DirEntry) {
	ext := strings.ToLower(filepath.Ext(path))
	name := strings.TrimSuffix(e.Name(), filepath.Ext(path))
	if readers[ext] == nil || strings.HasPrefix(name, "~$") || !resumeName.MatchString(name) || otherName.MatchString(name) {
		return
	}
	info, err := os.Stat(path)
	if err != nil || info.IsDir() || info.Size() == 0 || info.Size() > largestFile {
		return
	}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		if s.seen[real] {
			return
		}
		s.seen[real] = true
	}
	s.found = append(s.found, Candidate{path, info.ModTime()})
}

// Date is when the file was last changed.
func Date(path string) (time.Time, error) {
	info, err := os.Stat(path)
	if err != nil {
		return time.Time{}, err
	}
	return info.ModTime().UTC().Truncate(time.Second), nil
}
