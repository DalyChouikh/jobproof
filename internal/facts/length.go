package facts

import (
	"strconv"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/pattern"
)

var (
	number      = `(\d{1,2}|one|two|three|four|five|six|seven|eight|nine|ten|twelve|deux|trois|quatre|cinq|sept|huit|drei|vier|fünf|sechs|acht|zwölf)`
	monthsRE    = pattern.MustCompile(`(?i)` + number + `\s*(?:months?\s*)?(?:(-|–|to|or|à|ou|bis|oder|/)\s*` + number + `)?[\s\-‑]*(?:\+\s*)?(?:months?|mois|monate?n?|meses)(?:$|[^\pL])`)
	lengthTalk  = pattern.MustCompile(`(?i)(\bduration\b|\bdurée\b|\bdauer\b|\bduración\b|\blength\b|zeitraum|\bfor (?:a period|\d|` + `six|three|four|five)|internships?|\bstages?\b|praktik|intern\b|working student|commit|period of|full[- ]time role|minimum|at least|mindestens|au moins|contract|pfe\b|recommended)`)
	notLength   = pattern.MustCompile(`(?i)(per month|a month|/ ?month|monthly|par mois|pro monat|/ ?monat|€|\beur\b|\bvacation|holiday|\bdays? off|\bleave\b|after \w+ months|once you|\bprobation|last \w+ months|past \w+ months|within (?:the )?(?:first |next )?\w+ months|months? ago|livrée?s? en|in (?:just |only )?\w+ months\b|over the (?:last|past)|every \w+ months|raised|experience|erfahrung|expérience|months? of (?:continuous )?(?:employment|work)|notice|\bretain|retention|(?:your|personal) data|gespeichert|aufbewahr|conserv[ée])`)
	atLeast     = pattern.MustCompile(`(?i)(at least|minimum|\bmin\.?\b|mindestens|au moins|or (?:more|longer)|\+)`)
	upTo        = pattern.MustCompile(`(?i)(up to|jusqu|bis zu|maximum|\bmax\.?\b|at most|hasta)`)
	numberWords = map[string]int{"one": 1, "two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "seven": 7, "eight": 8, "nine": 9, "ten": 10, "twelve": 12, "un": 1, "une": 1, "deux": 2, "trois": 3, "quatre": 4, "cinq": 5, "sept": 7, "huit": 8, "ein": 1, "eine": 1, "einen": 1, "zwei": 2, "drei": 3, "vier": 4, "fünf": 5, "sechs": 6, "acht": 8, "zwölf": 12, "uno": 1, "dos": 2, "tres": 3, "cuatro": 4, "cinco": 5, "dois": 2, "três": 3, "quatro": 4}
)

var (
	durationWord       = pattern.MustCompile(`(?i)(\bduration\b|\bdurée\b|\bdauer\b|\bduración\b|zeitraum)`)
	orLonger           = pattern.MustCompile(`(?i)(?:^[\s,(]*(?:or (?:more|longer|above)|minimum|min\b|at least|\+|oder (?:mehr|länger)|ou plus|o más)|\bexten(?:d|sion)|verlänger|prolong|renouvel|prorrog|ampliab)`)
	atMost             = pattern.MustCompile(`(?i)^[\s,(]*(?:maximum|max\b|at most)`)
	another            = pattern.MustCompile(`(?i)^\W*(?:or|ou|oder|o)\s+(?:an? |une? |eine? )?$`)
	weeksRE            = pattern.MustCompile(`(?i)(?:\bduration|\bdurée|\bdauer|\bduración)[^.;]{0,30}?(\d{1,2})(?:\s*(?:-|–|to|à|bis)\s*(\d{1,2}))?[\s\-‑]*(?:weeks?|wochen|semaines|semanas)\b|(\d{1,2})[\s\-‑]*(?:weeks?|wochen|semaines)\s+(?:(?:paid|unpaid|long|summer|full[- ]time|remote) ){0,2}(?:internship|program|praktikum|stage)`)
	internshipWord     = pattern.MustCompile(`(?i)(internship|\bstage\b|praktikum)`)
	monthsOfInternship = pattern.MustCompile(`(?i)` + number + `[\s\-‑]*(?:months?|mois|monate?n?)[\s-]*(?:\(?\w+\)?\s+){0,3}(?:internship|stage|praktikum)`)
)

func toInt(s string) int {
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	return numberWords[strings.ToLower(s)]
}

func findLength(list []string) *Length {
	var best *Length
	bestRank := 0
	for i, s := range list {
		l := inMonths(s)
		if l == nil {
			l = inWeeks(s)
		}
		if l == nil {
			continue
		}
		if notLength.MatchString(s) && !durationWord.MatchString(s) {
			// A long line can hold both: keep going only if the length stands apart.
			if !monthsOfInternship.MatchString(s) {
				continue
			}
		}
		if i > 0 && !lengthTalk.MatchString(s) {
			continue
		}
		rank := 1
		if durationWord.MatchString(s) {
			rank = 3
		} else if i == 0 || internshipWord.MatchString(s) {
			rank = 2
		}
		if rank > bestRank {
			best, bestRank = l, rank
		}
	}
	return best
}

func inMonths(s string) *Length {
	all := monthsRE.FindAllStringSubmatchIndex(s, -1)
	if all == nil {
		return nil
	}
	m := all[0]
	l := &Length{Quote: s}
	if l.Min, l.Max = span(s, m); l.Min == 0 || l.Min > 24 {
		return nil
	}
	before, after := s[max(0, m[0]-25):m[1]], s[m[1]-1:]
	switch {
	case orLonger.MatchString(after):
		l.Max = 0
	case l.Max > l.Min:
	case atLeast.MatchString(before):
		l.Max = 0
	case upTo.MatchString(before) || atMost.MatchString(after):
		l.Min = 1
	}
	for i := 1; i < len(all) && l.Max > 0 && another.MatchString(s[all[i-1][1]-1:all[i][0]]); i++ {
		least, most := span(s, all[i])
		l.Min, l.Max = min(l.Min, least), max(l.Max, most)
	}
	return l
}

func span(s string, m []int) (least, most int) {
	least = toInt(s[m[2]:m[3]])
	if m[6] >= 0 {
		return least, max(least, toInt(s[m[6]:m[7]]))
	}
	return least, least
}

func inWeeks(s string) *Length {
	m := weeksRE.FindStringSubmatch(s)
	if m == nil {
		return nil
	}
	months := func(weeks string) int { return (toInt(weeks)*12 + 26) / 52 }
	least := months(m[1] + m[3])
	if least == 0 {
		return nil
	}
	return &Length{Min: least, Max: max(least, months(m[2])), Quote: s}
}
