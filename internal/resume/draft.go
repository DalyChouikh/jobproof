package resume

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/DalyChouikh/jobproof/internal/career"
	"github.com/DalyChouikh/jobproof/internal/link"
	"github.com/DalyChouikh/jobproof/internal/paper"
)

const between = " · "

// Draft is a resume before it's a file. Fit makes it shorter.
type Draft struct {
	Language string // of its lines

	plan     *Plan
	choice   Choice
	wants    wants
	w        wording
	sections []career.Section
	out      []spot // what had no room, the least important first
}

// spot is an entry or a group of skills when it has no line.
type spot struct{ section, item, line int }

const noLine = -1

// Page lays it out in one column, each line as the user wrote it.
func (d *Draft) Page() *paper.Page {
	contact := d.plan.Profile.Contact
	page := &paper.Page{Title: d.w.title + ", " + contact.Name, Author: contact.Name, Language: d.w.code, Room: d.room()}
	page.Add(paper.Name, contact.Name)
	if d.choice.Headline != "" {
		page.Add(paper.Headline, d.choice.Headline)
	}
	page.Add(paper.Contact, contact.Reach)
	if links := d.plan.pages(); len(links) > 0 {
		var shown []string
		for _, l := range links {
			shown = append(shown, l.Words)
		}
		page.Lines = append(page.Lines, paper.Line{Style: paper.Contact, Text: strings.Join(shown, between), Links: links})
	}
	if d.choice.Summary != "" {
		page.Add(paper.Heading, d.w.about)
		page.Add(paper.Text, d.choice.Summary)
	}
	for _, s := range d.shown() {
		page.Add(paper.Heading, s.Heading)
		for _, g := range s.Groups {
			l := paper.Line{Style: paper.Text, Text: strings.Join(g.Skills, ", ")}
			if g.Name != "" {
				l.Lead = g.Name + ":"
			}
			page.Lines = append(page.Lines, l)
		}
		for _, l := range s.Lines {
			page.Add(paper.Text, l)
		}
		for _, e := range s.Entries {
			page.Lines = append(page.Lines, d.entry(e)...)
		}
	}
	return page
}

// pages are the user's own links in the words of the closest resume, then those that they
// gave jobproof later.
func (p *Plan) pages() []link.Link {
	same := func(a, b string) bool { return strings.EqualFold(paper.Shown(a), paper.Shown(b)) }
	var out []link.Link
	for _, l := range p.Sheet.Links {
		if slices.ContainsFunc(p.Profile.Links, func(own string) bool { return same(own, l.URL) }) {
			if l.Words == "" {
				l.Words = paper.Shown(l.URL)
			}
			out = append(out, l)
		}
	}
	for _, own := range p.Profile.Links {
		if !slices.ContainsFunc(out, func(l link.Link) bool { return same(own, l.URL) }) {
			out = append(out, link.Link{Words: paper.Shown(own), URL: own})
		}
	}
	return out
}

// entry has its name on a line of its own, and the place, the tools and the dates on the
// next one.
func (d *Draft) entry(e career.Entry) []paper.Line {
	head, details := e.Head()
	inTitle, elsewhere := split(e, head)
	about := []string{details}
	text := strings.Join(append([]string{details}, e.Lines...), "\n")
	for i, l := range elsewhere {
		if !strings.Contains(text, l.Words) || l.Words == "" {
			elsewhere[i].Words = siteName(l.URL)
			about = append(about, elsewhere[i].Words)
		}
	}
	about = slices.DeleteFunc(append(about, d.w.dates(e, d.plan.Now)), func(s string) bool { return s == "" })
	line := strings.Join(about, between)
	if len(e.Lines) == 0 && (e.Kind == career.Certificate || e.Kind == career.Other) {
		if line != "" {
			head += between + line
		}
		return []paper.Line{{Style: paper.Bullet, Text: head, Links: slices.Concat(inTitle, elsewhere)}}
	}
	out := []paper.Line{{Style: paper.Entry, Text: head, Links: inTitle}}
	if line != "" {
		out = append(out, paper.Line{Style: paper.Detail, Text: line, Links: elsewhere})
	}
	for _, l := range e.Lines {
		out = append(out, paper.Line{Style: paper.Bullet, Text: l, Links: elsewhere})
	}
	return out
}

var lastBracket = regexp.MustCompile(`\(([^()]+)\)$`)

// split keeps links off the name of an entry, because some programs lose words that are
// links. Only a remark in brackets behind the name may have one: "(Credly badge)".
func split(e career.Entry, head string) (inTitle, elsewhere []link.Link) {
	remark := lastBracket.FindStringSubmatch(head)
	for _, l := range e.Links {
		if remark != nil && strings.Contains(l.Words, remark[1]) && len(inTitle) == 0 {
			inTitle = append(inTitle, link.Link{Words: remark[1], URL: l.URL})
			continue
		}
		elsewhere = append(elsewhere, l)
	}
	return inTitle, elsewhere
}

var sites = []struct{ address, name string }{
	{"github.com", "GitHub"}, {"gitlab.com", "GitLab"}, {"credly.com", "Credly badge"}, {"linkedin.com", "LinkedIn"}, {"coursera.org", "Coursera"},
	{"udemy.com", "Udemy"}, {"kaggle.com", "Kaggle"}, {"huggingface.co", "Hugging Face"}, {"npmjs.com", "npm"}, {"pypi.org", "PyPI"},
	{"youtube.com", "YouTube"}, {"youtu.be", "YouTube"}, {"play.google.com", "Google Play"}, {"apps.apple.com", "App Store"}, {"learn.microsoft.com", "Microsoft Learn"},
}

func siteName(url string) string {
	host, _, _ := strings.Cut(paper.Shown(url), "/")
	for _, s := range sites {
		if host == s.address || strings.HasSuffix(host, "."+s.address) {
			return s.name
		}
	}
	return host
}

func (d *Draft) room() paper.Room {
	if d.choice.Pages == 1 {
		return paper.Tight
	}
	return paper.Close
}

// sizes, in points, are close to what a browser and Word make of a page. The files tell
// how many pages it really has.
type sizes struct{ pageHeight, lineWidth, letter, line, gap float64 }

var sizesOf = map[paper.Room]sizes{
	paper.Close: {757, 493, 10.5, 13.9, 2},
	paper.Tight: {770, 510, 10, 12.4, 1},
}

const (
	headingGap  = 15.5
	entryGap    = 4.7
	bulletSide  = 12.6
	boldIsWider = 1.04
)

// Size is about how many pages it needs.
func (d *Draft) Size() float64 {
	is, h := sizesOf[d.room()], 0.0
	for _, l := range d.Page().Lines {
		size, wider, side, gap := 1.0, 1.0, 0.0, 0.0
		switch l.Style {
		case paper.Name:
			size, wider = 1.8, boldIsWider
		case paper.Headline:
			size, gap = 1.1, is.gap
		case paper.Contact, paper.Text:
			gap = is.gap
		case paper.Heading:
			size, wider, gap = 1.05, boldIsWider, headingGap
		case paper.Entry:
			wider, gap = boldIsWider, entryGap
		case paper.Bullet:
			side = bulletSide
		}
		rows := 1 + int(width(l.Lead+" "+l.Text)*is.letter*size*wider/(is.lineWidth-side))
		h += float64(rows)*is.line*size + gap
	}
	return h / is.pageHeight
}

// width is in units of the letter size, for a font like Calibri.
func width(s string) float64 {
	w := 0.0
	for _, r := range s {
		switch {
		case r == ' ':
			w += 0.23
		case strings.ContainsRune("iljtfrI.,:;'’!|()[]/-·", r):
			w += 0.28
		case strings.ContainsRune("mwMW@%", r):
			w += 0.82
		case unicode.IsUpper(r):
			w += 0.58
		default:
			w += 0.49
		}
	}
	return w
}

// Fit takes out what fits the job least until it needs no more than this many pages, and
// returns false when nothing more can go. Jobs, studies, certificates and the skills in the
// ad stay.
func (d *Draft) Fit(pages float64) bool {
	for d.Size() > pages {
		at, ok := d.least()
		if !ok {
			return false
		}
		d.out = append(d.out, at)
	}
	d.fill(pages)
	return true
}

// fill puts back what still has room, because a whole project can make place for a few lines.
func (d *Draft) fill(pages float64) {
	for i := len(d.out) - 1; i >= 0; i-- {
		all := d.out
		if at := all[i]; at.line != noLine && d.isOut(spot{at.section, at.item, noLine}) {
			continue
		}
		if d.out = slices.Delete(slices.Clone(all), i, i+1); d.Size() > pages {
			d.out = all
		}
	}
}

func (d *Draft) isOut(at spot) bool { return slices.Contains(d.out, at) }

func (d *Draft) shown() []career.Section {
	var out []career.Section
	for i, s := range d.sections {
		groups, entries := s.Groups, s.Entries
		s.Groups, s.Entries = nil, nil
		for j, g := range groups {
			if !d.isOut(spot{i, j, noLine}) {
				s.Groups = append(s.Groups, g)
			}
		}
		for j, e := range entries {
			if !d.isOut(spot{i, j, noLine}) {
				e.Lines = d.linesOf(i, j)
				s.Entries = append(s.Entries, e)
			}
		}
		if len(s.Groups)+len(s.Entries)+len(s.Lines) > 0 {
			out = append(out, s)
		}
	}
	return out
}

func (d *Draft) linesOf(section, item int) []string {
	var out []string
	for k, l := range d.sections[section].Entries[item].Lines {
		if !d.isOut(spot{section, item, k}) {
			out = append(out, l)
		}
	}
	return out
}

// LeftOut is what had no room: the names of entries, those of groups of skills, and how
// many lines of the entries that stayed.
func (d *Draft) LeftOut() (entries, groups []string, lines int) {
	for _, at := range d.out {
		s := d.sections[at.section]
		switch {
		case at.line == noLine && s.Kind == career.SkillList:
			groups = append(groups, s.Groups[at.item].Name)
		case at.line == noLine:
			entries = append(entries, s.Entries[at.item].Name())
		case !d.isOut(spot{at.section, at.item, noLine}):
			lines++
		}
	}
	return entries, groups, lines
}

// decisive lines answer what many internships ask for first, so they stay.
var decisive = regexp.MustCompile(`(?i)\b(mandatory|required for|pfe|obligatoire|convention de stage|pflichtpraktikum|prácticas curriculares)\b`)

// least is the one line, entry or group of skills that is worth least for this job.
func (d *Draft) least() (least spot, ok bool) {
	const first, whole, asked = 3.0, 6.0, 10.0
	worth := map[career.Kind]float64{career.Other: 0, career.Education: 1, career.Project: 2, career.Job: 3, career.SkillList: 4}
	lowest := 0.0
	try := func(at spot, w float64) {
		if !ok || w <= lowest {
			least, lowest, ok = at, w, true
		}
	}
	for i, s := range d.sections {
		for j, g := range s.Groups {
			if at := (spot{i, j, noLine}); g.Name != "" && !d.isOut(at) && d.wants.in(strings.Join(g.Skills, ", ")) == 0 {
				try(at, worth[s.Kind])
			}
		}
		entries := 0
		for j := range s.Entries {
			if !d.isOut(spot{i, j, noLine}) {
				entries++
			}
		}
		for j, e := range s.Entries {
			if d.isOut(spot{i, j, noLine}) {
				continue
			}
			lines, fewest := d.linesOf(i, j), 0
			if s.Kind == career.Job || s.Kind == career.Project {
				fewest = 1
			}
			for k, l := range e.Lines {
				at, w := spot{i, j, k}, worth[s.Kind]
				if d.isOut(at) || decisive.MatchString(l) || len(lines) <= fewest {
					continue
				}
				if l == lines[0] {
					w += first
				}
				if d.wants.in(l) > 0 {
					w += asked
				}
				try(at, w)
			}
			if s.Kind == career.Other && len(lines) == 0 || s.Kind == career.Project && len(lines) <= 1 && entries > 1 {
				w := worth[s.Kind] + whole
				if d.wants.in(e.Title+"\n"+strings.Join(lines, "\n")) > 0 {
					w += asked
				}
				try(spot{i, j, noLine}, w)
			}
		}
	}
	return least, ok
}
