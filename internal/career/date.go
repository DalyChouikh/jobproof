package career

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/DalyChouikh/jobproof/internal/when"
)

// Date is as exact as the resume is: "2026-06", "2026", or "now".
type Date string

const Now Date = "now"

func (d Date) hasMonth() bool { return len(d) == len("2006-01") }

func (d Date) Year() int {
	y, _ := strconv.Atoi(strings.SplitN(string(d), "-", 2)[0])
	return y
}

func (d Date) Valid() bool {
	if d == "" || d == Now {
		return true
	}
	return validDate.MatchString(string(d))
}

var validDate = regexp.MustCompile(`^(19|20)\d\d(-(0[1-9]|1[0-2]))?$`)

func (d Date) first(now time.Time) int {
	if d.hasMonth() || d == Now {
		return d.month(now)
	}
	return when.Of(d.Year(), 1).Index()
}

func (d Date) last(now time.Time) int {
	if d.hasMonth() || d == Now {
		return d.month(now)
	}
	return min(when.Of(d.Year(), 12).Index(), max(d.first(now), Now.month(now)))
}

func (d Date) month(now time.Time) int {
	if d == Now {
		return when.Of(now.Year(), int(now.Month())).Index()
	}
	return when.Month(d).Index()
}

func (d Date) String() string {
	switch {
	case d == Now:
		return "now"
	case d.hasMonth():
		return when.Month(d).String()
	}
	return string(d)
}

// Dates is empty when nothing is known.
func (e Entry) Dates() string {
	switch {
	case e.From == "":
		return e.To.String()
	case e.To == "" || e.To == e.From:
		return e.From.String()
	}
	return e.From.String() + " to " + e.To.String()
}

const (
	monthName = `(?:january|janvier|januar|jänner|janv|jan|enero|february|février|fevrier|februar|febrero|févr|feb|fev|march|mars|märz|marzo|mar|april|avril|abril|apr|avr|may|mayo|mai|june|juin|juni|junio|jun|july|juillet|juli|julio|juil|jul|august|août|aout|agosto|aug|september|septembre|septiembre|sept|sep|october|octobre|oktober|octubre|oct|okt|november|novembre|noviembre|nov|december|décembre|decembre|dezember|diciembre|déc|dec|dez)\.?`
	fullYear  = `(?:19|20)\d\d`
	nowWord   = `(?:present|présent|now|today|current(?:ly)?|ongoing|heute|laufend|aujourd['’]hui|actuel(?:lement)?|en cours|maintenant|ce jour|presente|actual(?:idad|mente)?|hoy)`
	oneDate   = `(?:` + monthName + `\s*,?\s*(?:de\s+)?` + fullYear + `|(?:0?[1-9]|1[0-2])\s?[/.]\s?` + fullYear + `|` + fullYear + `[-/.](?:0[1-9]|1[0-2])|` + fullYear + `)`
	dash      = `\s*(?:-|–|—|−|→|~|to|until|till|bis|à|au|jusqu['’]à|a|hasta)\s*`
)

var (
	rangeRE = regexp.MustCompile(`(?i)(?:^|[^\pL\d/.-])\(?((?:` + oneDate + `|` + monthName + `|(?:0?[1-9]|1[0-2])))` + dash + `(` + oneDate + `|` + nowWord + `)\)?(?:$|[^\pL\d/])`)
	shortRE = regexp.MustCompile(`(?i)(?:^|[^\pL\d/.-])\(?((?:0?[1-9]|1[0-2])/\d\d)` + dash + `((?:0?[1-9]|1[0-2])/\d\d|` + nowWord + `)\)?(?:$|[^\pL\d/])`)
	sinceRE = regexp.MustCompile(`(?i)(?:^|[^\pL])\(?((?:since|depuis|seit|desde)\s+` + oneDate + `)\)?(?:$|[^\pL\d/])`)
	endsRE  = regexp.MustCompile(`(?i)(?:^|[^\pL])\(?((?:expected|expected graduation:?|graduation:?|voraussichtlich|prévu(?:e)?(?: en)?|until|bis|jusqu['’]en)\s+` + oneDate + `)\)?(?:$|[^\pL\d/])`)
	aloneRE = regexp.MustCompile(`(?i)(?:^|[\s(|,·•–—-])(` + oneDate + `)\)?\s*$`)
	nowRE   = regexp.MustCompile(`(?i)^` + nowWord + `$`)

	expectedRE = regexp.MustCompile(`(?i)^\)?[\s,]*\(?(?:expected|anticipated|voraussichtlich|geplant|prévue?|en cours|previst[oa])\)?\s*(?:$|([|·,]))`)
	nameRE     = regexp.MustCompile(`(?i)^(` + monthName + `)\s*,?\s*(?:de\s+)?(` + fullYear + `)?$`)
	dateRE     = regexp.MustCompile(`(?i)` + oneDate + `$`)
	yearRE     = regexp.MustCompile(fullYear)
	numRE      = regexp.MustCompile(`\d+`)
)

type dated struct {
	from, to Date
	rest     string // the line without its dates
}

// findDates reads the dates of one line. ok is false when there are none, or when
// they make no sense, such as an end before the start.
func findDates(line string) (d dated, ok bool) {
	cut := func(m []int) string {
		from, to := m[2], m[len(m)-1]
		left, right := strings.TrimRight(line[:from], " (|,·•–—-\t"), strings.TrimLeft(expectedRE.ReplaceAllString(line[to:], "$1"), " )|,·•–—-\t")
		if left == "" || right == "" {
			return left + right
		}
		return left + between + right
	}
	if m := rangeRE.FindStringSubmatchIndex(line); m != nil {
		to := parseDate(line[m[4]:m[5]], "")
		from := parseDate(line[m[2]:m[3]], to)
		if from != "" && to != "" && InOrder(from, to) {
			d := dated{from, to, cut(m)}
			if end, ok := findDates(d.rest); ok && to == Now && end.from == "" { // "2023 - now (expected 09/2027)"
				d.to, d.rest = end.to, end.rest
			}
			return d, true
		}
		return dated{}, false
	}
	if m := shortRE.FindStringSubmatchIndex(line); m != nil {
		from, to := shortDate(line[m[2]:m[3]]), shortDate(line[m[4]:m[5]])
		if InOrder(from, to) {
			return dated{from, to, cut(m)}, true
		}
		return dated{}, false
	}
	if m := sinceRE.FindStringSubmatchIndex(line); m != nil {
		return dated{parseDate(dateRE.FindString(line[m[2]:m[3]]), ""), Now, cut(m)}, true
	}
	if m := endsRE.FindStringSubmatchIndex(line); m != nil {
		return dated{"", parseDate(dateRE.FindString(line[m[2]:m[3]]), ""), cut(m)}, true
	}
	if m := aloneRE.FindStringSubmatchIndex(line); m != nil {
		x := parseDate(line[m[2]:m[3]], "")
		return dated{x, x, cut(m)}, x != ""
	}
	return dated{}, false
}

// InOrder is true as long as nothing shows the opposite.
func InOrder(from, to Date) bool {
	if from == "" || to == "" || to == Now {
		return true
	}
	if !from.hasMonth() || !to.hasMonth() {
		return from.Year() <= to.Year()
	}
	return from <= to
}

// parseDate gives a month without a year the year of the other end: "Sep - Dec 2024".
func parseDate(s string, other Date) Date {
	s = strings.TrimSpace(s)
	if nowRE.MatchString(s) {
		return Now
	}
	if m := nameRE.FindStringSubmatch(s); m != nil {
		n := when.Num(m[1])
		if m[2] != "" {
			y, _ := strconv.Atoi(m[2])
			return Date(when.Of(y, n))
		}
		return within(n, other)
	}
	year := yearRE.FindString(s)
	if year == "" {
		n, _ := strconv.Atoi(s)
		return within(n, other)
	}
	left := numRE.FindString(strings.Replace(s, year, " ", 1))
	if left == "" {
		return Date(year)
	}
	y, _ := strconv.Atoi(year)
	n, _ := strconv.Atoi(left)
	return Date(when.Of(y, n))
}

func within(month int, end Date) Date {
	if month < 1 || month > 12 || !end.hasMonth() {
		return ""
	}
	year := end.Year()
	if Date(when.Of(year, month)) > end {
		year--
	}
	return Date(when.Of(year, month))
}

func shortDate(s string) Date {
	month, year, ok := strings.Cut(s, "/")
	if !ok {
		return Now
	}
	m, _ := strconv.Atoi(month)
	y, _ := strconv.Atoi(year)
	return Date(when.Of(2000+y, m))
}
