package facts

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/DalyChouikh/jobproof/internal/terms"
)

var (
	languageTalk = regexp.MustCompile(`(?i)(languages?|skills?|fluen|proficien|speak|\bsprech|\bsprich|spoken|written|\blevel\b|knowledge|native|command of|communicat|kenntnis|sprach|\bniveau\b|ma[iî]tris|courant|parl(?:e|é|ez)|idioma|nivel|\b[ABC][12]\b|required|mandatory|\bplus\b|advantage|asset|helpful|useful|not needed|bilingu|in Wort und Schrift|verhandlungssicher|fließend|environnement)`)
	// "German: Not required", as the job boards list it.
	boardLine    = regexp.MustCompile(`(?i)^(\pL+): (not required|required|fluent|native|basic|good|a plus|optional|[abc][12])\b`)
	notRequired  = regexp.MustCompile(`(?i)(not (?:a )?(?:strict )?(?:required|requirement|needed|necessary|mandatory|a must)|\bno (?:\pL+ )?(?:german|french|spanish|polish|dutch)\b|nicht (?:erforderlich|notwendig)|keine deutschkenntnisse|pas (?:requis|nécessaire|obligatoire)|n['’]est pas (?:requis|nécessaire|obligatoire)|without (?:any )?(?:german|french))`)
	plusWords    = regexp.MustCompile(`(?i)(\bplus\b|advantage|\basset\b|nice[ -]to[ -]have|\bbonus\b|\bhelpful\b|\buseful\b|optional|beneficial|preferred|\bideally\b|appreciated|welcome|von vorteil|wünschenswert|idealerweise|gerne auch|un atout|apprécié|souhaité|serait un|valorable|se valorar|would love)`)
	softWords    = regexp.MustCompile(`(?i)(\buseful\b|\bhelpful\b|preferred|\bideally\b|idealerweise|souhaité)`)
	notALanguage = regexp.MustCompile(`(?i)\b(german|french|spanish|english|polish|dutch|italian)\s+(aerospace|engineers?|company|companies|market|customers?|clients?|team|office|government|law|tech|startups?|scale-?ups?|cities|city|machine|railway|association|train|lessons?|classes|courses?|banks?|economy|leader|universit(?:y|ies)|states?|teaching)\b|(german|french|spanish|english) (?:and|&) \pL+ (?:markets?|teams?|customers?)|(?:language )?(?:courses?|classes|lessons?)[^.]{0,40}\b(?:in|incl\.?|including)\b[^.]{0,30}(german|french|english|spanish)|équipes? (?:françaises?|francophones? et)|bancaires? français`)
	// These words stand before what is only a plus; the other ones stand behind it.
	aheadOfPlus = regexp.MustCompile(`(?i)(\bideally\b|idealerweise|idéalement|idealmente|preferably|vorzugsweise|de préférence)`)
	otherOnes   = regexp.MustCompile(`(?i)(?:\bany |\ban |\beach |\bevery )?\b(?:additional|other|further|more|weitere\w*|andere\w*|autres?)\s+(?:foreign |european )?(?:languages?|sprachen?|fremdsprachen?|langues?)\b[^.;)]*`)
	orJoin      = regexp.MustCompile(`(?i)(and\s*/\s*or|\bor\b|\boder\b|und\s*/\s*oder|\bou\b|et\s*/\s*ou)`)
)

func (f *Facts) languages(s string) {
	clean := notALanguage.ReplaceAllStringFunc(s, func(m string) string { return strings.Repeat(" ", len(m)) })
	clean = otherOnes.ReplaceAllStringFunc(clean, func(m string) string {
		if len(terms.FindLanguages(m)) > 0 {
			return m
		}
		return strings.Repeat(" ", len(m))
	})
	at := terms.FindLanguages(clean)
	if len(at) == 0 || !(languageTalk.MatchString(clean) || boardLine.MatchString(strings.TrimSpace(clean)) || onlyLevelAndLanguage(clean)) {
		return
	}
	plus := plusOnes(clean, at)
	var alternatives []Language
	for i, l := range at {
		// What belongs to this language: from the end of the one before to the start
		// of the next, unless they share the sentence ("German and/or English").
		from, to := 0, len(clean)
		if i > 0 {
			from = at[i-1].To
		}
		if i+1 < len(at) {
			to = at[i+1].From
		}
		// The words just before a language describe it: "sehr gute Deutschkenntnisse
		// (C1) und gute Englischkenntnisse". Go back only to the last "and" or comma.
		near := clean[from:l.From]
		if c := joiner.FindAllStringIndex(near, -1); c != nil {
			near = near[c[len(c)-1][1]:]
		}
		x := Language{Name: l.Name, Quote: s, Need: Required}
		after := clean[l.From:to]
		if i+1 < len(at) {
			if c := joiner.FindStringIndex(brackets.ReplaceAllStringFunc(after, blank)); c != nil {
				after = after[:c[0]]
			}
		}
		x.Level, x.Exact = terms.Level(after)
		if x.Level == "" {
			if x.Level, x.Exact = terms.Level(near); x.Level == "" && len(at) == 1 {
				x.Level, x.Exact = terms.Level(clean)
			}
		}
		switch {
		case notRequired.MatchString(clean[l.From:to]) || (len(at) == 1 && notRequired.MatchString(clean)):
			x.Need, x.Level, x.Exact = NotRequired, "", false
		case plus[i] && x.Level == "":
			x.Need = Plus
		case i+1 < len(at) && meansOneOf(clean[l.To:at[i+1].From]), i > 0 && meansOneOf(clean[at[i-1].To:l.From]):
			x.Need = OneOf
		case plusWords.MatchString(untilIdeal(clean[l.From:to])) || (len(at) == 1 && plusWords.MatchString(clean)):
			x.Need = Plus
			if softWords.MatchString(clean) && x.Level != "" {
				x.Need = Unclear // "German (B1), useful for …": wanted, but how much?
			}
		}
		if x.Need == OneOf {
			for _, y := range alternatives {
				if x.Level == "" {
					x.Level, x.Exact = y.Level, y.Exact
				}
			}
			alternatives = append(alternatives, x)
		}
		f.add(x)
	}
}

// plusOnes finds the languages in "Spanish, French or Italian is a plus" and in
// "ideally French or Italian", where one word speaks for all of them.
func plusOnes(s string, at []terms.LanguageAt) []bool {
	out := make([]bool, len(at))
	for first := 0; first < len(at); {
		last, either := first, false
		for last+1 < len(at) {
			joint := strings.TrimSpace(s[at[last].To:at[last+1].From])
			if joint != "," && !orOnly.MatchString(joint) {
				break
			}
			either = either || joint != ","
			last++
		}
		if either {
			before, after := 0, len(s)
			if first > 0 {
				before = at[first-1].To
			}
			if last+1 < len(at) {
				after = at[last+1].From
			}
			if aheadOfPlus.MatchString(s[before:at[first].From]) || plusWords.MatchString(untilIdeal(s[at[last].To:after])) {
				for i := first; i <= last; i++ {
					out[i] = true
				}
			}
		}
		first = last + 1
	}
	return out
}

var orOnly = regexp.MustCompile(`(?i)^,?\s*(?:and\s*/\s*or|or|oder|und\s*/\s*oder|ou|et\s*/\s*ou|o|/)$`)

func untilIdeal(s string) string {
	if at := aheadOfPlus.FindStringIndex(s); at != nil {
		return s[:at[0]]
	}
	return s
}

var between = regexp.MustCompile(`(?i)^(in|and|or|very|both|und|oder|sehr|en|et|ou|très|y|o|muy)$`)

// onlyLevelAndLanguage recognises lines such as "Advanced English", where nothing else
// says that a language is meant.
func onlyLevelAndLanguage(line string) bool {
	level := false
	for _, w := range strings.FieldsFunc(line, func(c rune) bool { return !unicode.IsLetter(c) }) {
		named, _ := terms.Level(w)
		if named == "" && len(terms.FindLanguages(w)) == 0 && !between.MatchString(w) {
			return false
		}
		level = level || named != ""
	}
	return level
}

var (
	joiner   = regexp.MustCompile(`(?i)(,|;|/|\band\b|\bund\b|\bet\b|\bor\b|\boder\b|\bou\b|\by\b|\bsowie\b)`)
	brackets = regexp.MustCompile(`\([^)]*\)`)
)

func blank(s string) string { return strings.Repeat(" ", len(s)) }

func meansOneOf(between string) bool {
	between = strings.TrimSpace(brackets.ReplaceAllString(between, " "))
	return len(between) < 40 && orJoin.MatchString(between)
}

// add keeps one entry per language: the strongest statement wins, except that a
// clear "not required" beats a guess.
func (f *Facts) add(x Language) {
	rank := map[Need]int{Plus: 1, Unclear: 2, Required: 3, OneOf: 4, NotRequired: 5}
	for i, y := range f.Languages {
		if y.Name == x.Name {
			if rank[x.Need] > rank[y.Need] {
				if x.Level == "" && x.Need != NotRequired {
					x.Level, x.Exact = y.Level, y.Exact
				}
				f.Languages[i] = x
			}
			return
		}
	}
	f.Languages = append(f.Languages, x)
}

var stop = map[string]*regexp.Regexp{
	"English":    regexp.MustCompile(`(?i)\b(the|and|you|with|for|our|are|will|your|of|to|in|we|is)\b`),
	"German":     regexp.MustCompile(`(?i)\b(und|der|die|das|mit|für|wir|du|ist|dich|eine?n?|im|zu|dein\w*|unser\w*|auf|bei)\b`),
	"French":     regexp.MustCompile(`(?i)\b(les?|la|des?|et|vous|nous|pour|une?|dans|avec|est|du|votre|notre|sur|au)\b`),
	"Spanish":    regexp.MustCompile(`(?i)\b(el|los|las|de|y|para|con|una?|en|del|que|tu|nuestro|por)\b`),
	"Portuguese": regexp.MustCompile(`(?i)\b(o|os|as|da|do|das|dos|em|para|com|uma?|não|você|que|na|no|ao)\b`),
	"Italian":    regexp.MustCompile(`(?i)\b(il|lo|gli|di|della|delle|con|per|una?|che|sono|nel|alla|dei)\b`),
	"Polish":     regexp.MustCompile(`(?i)\b(i|w|z|na|do|się|oraz|dla|nie|jest|od|ze)\b`),
	"Dutch":      regexp.MustCompile(`(?i)\b(de|het|een|en|van|je|voor|met|wij|ons|bij|zijn)\b`),
}

func LanguageOf(text string) string {
	best, score := "", 0
	for _, l := range []string{"English", "German", "French", "Spanish", "Portuguese", "Italian", "Polish", "Dutch"} {
		if n := len(stop[l].FindAllStringIndex(text, -1)); n > score {
			best, score = l, n
		}
	}
	return best
}
