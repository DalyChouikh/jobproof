package document

import (
	"os"
	"path/filepath"
	"strings"
)

// Folder is a place on this computer, with the folders in it.
type Folder struct {
	Path   string   `json:"path"`
	Up     string   `json:"up,omitempty"`
	Inside []string `json:"inside"`
}

// FolderAt looks into the folder at a path, or into the nearest one above it that is there.
// Without a path it's the user's home.
func FolderAt(path string) Folder {
	if strings.TrimSpace(path) == "" {
		path = "~"
	}
	path = Clean(path)
	list, err := os.ReadDir(path)
	for err != nil && filepath.Dir(path) != path {
		path = filepath.Dir(path)
		list, err = os.ReadDir(path)
	}
	out := Folder{Path: path, Inside: []string{}}
	if up := filepath.Dir(path); up != path {
		out.Up = up
	}
	for _, e := range list {
		if inside := filepath.Join(path, e.Name()); !strings.HasPrefix(e.Name(), ".") && isFolder(e, inside) {
			out.Inside = append(out.Inside, inside)
		}
	}
	return out
}

// isFolder also follows a link, because OneDrive and people link their folders.
func isFolder(e os.DirEntry, path string) bool {
	if e.Type()&os.ModeSymlink == 0 {
		return e.IsDir()
	}
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
