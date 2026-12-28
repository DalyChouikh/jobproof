package career

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/DalyChouikh/jobproof/internal/terms"
)

const (
	bullets      = "•▪◦●‣∙⁃■□➢➤✓*–—-"
	between      = " · " // joins the lines that make a title
	mostTitle    = 3     // lines
	longestTitle = 160
	wrapped      = 0.7 // a line this close to the longest one goes on in the next line
)

var (
	bulletRE  = regexp.MustCompile(`^(?:[•▪◦●‣∙⁃■□➢➤✓*]\s*|[–—-]\s+|o\s+)`)
	twoParts  = regexp.MustCompile(`(?i)[,|@]| [–—-] | (?:at|chez|bei|en) `)
	nameFirst = regexp.MustCompile(`^[\pL\d][^:|]{1,50}(?::\s| \| | [–—-] )\S`)
)

type row struct {
	text   string
	bullet bool
	dates  dated
	dated  bool
}

// entriesOf splits a section into its entries. Resumes have no rule for this, so it
// only uses what is clear: dates and bullets. clear is false when neither helps.
func entriesOf(kind Kind, lines []string, longest int) (entries []Entry, clear bool) {
	rows := make([]row, 0, len(lines))
	for _, l := range lines {
		_, _, label := headingOf(l) // "Technologies: Go, Docker" belongs to the entry above it
		r := row{text: strings.TrimSpace(bulletRE.ReplaceAllString(l, "")), bullet: label || bulletRE.MatchString(l)}
		if r.text == "" {
			continue
		}
		if !r.bullet || kind == Certificate || kind == Other {
			r.dates, r.dated = findDates(r.text)
		}
		if n := len(rows); n > 0 && !r.bullet && goesOn(rows[n-1], r, longest) {
			rows[n-1].text += " " + r.text
			continue
		}
		rows = append(rows, r)
	}
	starts := startsOf(kind, rows)
	if len(starts) == 0 {
		return nil, false
	}
	for i, from := range starts {
		to := len(rows)
		if i+1 < len(starts) {
			to = starts[i+1]
		}
		if e, ok := entryOf(kind, rows[from:to]); ok {
			entries = append(entries, e)
		}
	}
	return entries, len(entries) > 0 && starts[0] == 0
}

func goesOn(before, r row, longest int) bool {
	first, _ := utf8.DecodeRuneInString(r.text)
	switch {
	case r.dated || !before.bullet:
		return false
	case unicode.IsLower(first) || first == '(':
		return true
	}
	full := float64(utf8.RuneCountInString(before.text)) >= wrapped*float64(longest)
	return full && !strings.ContainsAny(before.text[len(before.text)-1:], ".!;:")
}

func startsOf(kind Kind, rows []row) []int {
	var starts, dates []int
	hasBullets := false
	for i, r := range rows {
		if r.dated {
			dates = append(dates, i)
		}
		hasBullets = hasBullets || r.bullet
	}
	switch {
	case kind == Certificate || kind == Other:
		for i := range rows { // one line each
			starts = append(starts, i)
		}
	case hasBullets:
		for i, r := range rows {
			if !r.bullet && (i == 0 || rows[i-1].bullet) {
				starts = append(starts, i)
			}
		}
		starts = splitHeads(rows, starts)
	case len(dates) > 0:
		// The lines above the first date show how the others are written, too.
		above := min(dates[0], mostTitle)
		for i, d := range dates {
			if s := d - above; i == 0 || s > dates[i-1] {
				starts = append(starts, max(0, s))
			}
		}
	default:
		for i, r := range rows {
			if nameFirst.MatchString(r.text) {
				starts = append(starts, i)
			}
		}
	}
	return starts
}

// splitHeads finds entries without bullets between those that have them: a second
// date in the lines above the bullets starts another entry.
func splitHeads(rows []row, starts []int) []int {
	var out []int
	for i, from := range starts {
		to := len(rows)
		if i+1 < len(starts) {
			to = starts[i+1]
		}
		out = append(out, from)
		first := -1
		for j := from; j < to && !rows[j].bullet; j++ {
			if !rows[j].dated {
				continue
			}
			if first < 0 {
				first = j
				continue
			}
			if s := j - (first - from); s > out[len(out)-1] {
				out = append(out, s)
			}
		}
	}
	return out
}

func entryOf(kind Kind, rows []row) (Entry, bool) {
	e := Entry{Kind: kind}
	var title []string
	inTitle, complete := true, false
	for i, r := range rows {
		text := r.text
		inTitle = inTitle && !complete && (!r.bullet || i == 0) && len(title) < mostTitle && utf8.RuneCountInString(strings.Join(title, between)+text) <= longestTitle
		if r.dated && e.From == "" && e.To == "" {
			e.From, e.To, text = r.dates.from, r.dates.to, r.dates.rest
			complete = twoParts.MatchString(text) || len(title) > 0
		}
		switch {
		case text == "":
		case inTitle:
			title = append(title, text)
		default:
			e.Lines = append(e.Lines, text)
		}
	}
	e.Title = strings.Join(slices.Compact(title), between)
	if e.Title == "" && len(e.Lines) > 0 {
		e.Title, e.Lines = e.Lines[0], e.Lines[1:]
	}
	return e, strings.ContainsFunc(e.Title, unicode.IsLetter)
}

var (
	projectWord     = regexp.MustCompile(`(?i)\b(project|projet|projekt|proyecto|app|website)\b`)
	certificateWord = regexp.MustCompile(`(?i)(certifi|zertifi|licen[sc]e in)`)
)

// FromLine makes one entry from what a person types, such as "Backend intern at
// Northwind Labs, June to August 2026". They confirm it before it is saved.
func FromLine(line string) Entry {
	e := Entry{Kind: Job, Title: strings.TrimSpace(line)}
	if d, ok := findDates(line); ok {
		e.From, e.To, e.Title = d.from, d.to, d.rest
	}
	switch {
	case certificateWord.MatchString(line):
		e.Kind = Certificate
	case len(terms.FindDegrees(line)) > 0 || schoolName.MatchString(line):
		e.Kind = Education
	case projectWord.MatchString(line):
		e.Kind = Project
	}
	return e
}
