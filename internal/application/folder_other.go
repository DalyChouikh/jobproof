//go:build !windows

package application

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var localName = regexp.MustCompile(`(?m)^XDG_DOCUMENTS_DIR="([^"]+)"`)

// documents finds the folder also where it has a name in the user's language.
func documents(home string) string {
	config, err := os.UserConfigDir()
	if err == nil {
		b, _ := os.ReadFile(filepath.Join(config, "user-dirs.dirs"))
		if m := localName.FindSubmatch(b); m != nil {
			if path := ifFolder(strings.Replace(string(m[1]), "$HOME", home, 1)); path != "" && filepath.Clean(path) != filepath.Clean(home) {
				return path
			}
		}
	}
	return ifFolder(filepath.Join(home, "Documents"))
}
