package pattern

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

var expressions = []string{
	`(?i)(\bvisas?\b|work permit|arbeitserlaubnis|titre de séjour|n['’]t sponsor)`,
	`(?i)\b(spring|summer|été|frühjahr)\s+(20\d\d)\b`,
	`(?i)(start(?:ing|s)?|begin\w*) (?:date|on|in)\b`,
	`(?i)^\W*(?:up to|bis zu)?\s*(\d+)\s?(€|£|CHF|zł)$`,
	`(?i)(?:a|b|c)+x{2,3}[kK]?s`,
	`(?i)task|risk|S`,
	`\b(?:Nice|NICE)\b`,
	`(?i)(?:^|[^\pL])(cdi|permanent)(?:$|[^\pL])`,
	`(?i)go|\d`,
	`(?i)É|ß|Σ|à la`,
	`[^\P{Cc}\n\t]`,
	`\x{FFFD}`,
	``,
}

func TestTheAnswersStayTheSame(t *testing.T) {
	texts := []string{
		"", "Visa", "no visas here", "You CAN'T SPONSOR", "Titre de Séjour", "TITRE DE SÉJOUR", "summer 2027", "Été 2027", "ÉTÉ 2027",
		"Starting in May", "it begins on Monday", "up to 100 €", "BIS ZU 90 CHF", "50zł", "abcxxs", "bxxxKS", "taſk", "ris\u212A", "ſ", "Nice", "nice",
		"CDI", "a CDI.", "cdix", "GO", "7", "é", "ẞ", "ς", "À LA carte", "\x01", "\xff\xfe visa", "visa\xe2\x84", "K", "\u212A",
	}
	for _, expr := range expressions {
		p, plain := MustCompile(expr), regexp.MustCompile(expr)
		for _, s := range texts {
			same(t, p, plain, s)
		}
	}
}

func same(t *testing.T, p *Pattern, plain *regexp.Regexp, s string) {
	t.Helper()
	with := func(m string) string { return "<" + m + ">" }
	equal := p.MatchString(s) == plain.MatchString(s) &&
		p.FindString(s) == plain.FindString(s) &&
		slices.Equal(p.FindStringIndex(s), plain.FindStringIndex(s)) &&
		slices.Equal(p.FindStringSubmatch(s), plain.FindStringSubmatch(s)) &&
		slices.Equal(p.FindStringSubmatchIndex(s), plain.FindStringSubmatchIndex(s)) &&
		slices.Equal(p.FindAllString(s, -1), plain.FindAllString(s, -1)) &&
		slices.EqualFunc(p.FindAllStringIndex(s, -1), plain.FindAllStringIndex(s, -1), slices.Equal[[]int]) &&
		slices.EqualFunc(p.FindAllStringSubmatch(s, -1), plain.FindAllStringSubmatch(s, -1), slices.Equal[[]string]) &&
		slices.EqualFunc(p.FindAllStringSubmatchIndex(s, -1), plain.FindAllStringSubmatchIndex(s, -1), slices.Equal[[]int]) &&
		p.ReplaceAllString(s, "-") == plain.ReplaceAllString(s, "-") &&
		p.ReplaceAllStringFunc(s, with) == plain.ReplaceAllStringFunc(s, with)
	if !equal {
		t.Errorf("%s answers differently on %q", plain, s)
	}
}

func FuzzTheAnswersStayTheSame(f *testing.F) {
	for _, expr := range expressions {
		f.Add(expr, "You need a visa, starting in summer 2027 for 100 €")
	}
	f.Fuzz(func(t *testing.T, expr, s string) {
		plain, err := regexp.Compile(expr)
		if err != nil || len(expr) > 200 {
			t.Skip()
		}
		same(t, MustCompile(expr), plain, s)
	})
}

func TestItSkipsWhatCannotMatch(t *testing.T) {
	for expr, texts := range map[string]string{
		`(?i)(\bvisas?\b|work permit)`:     "You write Go services in a small team.",
		`(?i)(start|begin)(?:ing)? (date)`: "You start in May.",
		`(?i)salaire|€`:                    "The pay is good.",
	} {
		if p := MustCompile(expr); p.possible(texts) {
			t.Errorf("%s has to run on %q", expr, texts)
		}
	}
	if p := MustCompile(`(?i)` + strings.Repeat(`(?:one|two|three|four)`, 9)); !p.possible(strings.Repeat("three", 9)) {
		t.Error("too many texts to list")
	}
}
