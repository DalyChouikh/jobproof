package document

import (
	"slices"
	"strings"

	"github.com/giraffesyo/pdf"

	"github.com/DalyChouikh/jobproof/internal/link"
)

// While a file is read, two signs that no font uses stand around the words of a link.
const (
	opens     = rune(0x100000)
	closes    = rune(0x108000)
	mostLinks = int(closes - opens)
)

func isSign(r rune) bool { return r >= opens }

func withoutSigns(s string) string {
	return strings.Map(func(r rune) rune {
		if isSign(r) {
			return -1
		}
		return r
	}, s)
}

// marked collects the addresses of a file and gives the signs for each.
type marked struct{ urls []string }

func (m *marked) add(url string) (before, after string, ok bool) {
	i := len(m.urls)
	if url == "" || i >= mostLinks {
		return "", "", false
	}
	m.urls = append(m.urls, url)
	return string(opens + rune(i)), string(closes + rune(i)), true
}

func (m *marked) page(p *pdf.Page) {
	for i := range p.Glyphs {
		p.Glyphs[i].Text = withoutSigns(p.Glyphs[i].Text)
	}
	for _, a := range p.Annotations {
		before, after, ok := m.add(a.URL)
		if !ok {
			continue
		}
		var inside []int
		for i, g := range p.Glyphs {
			if middle := g.X + g.Advance/2; middle >= a.Rect.MinX && middle <= a.Rect.MaxX && g.Y >= a.Rect.MinY-1 && g.Y <= a.Rect.MaxY {
				inside = append(inside, i)
			}
		}
		if len(inside) > 0 {
			first, last := &p.Glyphs[inside[0]], &p.Glyphs[inside[len(inside)-1]]
			first.Text = before + first.Text
			last.Text += after
		}
	}
}

// take finds the words behind each link and removes the signs. A link that goes on in
// the next line counts once, with its first words.
func (m *marked) take(text string) (string, []link.Link) {
	var out []link.Link
	seen := make([]bool, len(m.urls))
	lines := strings.Split(text, "\n")
	for n, line := range lines {
		for i, url := range m.urls {
			_, rest, ok := strings.Cut(line, string(opens+rune(i)))
			if !ok {
				continue
			}
			words, _, _ := strings.Cut(rest, string(closes+rune(i)))
			words = strings.Trim(withoutSigns(words), " |·•,;")
			seen[i] = true
			goesOn := slices.ContainsFunc(out, func(l link.Link) bool { return l.URL == url && l.Line == n-1 })
			if words != "" && !goesOn {
				out = append(out, link.Link{Words: words, URL: url, Line: n})
			}
		}
		lines[n] = strings.TrimSpace(blanks.ReplaceAllString(withoutSigns(line), " "))
	}
	for i, url := range m.urls {
		if !seen[i] {
			out = append(out, link.Link{URL: url, Line: link.NoLine})
		}
	}
	return strings.Join(lines, "\n"), out
}
