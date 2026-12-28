// Package when reads months and dates in English, French, German and Spanish.
package when

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Month is a calendar month written YYYY-MM. The zero value means "not known".
type Month string

var monthNames = map[string]int{}

func init() {
	for i, list := range []string{
		"january,jan,janvier,janv,januar,jänner,enero", "february,feb,février,fevrier,févr,fev,februar,febrero",
		"march,mar,mars,märz,maerz,marzo", "april,apr,avril,avr,abril", "may,mai,mayo", "june,jun,juin,juni,junio",
		"july,jul,juillet,juil,juli,julio", "august,aug,août,aout,agosto", "september,sept,sep,septembre,septiembre",
		"october,oct,octobre,oktober,okt,octubre", "november,nov,novembre,noviembre", "december,dec,décembre,decembre,déc,dezember,dez,diciembre",
	} {
		for _, n := range strings.Split(list, ",") {
			monthNames[n] = i + 1
		}
	}
}

const nameRE = `(january|janvier|januar|jänner|janv|jan|enero|february|février|fevrier|februar|febrero|févr|feb|fev|march|mars|märz|maerz|marzo|mar|april|avril|abril|apr|avr|may|mayo|mai|june|juin|juni|junio|jun|july|juillet|juli|julio|juil|jul|august|août|aout|agosto|aug|september|septembre|septiembre|sept|sep|october|octobre|oktober|octubre|oct|okt|november|novembre|noviembre|nov|december|décembre|decembre|dezember|diciembre|déc|dec|dez)`

var (
	dayMonthYear = regexp.MustCompile(`(?i)\b(\d{1,2})(?:st|nd|rd|th|er|\.)?\s+(?:of\s+|de\s+)?` + nameRE + `\.?,?\s+(?:de\s+)?(20\d\d)\b`)
	monthDayYear = regexp.MustCompile(`(?i)(?:^|[^\pL])` + nameRE + `\.?\s+(\d{1,2})(?:st|nd|rd|th)?,?\s+(20\d\d)\b`)
	iso          = regexp.MustCompile(`\b(20\d\d)-(\d\d)-(\d\d)\b`)
	dotted       = regexp.MustCompile(`\b(\d{1,2})[./](\d{1,2})[./](20\d\d)\b`)
	isoMonth     = regexp.MustCompile(`\b(20\d\d)-(0[1-9]|1[0-2])\b`)
	slashMonth   = regexp.MustCompile(`(?:^|[^\d./])(0?[1-9]|1[0-2])/(20\d\d)\b`)
	nameYear     = regexp.MustCompile(`(?i)(?:^|[^\pL])` + nameRE + `\.?(?:\s*,?\s*(?:de\s+)?(20\d\d))?(?:$|[^\pL])`)
)

// Num returns 1 to 12 for a month name, or 0.
func Num(name string) int { return monthNames[strings.ToLower(strings.Trim(name, "."))] }

// Of builds a Month.
func Of(year, month int) Month { return Month(fmt.Sprintf("%04d-%02d", year, month)) }

// FromDate cuts a YYYY-MM-DD date to its month.
func FromDate(d string) Month {
	if len(d) >= 7 {
		return Month(d[:7])
	}
	return ""
}

// Index counts months, so that two of them can be compared and subtracted.
func (m Month) Index() int {
	if len(m) != 7 {
		return 0
	}
	y, _ := strconv.Atoi(string(m[:4]))
	n, _ := strconv.Atoi(string(m[5:]))
	return y*12 + n - 1
}

// Valid reports whether m is a real month.
func (m Month) Valid() bool {
	_, err := time.Parse("2006-01", string(m))
	return err == nil
}

// String writes "February 2027".
func (m Month) String() string {
	t, err := time.Parse("2006-01", string(m))
	if err != nil {
		return string(m)
	}
	return t.Format("January 2006")
}

// Range writes "February to April 2027".
func Range(from, to Month) string {
	switch {
	case from == to || to == "":
		return from.String()
	case from[:4] == to[:4]:
		return strings.TrimSuffix(from.String(), " "+string(from[:4])) + " to " + to.String()
	}
	return from.String() + " to " + to.String()
}

// Dates finds full dates as YYYY-MM-DD, in order.
func Dates(s string) []string {
	type hit struct {
		at int
		d  string
	}
	var hits []hit
	add := func(at, y, m, d int) {
		t := time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC)
		if t.Year() == y && int(t.Month()) == m && t.Day() == d {
			hits = append(hits, hit{at, t.Format("2006-01-02")})
		}
	}
	n := func(x string) int { v, _ := strconv.Atoi(x); return v }
	for _, m := range iso.FindAllStringSubmatchIndex(s, -1) {
		add(m[0], n(s[m[2]:m[3]]), n(s[m[4]:m[5]]), n(s[m[6]:m[7]]))
	}
	for _, m := range dayMonthYear.FindAllStringSubmatchIndex(s, -1) {
		add(m[0], n(s[m[6]:m[7]]), Num(s[m[4]:m[5]]), n(s[m[2]:m[3]]))
	}
	for _, m := range monthDayYear.FindAllStringSubmatchIndex(s, -1) {
		add(m[2], n(s[m[6]:m[7]]), Num(s[m[2]:m[3]]), n(s[m[4]:m[5]]))
	}
	for _, m := range dotted.FindAllStringSubmatchIndex(s, -1) { // European order: day, month, year
		add(m[0], n(s[m[6]:m[7]]), n(s[m[4]:m[5]]), n(s[m[2]:m[3]]))
	}
	for i := range hits { // keep the order of the text
		for j := i; j > 0 && hits[j].at < hits[j-1].at; j-- {
			hits[j], hits[j-1] = hits[j-1], hits[j]
		}
	}
	out := make([]string, len(hits))
	for i, h := range hits {
		out[i] = h.d
	}
	return out
}

// Months finds the months named in s, in order. A month without a year takes the
// year of the next one that has it ("January to March 2027"), else the next time
// that month comes after now.
func Months(s string, now time.Time) []Month {
	if d := Dates(s); len(d) > 0 {
		out := make([]Month, 0, len(d))
		for _, x := range d {
			out = append(out, FromDate(x))
		}
		return out
	}
	var out []Month
	for _, m := range isoMonth.FindAllStringSubmatch(s, -1) {
		out = append(out, Month(m[0]))
	}
	for _, m := range slashMonth.FindAllStringSubmatch(s, -1) {
		mo, _ := strconv.Atoi(m[1])
		y, _ := strconv.Atoi(m[2])
		out = append(out, Of(y, mo))
	}
	if len(out) > 0 {
		return out
	}
	type nm struct{ month, year int }
	var found []nm
	for from := 0; from < len(s); {
		m := nameYear.FindStringSubmatchIndex(s[from:])
		if m == nil {
			break
		}
		name := s[from+m[2] : from+m[3]]
		// "may", "mar" and "sep" are also words: count them only when capitalised or dated.
		year := 0
		if m[4] >= 0 {
			year, _ = strconv.Atoi(s[from+m[4] : from+m[5]])
		}
		low := strings.ToLower(name)
		if !(year == 0 && (low == "may" || low == "mar" || low == "mai") && name == low) {
			found = append(found, nm{Num(name), year})
		}
		from += m[3]
	}
	for i := range found {
		if found[i].year == 0 {
			for j := i + 1; j < len(found); j++ {
				if found[j].year != 0 {
					found[i].year = found[j].year
					if found[i].month > found[j].month {
						found[i].year--
					}
					break
				}
			}
		}
		if found[i].year == 0 {
			found[i].year = now.Year()
			if found[i].month < int(now.Month()) {
				found[i].year++
			}
			if i > 0 && Of(found[i].year, found[i].month).Index() < Of(found[i-1].year, found[i-1].month).Index() {
				found[i].year = found[i-1].year
				if found[i].month < found[i-1].month {
					found[i].year++
				}
			}
		}
		out = append(out, Of(found[i].year, found[i].month))
	}
	return out
}

// HasMonth reports whether s names a month or a numeric date.
func HasMonth(s string) bool {
	return nameYear.MatchString(s) || dotted.MatchString(s) || iso.MatchString(s) || isoMonth.MatchString(s) || slashMonth.MatchString(s)
}
