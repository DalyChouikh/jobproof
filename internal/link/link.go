// Package link holds one address behind words of a document.
package link

// Link counts the lines of its text from 0. Line is NoLine for a link without words,
// such as an icon.
type Link struct {
	Words string `yaml:"words,omitempty" json:"words,omitempty"`
	URL   string `yaml:"url" json:"url"`
	Line  int    `yaml:"-" json:"-"`
}

const NoLine = -1
