// Package paper lays out a resume or a letter on A4, as a Word file or as a page that
// a browser can print.
package paper

import (
	"regexp"
	"strings"
)

type Style int

const (
	Text Style = iota
	Name
	Contact
	Heading
	Entry
	Bullet
	Strong
)

// Line is one paragraph. Right stands at the end of its line, such as a date.
type Line struct {
	Style Style
	Text  string
	Right string
}

type Page struct {
	Title    string
	Author   string
	Language string // a code, such as "en"
	Dense    bool   // a resume, which has little room
	Lines    []Line
}

func (p *Page) Add(style Style, text string) {
	p.Lines = append(p.Lines, Line{Style: style, Text: text})
}

var address = regexp.MustCompile(`https?://[^\s|·,;]+|[\w.+-]+@[\w-]+(?:\.[\w-]+)+`)

type run struct{ text, link string }

// runs splits off web and mail addresses, which people want to click.
func runs(text string) []run {
	var out []run
	last := 0
	for _, at := range address.FindAllStringIndex(text, -1) {
		if at[0] > last {
			out = append(out, run{text: text[last:at[0]]})
		}
		a := text[at[0]:at[1]]
		if strings.Contains(a, "://") {
			_, shown, _ := strings.Cut(a, "://")
			out = append(out, run{strings.TrimSuffix(strings.TrimPrefix(shown, "www."), "/"), a})
		} else {
			out = append(out, run{a, "mailto:" + a})
		}
		last = at[1]
	}
	if last < len(text) {
		out = append(out, run{text: text[last:]})
	}
	return out
}
