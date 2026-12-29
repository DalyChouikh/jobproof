// Package paper lays out a resume or a letter on A4, as a Word file or as a page that
// a browser can print.
package paper

import (
	"cmp"
	"regexp"
	"slices"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/link"
)

type Style int

const (
	Text Style = iota
	Name
	Headline
	Contact
	Heading
	Entry
	Detail // under an entry: the place, the tools and the dates
	Bullet
	Strong
)

// Line is one paragraph, from left to right and without columns, because the programs
// that read applications lose what stands beside it. Lead is a bold start.
type Line struct {
	Style Style
	Lead  string
	Text  string
	Links []link.Link
}

const linkColour = "1F3A68"

// Room is how close the lines stand.
type Room int

const (
	Wide  Room = iota // a letter
	Close             // a resume
	Tight             // a resume on one page
)

type Page struct {
	Title    string
	Author   string
	Language string // a code, such as "en"
	Room     Room
	Lines    []Line
}

func (p *Page) Add(style Style, text string) {
	p.Lines = append(p.Lines, Line{Style: style, Text: text})
}

var address = regexp.MustCompile(`https?://[^\s|·,;]+|[\w.+-]+@[\w-]+(?:\.[\w-]+)+`)

type run struct{ text, link string }

type stretch struct {
	from, to int
	run      run
}

// runs splits off web and mail addresses, and the words that have a link.
func runs(l Line) []run {
	var found []stretch
	add := func(from, to int, r run) {
		if !slices.ContainsFunc(found, func(s stretch) bool { return from < s.to && s.from < to }) {
			found = append(found, stretch{from, to, r})
		}
	}
	for _, x := range l.Links {
		if i := strings.Index(l.Text, x.Words); x.Words != "" && i >= 0 {
			add(i, i+len(x.Words), run{x.Words, x.URL})
		}
	}
	for _, at := range address.FindAllStringIndex(l.Text, -1) {
		a := l.Text[at[0]:at[1]]
		if strings.Contains(a, "://") {
			add(at[0], at[1], run{Shown(a), a})
		} else {
			add(at[0], at[1], run{a, "mailto:" + a})
		}
	}
	slices.SortFunc(found, func(a, b stretch) int { return cmp.Compare(a.from, b.from) })
	var out []run
	last := 0
	for _, s := range found {
		if s.from > last {
			out = append(out, run{text: l.Text[last:s.from]})
		}
		out = append(out, s.run)
		last = s.to
	}
	if last < len(l.Text) {
		out = append(out, run{text: l.Text[last:]})
	}
	return out
}

// Shown is a web address as people write it.
func Shown(url string) string {
	if _, after, ok := strings.Cut(url, "://"); ok {
		url = after
	}
	return strings.TrimSuffix(strings.TrimPrefix(url, "www."), "/")
}
