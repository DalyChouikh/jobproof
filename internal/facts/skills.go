package facts

import (
	"slices"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/pattern"
	"github.com/DalyChouikh/jobproof/internal/terms"
)

// SkillNeed is met by any one of its skills. Plus means the job also takes people
// without it.
type SkillNeed struct {
	AnyOf []string `json:"any_of"`
	Plus  bool     `json:"plus,omitempty"`
	Work  bool     `json:"in_work,omitempty"` // the work uses it, but the ad doesn't ask for it
	Quote string   `json:"quote,omitempty"`   // when an AI found it
}

var (
	slashBetween = pattern.MustCompile(`^\s*/\s*$`)
	orBetween    = pattern.MustCompile(`(?i)^[\s(),/]*(?:and\s*/\s*or|und\s*/\s*oder|et\s*/\s*ou|or|oder|ou|o)\s+(?:[\pL-]+\s+){0,4}[\s(]*$`)
	commaBetween = pattern.MustCompile(`^\s*,(?:\s*[\pL\d.+#-]+(?:\s[\pL\d.+#-]+)?\s*,)*\s*$`)
	andBetween   = pattern.MustCompile(`(?i)^[\s,)]*(?:and|und|sowie|et|y|&|\+)\s+(?:[\pL-]+\s+){0,2}$`)
	orSimilar    = pattern.MustCompile(`(?i)^(?:\s*,\s*[\pL\d.+#-]+)*(?:[\s,]*(?:or|oder|ou|o)\s+(?:an? |any )?(?:similar|equivalent|comparable|other|another|ähnlich|vergleichbar|similaire|équivalent|autre|equivalente)|,?\s*etc\.?\s*\)|\s*(?:\.\.\.|…)\s*\))`)
	examples     = pattern.MustCompile(`(?i)(?:such as|\blike|e\.g\.?|for example|one of|any of|z\.\s?b\.?|\bwie|par exemple|\bcomme|tels? que|telles? que|\bcomo)[\s:,(]*(?:the following[\s:]*)?$`)

	bullet         = pattern.MustCompile(`^[-*•]\s`)
	plusHeading    = pattern.MustCompile(`(?i)^\W*(?:(?:a|as a|un|les|some|big|your) )?(?:plus|pluses|bonus|nice[ -]to[ -]haves?|good to have|preferred|optional|von vorteil|wünschenswert|atouts?|souhaité)\b`)
	otherHeading   = pattern.MustCompile(`(?i)^\W*(?:about|soft|hard|technical|skills|compétences|what|why|who|how|your|our|we|you|the|responsib|require|must|qualif|benefit|perks|offer|tasks|dein|das|was|wir|aufgaben|anforder|nos|notre|votre|vos|ce que|pourquoi|missions?|profile?)`)
	skillPlus      = pattern.MustCompile(plusWords.String() + `|\bpreferably\b|vorzugsweise|de préférence`)
	comesBefore    = pattern.MustCompile(`(?i)^(?:ideally|preferably|idéalement|de préférence|idealerweise|vorzugsweise|idealmente|preferiblemente)$`)
	newClause      = pattern.MustCompile(`(?i)[,;:]|\b(?:and|but|while|is|are|must|required|und|aber|ist|sind|et|mais|est|sont)\b`)
	demand         = pattern.MustCompile(`(?i)(?:^|[^\pL])(experienced?|knowledge|knowing|proficien\w*|familiar\w*|skills?|you know|you['’]ve|you have|you(?:['’]ll| will)? need|comfortable|expertise|required|must|understanding|basics|foundation|background|mastery|maîtris\pL*|connaiss\pL*|compétences?|expérience|notions|kenntnisse\pL*|erfahrung\pL*|vertraut|(?:du |sie )?(?:brauchst|benötigst|benötigen)|besoin de|conocimientos?|experiencia|dominio|necesit\pL*)(?:$|[^\pL])`)
	asksHeading    = pattern.MustCompile(`(?i)(?:^|[^\pL])(requirements?|required|qualifications?|qualifikation\pL*|profile?l?|skills?|skillset|expectations?|compétences?|experience|expérience|about you|who you are|who are you|you are|you have|you bring|you need|you['’]ll need|you['’]ll bring|you might|looking for|must[- ]haves?|education|qui es-tu|qui êtes-vous|tu es|vous êtes|vous avez|tu as|recherch\pL*|prérequis|anforderung\pL*|mitbring\pL*|bringst|dich aus|kenntnisse|perfil|requisitos|appreciated)(?:$|[^\pL])`)
	workHeading    = pattern.MustCompile(`(?i)(?:^|[^\pL])(respons\pL*|missions?|dut(?:y|ies)|role|tasks?|stack|technolog\pL*|tools|project|contributions?|you['’]ll do|you will|you['’]ll be|you['’]ll work|day[- ]to[- ]day|job description|the job|aufgaben\pL*|rolle|tätigkeit\pL*|erwartet|le poste|tu feras|vous ferez|quotidien|funciones)(?:$|[^\pL])`)
	companyHeading = pattern.MustCompile(`(?i)(?:^|[^\pL])(about|insights|context|why|who we are|we are|our|us|we offer|benefits?|perks|in it for you|how we work|environment|process|culture|values|qui sommes|à propos|contexte|pourquoi|avantages|nous|über|wir|bieten\pL*|sobre|ofrecemos|apply)(?:$|[^\pL])`)
	saysMore       = pattern.MustCompile(`(?i)^\s*(?:$|[,.;)!]|(?:and|but|while|und|aber|et|mais)\b)`)
)

// skillNeeds groups the skills of an ad the way a reader does. What the ad asks of
// the person comes first; what its work only uses counts when it asks for nothing.
// The title's skills are always needed on their own.
func skillNeeds(title, text string) []SkillNeed {
	var either []SkillNeed
	var alone []string
	plus, asked := map[string]bool{}, map[string]bool{}
	lines := strings.Split(text, "\n")
	hasParts := slices.ContainsFunc(lines, func(l string) bool {
		l = strings.TrimSpace(l)
		return zoneUnder(l, zoneUnknown) != zoneUnknown && len(terms.SkillsAt(l)) == 0
	})
	optional, zone := false, zoneUnknown
	for _, line := range lines {
		line = strings.TrimSpace(line)
		at := terms.SkillsAt(line)
		if len(at) == 0 {
			optional, zone = underPlus(line, optional), zoneUnder(line, zone)
			continue
		}
		here := zone
		if head, _, ok := strings.Cut(line, ":"); ok && len(head) < at[0].From {
			here = zoneUnder(head, zone)
			if optional {
				optional = underPlus(head+":", optional)
			}
		}
		isPlus, isAsked, isNamed := plusMentions(line, at, optional), make([]bool, len(at)), make([]bool, len(at))
		for i, s := range at {
			isAsked[i], isNamed[i] = asks(sentenceAround(line, s.From), here)
			isNamed[i] = isNamed[i] && !(hasParts && here == zoneUnknown)
			isAsked[i] = isAsked[i] || isPlus[i]
		}
		for _, group := range alternatives(line, at) {
			var need SkillNeed
			need.Work = true
			counts := false
			for _, i := range group {
				need.AnyOf = appendNew(need.AnyOf, at[i].Name)
				need.Plus = need.Plus || isPlus[i]
				need.Work = need.Work && !isAsked[i]
				counts = counts || isAsked[i] || isNamed[i]
			}
			if !counts {
				continue
			}
			if len(need.AnyOf) > 1 {
				either = append(either, need)
				continue
			}
			name := need.AnyOf[0]
			alone = appendNew(alone, name)
			plus[name] = plus[name] || need.Plus
			asked[name] = asked[name] || !need.Work
		}
	}

	var needs []SkillNeed
	titled := terms.FindSkills(title)
	for _, name := range alone {
		inEither := slices.ContainsFunc(either, func(n SkillNeed) bool { return slices.Contains(n.AnyOf, name) && (!n.Work || !asked[name]) })
		if !inEither && !slices.Contains(titled, name) {
			needs = append(needs, SkillNeed{AnyOf: []string{name}, Plus: plus[name], Work: !asked[name]})
		}
	}
	for i, need := range either {
		same := func(n SkillNeed) bool { return slices.Equal(n.AnyOf, need.AnyOf) }
		if slices.IndexFunc(either, same) == i {
			needs = append(needs, need)
		}
	}
	if slices.ContainsFunc(needs, func(n SkillNeed) bool { return !n.Plus && !n.Work }) {
		needs = slices.DeleteFunc(needs, func(n SkillNeed) bool { return n.Work })
	}
	fromTitle := make([]SkillNeed, 0, len(titled)+len(needs))
	for _, name := range titled {
		fromTitle = append(fromTitle, SkillNeed{AnyOf: []string{name}})
	}
	return append(fromTitle, needs...)
}

// zone is the part of the ad a line stands in.
type zone int

const (
	zoneUnknown zone = iota
	zoneAsks         // what the person must bring
	zoneWork         // duties and tools
	zoneOther        // the company, its offer, how to apply
)

const longestZoneHeading = 8

// zoneUnder follows the headings. A heading that names no known part, such as
// "Cloud platform", stays in the part above it.
func zoneUnder(line string, now zone) zone {
	words := len(strings.Fields(line))
	if words == 0 || words > longestZoneHeading || strings.HasSuffix(line, ".") || bullet.MatchString(line) {
		return now
	}
	switch {
	case asksHeading.MatchString(line), plusHeading.MatchString(line):
		return zoneAsks
	case workHeading.MatchString(line):
		return zoneWork
	case companyHeading.MatchString(line):
		return zoneOther
	}
	return now
}

// asks tells what a sentence does with the skills in it: it asks the person for
// them, or it only names them as part of the work. Customers, products and the
// company's own story are neither.
func asks(s string, in zone) (asked, named bool) {
	company := aboutCompany.MatchString(s) && !aboutYou.MatchString(s)
	switch {
	case notNeeded.MatchString(s):
		return false, false
	case in == zoneAsks:
		return true, true
	case in == zoneOther:
		return demand.MatchString(s) && aboutYou.MatchString(s), false
	case demand.MatchString(s) && !company:
		return true, true
	}
	return false, in == zoneWork || !company
}

func sentenceAround(line string, at int) string {
	for _, s := range sentenceSpans(line) {
		if at < s[1] {
			return line[s[0]:s[1]]
		}
	}
	return line
}

// underPlus follows the headings: everything under "Nice to have" is a plus, until
// the next heading.
func underPlus(line string, optional bool) bool {
	const longestHeading = 6
	words := len(strings.Fields(line))
	if words == 0 || words > longestHeading || strings.HasSuffix(line, ".") || bullet.MatchString(line) {
		return optional
	}
	colon := strings.HasSuffix(line, ":")
	switch {
	case plusHeading.MatchString(line), colon && plusWords.MatchString(line):
		return true
	case colon, strings.HasSuffix(line, "?"), otherHeading.MatchString(line):
		return false
	}
	return optional
}

// alternatives puts skills joined by "or", or named only as examples, into one
// group. Every other skill is a group of its own.
func alternatives(line string, at []terms.SkillAt) [][]int {
	var out [][]int
	for i := 0; i < len(at); {
		before := line[:at[i].From]
		if i > 0 {
			before = line[at[i-1].To:at[i].From]
		}
		example, clouds := examples.MatchString(before), isCloud(at[i])
		end, commas := i+1, false
		for j := i + 1; j < len(at); j++ {
			between := line[at[j-1].To:at[j].From]
			switch {
			case orBetween.MatchString(between), example && andBetween.MatchString(between):
				end = j + 1
			case slashBetween.MatchString(between):
				if !commas {
					end = j + 1
				}
			case commaBetween.MatchString(between):
				commas = true
				clouds = clouds && isCloud(at[j])
				if example || clouds {
					end = j + 1
				}
			default:
				j = len(at)
			}
			if j < len(at) && orSimilar.MatchString(line[at[j].To:]) {
				end = j + 1
			}
		}
		group := make([]int, 0, end-i)
		for ; i < end; i++ {
			group = append(group, i)
		}
		out = append(out, group)
	}
	return out
}

// isCloud: nobody needs all three, so a list of them means any one.
func isCloud(s terms.SkillAt) bool {
	return s.Name == "AWS" || s.Name == "Google Cloud" || s.Name == "Azure"
}

// plusMentions tells "a plus: Go" and "ideally Go", where the skill comes after,
// from "Go is a plus", where the whole list before it is meant.
func plusMentions(line string, at []terms.SkillAt, optional bool) []bool {
	out := make([]bool, len(at))
	for i := range out {
		out[i] = optional
	}
	from := 0
	for _, s := range sentenceSpans(line) {
		first := from
		for from < len(at) && at[from].From < s[1] {
			from++
		}
		for _, w := range skillPlus.FindAllStringIndex(line[s[0]:s[1]], -1) {
			w[0], w[1] = w[0]+s[0], w[1]+s[0]
			after := first
			for after < from && at[after].From < w[1] {
				after++
			}
			if after < from && !saysMore.MatchString(line[w[1]:]) {
				for i := after; i < from; i++ {
					out[i] = true
				}
				continue
			}
			if comesBefore.MatchString(strings.TrimSpace(line[w[0]:w[1]])) && !saysMore.MatchString(line[w[1]:]) {
				continue
			}
			for i := after - 1; i >= first; i-- {
				out[i] = true
				if i == first {
					break
				}
				between := line[at[i-1].To:at[i].From]
				if newClause.MatchString(between) && !commaBetween.MatchString(between) && !orBetween.MatchString(between) && !andBetween.MatchString(between) {
					break
				}
			}
		}
	}
	return out
}

var spanEnd = pattern.MustCompile(`[.!?;]+\s+`)

func sentenceSpans(line string) [][2]int {
	var out [][2]int
	start := 0
	for _, m := range spanEnd.FindAllStringIndex(line, -1) {
		out = append(out, [2]int{start, m[1]})
		start = m[1]
	}
	return append(out, [2]int{start, len(line)})
}
