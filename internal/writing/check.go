package writing

import (
	"cmp"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/DalyChouikh/jobproof/internal/career"
	"github.com/DalyChouikh/jobproof/internal/place"
	"github.com/DalyChouikh/jobproof/internal/posting"
	"github.com/DalyChouikh/jobproof/internal/quote"
	"github.com/DalyChouikh/jobproof/internal/terms"
)

const (
	longestSentence = 30 // words
	longestCopy     = 7  // words in a row that are also in the ad
	fewestRepeated  = 2  // sentences that another application has too
	shortestName    = 3
	fluent          = "C1"
)

// Finding is something to look at before the text goes out. With Fix it's wrong or not
// proven. Without it, it's advice, and Guide says whose.
type Finding struct {
	Fix   bool   `json:"fix"`
	Words string `json:"words,omitempty"`
	Why   string `json:"why"`
	Guide string `json:"guide,omitempty"`
	Link  string `json:"link,omitempty"`
}

func (f Finding) Line() string {
	if f.Words == "" {
		return f.Why
	}
	return "“" + f.Words + "”: " + f.Why
}

// known is what may stand in a text without anybody having made it up.
type known struct {
	user    string // told by the user
	all     string // and what the ad, the question and the greetings say
	skills  []string
	numbers map[string]bool
	lasted  map[length]bool // how long things took, from the user's dates and words
}

type length struct {
	n     int
	years bool
}

var digits = map[string]int{
	"one": 1, "two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "seven": 7, "eight": 8, "nine": 9, "ten": 10,
	"un": 1, "une": 1, "deux": 2, "trois": 3, "quatre": 4, "cinq": 5, "sept": 7, "huit": 8, "neuf": 9, "dix": 10,
	"ein": 1, "einem": 1, "zwei": 2, "drei": 3, "vier": 4, "fünf": 5, "sechs": 6, "sieben": 7, "acht": 8, "neun": 9, "zehn": 10,
	"dos": 2, "tres": 3, "cuatro": 4, "cinco": 5, "seis": 6, "siete": 7, "ocho": 8, "nueve": 9, "diez": 10,
}

var (
	gap        = regexp.MustCompile(`\[[^\]]*\]|\{[^}]*\}|<[^<>]{2,}>|\bX{3,}\b|(?i:\bTODO\b|\blorem ipsum\b)`)
	number     = regexp.MustCompile(`\d+(?:[.,\x{00a0}\x{202f} ]\d{3})*(?:[.,]\d+)?`)
	separators = regexp.MustCompile(`[.,\x{00a0}\x{202f} ]`)
	span       = regexp.MustCompile(`(?i)(?:^|[^\pL\pN])((\d+|` + strings.Join(slices.Sorted(maps.Keys(digits)), "|") + `)(?:\+?\s+|\s?-\s?)(?:(years?|ans?|années?|jahr\pL*|años?)|months?|mois|monat\pL*|mes(?:es)?))(?:$|[^\pL\pN])`)
	fluency    = regexp.MustCompile(`(?i)(?:^|[^\pL])(fluent(?:ly)?|native speaker|bilingual|bilingue|couramment|langue maternelle|fließend\pL*|muttersprach\pL*|verhandlungssicher\pL*|con fluidez|nativo|nativa|bilingüe)(?:$|[^\pL])`)
)

func (b *Brief) remember() known {
	p, o := b.about.Profile, b.Order
	user := []string{o.Why, o.Own, o.To, strings.Join(o.Confirmed, "\n"), strings.Join(o.Questions, "\n"), p.Contact.Name, p.Contact.Reach, strings.Join(p.Links, "\n"), strings.Join(p.Skills, "\n"), p.Degree, b.in.day(b.about.AppliedOn), b.availability()}
	for _, e := range p.Career {
		user = append(user, e.Title, e.Dates(), strings.Join(e.Lines, "\n"))
	}
	for _, l := range p.Languages {
		user = append(user, l.Name+" "+l.Level)
	}
	if p.Study != nil {
		user = append(user, p.Study.School, p.Study.Until)
	}
	for _, f := range b.Facts {
		user = append(user, f.Text)
	}
	k := known{user: strings.Join(user, "\n"), numbers: map[string]bool{}, lasted: map[length]bool{}}
	for _, l := range lengthsIn(k.user) {
		k.lasted[l.length] = true
	}
	k.add(p.Career, b.about.Now)
	for _, e := range p.Career {
		e.Kind = career.Job
		k.add([]career.Entry{e}, b.about.Now)
	}
	ad := b.about.Posting
	k.all = strings.Join([]string{k.user, ad.Title, ad.Company, ad.Location, ad.Text, o.Question, b.Start(), b.Subject()}, "\n")
	k.skills = append(terms.FindSkills(k.user), p.Skills...)
	for _, n := range numbersIn(k.all) {
		k.numbers[n] = true
	}
	return k
}

func (k known) add(entries []career.Entry, now time.Time) {
	least, most := career.Months(entries, now)
	for months := least; months <= most; months++ {
		k.lasted[length{months, false}], k.lasted[length{months / 12, true}] = true, true
	}
}

type said struct {
	words string
	length
}

func lengthsIn(text string) []said {
	var out []said
	for _, m := range span.FindAllStringSubmatch(text, -1) {
		n, ok := digits[strings.ToLower(m[2])]
		if !ok {
			n, _ = strconv.Atoi(m[2])
		}
		out = append(out, said{m[1], length{n, m[3] != ""}})
	}
	return out
}

func numbersIn(text string) []string {
	var out []string
	for _, n := range number.FindAllString(text, -1) {
		out = append(out, separators.ReplaceAllString(n, ""))
	}
	return out
}

func (k known) skill(name string) bool {
	return slices.ContainsFunc(k.skills, func(s string) bool { return strings.EqualFold(s, name) })
}

// Check looks for what the user never told jobproof, for what a form refuses, and for
// what the guides advise against. What to fix comes first.
func (b *Brief) Check(text string) []Finding {
	var out []Finding
	fix := func(words, why string, args ...any) {
		out = append(out, Finding{Fix: true, Words: words, Why: fmt.Sprintf(why, args...)})
	}
	if strings.TrimSpace(text) == "" {
		fix("", "There is no text yet.")
		return out
	}
	for _, g := range unique(gap.FindAllString(text, -1)) {
		fix(g, "This is still a gap. Fill it or take it out.")
	}
	written := gap.ReplaceAllString(text, " ")
	b.checkLength(written, fix)
	free := b.withoutNames(written)
	b.checkFacts(free, fix)
	b.checkOthers(free, fix)
	out = append(out, b.advise(written, free, written == text)...)
	slices.SortStableFunc(out, func(a, b Finding) int { return cmp.Compare(rank(a), rank(b)) })
	return out
}

func rank(f Finding) int {
	if f.Fix {
		return 0
	}
	return 1
}

func (b *Brief) checkLength(text string, fix func(string, string, ...any)) {
	words, characters := Size(text)
	if most := b.Limit.Words; most > 0 && words > most {
		fix("", "It has %d words, and the form allows %d.", words, most)
	}
	if most := b.Limit.Characters; most > 0 && characters > most {
		fix("", "It has %d characters, and the form allows %d.", characters, most)
	}
}

// Size counts the way a form does.
func Size(text string) (words, characters int) {
	text = strings.TrimSpace(text)
	return len(strings.Fields(text)), utf8.RuneCountInString(text)
}

// withoutNames leaves out the job title and the company, because "Java Developer" says
// nothing about what the user knows.
func (b *Brief) withoutNames(text string) string {
	for _, name := range []string{b.about.Posting.Title, b.Title, b.about.Posting.Company, b.Company} {
		if name = strings.TrimSpace(name); name != "" {
			text = regexp.MustCompile(`(?i)`+regexp.QuoteMeta(name)).ReplaceAllString(text, "…")
		}
	}
	return text
}

func (b *Brief) checkFacts(text string, fix func(string, string, ...any)) {
	const unproven = "I can't find this in what you told me or in the ad. Keep it only if it's true."
	inAd := terms.FindSkills(b.about.Posting.Title + "\n" + b.about.Posting.Text)
	for _, s := range terms.FindSkills(text) {
		switch {
		case b.known.skill(s):
		case slices.Contains(inAd, s):
			fix(s, "The ad names it, but nothing in your profile shows that you know it. Don't let it sound as if you do.")
		default:
			fix(s, "It isn't in your profile. Keep it only if it's true, and add it there.")
		}
	}
	rest := text
	for _, l := range lengthsIn(text) {
		rest = strings.Replace(rest, l.words, " ", 1)
		if (l.n > 1 || l.years) && !b.known.lasted[l.length] && (l.years || !quote.In(b.known.all, l.words)) {
			fix(l.words, "Your profile has nothing that lasted this long. Keep it only if it's true.")
		}
	}
	for _, n := range unique(number.FindAllString(rest, -1)) {
		if !b.known.numbers[separators.ReplaceAllString(n, "")] {
			fix(n, unproven)
		}
	}
	for _, c := range advice.Claims {
		if words := says(text, c.Words); words != "" && says(b.known.user, c.Words) == "" {
			fix(words, "Nothing you told me says %s. Keep it only if it's true.", c.What)
		}
	}
	if m := fluency.FindStringSubmatch(text); m != nil && !b.speaksFluently() {
		fix(m[1], "Your profile has no language at %s or higher. Name your level instead.", fluent)
	}
	for _, name := range b.strangers(withoutGreeting(text)) {
		fix(name, unproven)
	}
	if b.Order.Kind == Summary {
		if headline, _ := Top(text); utf8.RuneCountInString(headline) > longestHeadline {
			fix(headline, "This headline is longer than one line. Keep what counts for this job.")
		}
	}
}

func says(text string, words []string) string {
	for _, w := range words {
		if found := saying(text, w); found != "" {
			return found
		}
	}
	return ""
}

func (b *Brief) speaksFluently() bool {
	for _, l := range b.about.Profile.Languages {
		if l.Level == "native" || terms.Rank(l.Level) >= terms.Rank(fluent) {
			return true
		}
	}
	return fluency.MatchString(b.known.user)
}

// contraction is the end of "I'm", "Acme's" and "We've", or the start of "l'INSA".
var contraction = regexp.MustCompile(`(?i)['’](?:m|d|s|t|ll|re|ve)$|^(?:[cdjlmnst]|qu)['’]`)

var word = regexp.MustCompile(`[\pL\pN][\pL\pN.&'’+#-]*`)

// withoutGreeting leaves out whom the letter is for. Only the user knows that name.
func withoutGreeting(text string) string {
	first, rest, _ := strings.Cut(strings.TrimSpace(text), "\n")
	if first = strings.TrimSpace(first); strings.HasSuffix(first, ",") || strings.HasSuffix(first, ":") {
		return rest
	}
	return text
}

// strangers are names that nobody mentioned. German writes every noun like a name, and so
// do headlines, so there it looks only at words such as "OpenAI" or "IBM".
func (b *Brief) strangers(text string) []string {
	var out []string
	headline := ""
	if b.Order.Kind == Summary {
		headline, _ = Top(text)
	}
	for _, s := range posting.Sentences(text) {
		first := true
		everyNoun := b.Order.Language == "German" || headline != "" && strings.Contains(headline, s)
		for _, w := range word.FindAllString(s, -1) {
			w = strings.TrimRight(contraction.ReplaceAllString(w, ""), ".'’-&")
			starts := first
			first = false
			if !looksLikeName(w, starts, everyNoun) || b.knowsName(w) || slices.Contains(out, w) {
				continue
			}
			out = append(out, w)
		}
	}
	return out
}

func looksLikeName(w string, startsSentence, everyNoun bool) bool {
	if utf8.RuneCountInString(w) < shortestName {
		return false
	}
	big := 0
	for _, r := range w {
		if unicode.IsUpper(r) {
			big++
		}
	}
	first, _ := utf8.DecodeRuneInString(w)
	return big > 1 || big == 1 && (!unicode.IsUpper(first) || !startsSentence && !everyNoun)
}

func (b *Brief) knowsName(w string) bool {
	if quote.In(b.known.all, w) {
		return true
	}
	for _, part := range strings.FieldsFunc(w, func(r rune) bool { return r == '-' || r == '.' }) {
		if !quote.Names(b.known.all, part) && len(place.Find(part)) == 0 && terms.Language(part) == "" && !calendar[strings.ToLower(part)] && len(terms.FindSkills(part)) == 0 {
			return false
		}
	}
	return true
}

var calendar = func() map[string]bool {
	out := map[string]bool{}
	for _, t := range tongues {
		for _, m := range t.Months {
			out[strings.ToLower(m)] = true
		}
	}
	for _, d := range strings.Fields("monday tuesday wednesday thursday friday saturday sunday lundi mardi mercredi jeudi vendredi samedi dimanche lunes martes miércoles jueves viernes sábado domingo") {
		out[d] = true
	}
	return out
}()

// checkOthers finds what stayed from another application.
func (b *Brief) checkOthers(text string, fix func(string, string, ...any)) {
	for _, e := range b.about.Earlier {
		name := posting.CompanyName(e.Company)
		if utf8.RuneCountInString(name) < shortestName || strings.EqualFold(name, b.Company) || quote.Names(b.known.all, name) {
			continue
		}
		if regexp.MustCompile(`(?:^|[^\pL\pN])` + regexp.QuoteMeta(name) + `(?:$|[^\pL\pN])`).MatchString(text) {
			fix(name, "This is another company in your list, not the one of this job.")
		}
	}
}

func unique(list []string) []string {
	var out []string
	for _, s := range list {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

// Gap returns the first part that the user still has to fill.
func Gap(text string) string { return gap.FindString(text) }
