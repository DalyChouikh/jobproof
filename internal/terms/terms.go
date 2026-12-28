// Package terms is the vocabulary jobproof looks for: skills, spoken languages
// and kinds of work.
package terms

import (
	_ "embed"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

//go:embed skills.txt
var skillsTXT string

// skill names by every way of writing them, in lower case.
var skillByAlias = map[string]string{}

func init() {
	for _, line := range strings.Split(strings.TrimSpace(strings.ReplaceAll(skillsTXT, "\r", "")), "\n") {
		f := strings.Split(line, "|")
		for _, a := range f {
			skillByAlias[strings.ToLower(a)] = f[0]
		}
	}
}

// Skill returns the usual way to write a skill, or the text itself.
func Skill(s string) string {
	s = strings.TrimSpace(s)
	if n, ok := skillByAlias[strings.ToLower(s)]; ok {
		return n
	}
	return s
}

// ambiguous skills are also everyday words or single letters. They count only
// when written exactly like this and next to other technical words.
var ambiguous = map[string]string{"go": "Go", "r": "R", "rust": "Rust", "swift": "Swift", "spring": "Spring", "node": "Node", "rest": "REST", "express": "Express",
	"gin": "Gin", "flask": "Flask", "excel": "Excel", "cursor": "Cursor", "spark": "Spark", "helm": "Helm", "unity": "Unity", "ml": "ML", "ts": "TS", "js": "JS", "rails": "Rails", "vite": "Vite", "scala": "Scala", "embedded": "Embedded", "react": "React", "jest": "Jest", "git": "Git", "airflow": "Airflow", "shell scripting": "shell scripting"}

// FindSkills returns the known skills named in text, in order.
func FindSkills(text string) []string {
	type hit struct {
		at   int
		name string
	}
	low := strings.ToLower(text)
	best := map[string]int{}
	for alias, name := range skillByAlias {
		for from := 0; ; {
			i := strings.Index(low[from:], alias)
			if i < 0 {
				break
			}
			i += from
			from = i + len(alias)
			if !edges(low, i, from) {
				continue
			}
			if want, ok := ambiguous[alias]; ok && (len(text) != len(low) || text[i:from] != want || (alias == "go" && !goContext(text, i, from))) {
				continue
			}
			if at, ok := best[name]; !ok || i < at {
				best[name] = i
			}
			break
		}
	}
	hits := make([]hit, 0, len(best))
	for n, at := range best {
		hits = append(hits, hit{at, n})
	}
	sort.Slice(hits, func(a, b int) bool {
		return hits[a].at < hits[b].at || (hits[a].at == hits[b].at && hits[a].name < hits[b].name)
	})
	out := make([]string, len(hits))
	for i, h := range hits {
		out[i] = h.name
	}
	return out
}

// goContext tells the language from the verb: "Go, Python" and "in Go." count,
// "Go beyond" and "Go-to-market" don't.
func goContext(s string, from, to int) bool {
	rest := s[to:]
	if rest == "" || strings.ContainsRune(",/)|;+&•\n", rune(rest[0])) {
		return true
	}
	if m := regexp.MustCompile(`(?i)(,|/|\(|\bin|\bwith|\band|\bor|languages?:?|•)\s*$`).FindString(s[max(0, from-14):from]); m != "" {
		return !strings.HasPrefix(rest, "-")
	}
	return regexp.MustCompile(`^\s+(and|or|developer|engineer|backend|services?|microservices?|code)\b`).MatchString(rest)
}

func edges(s string, from, to int) bool {
	ok := func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }
	if from > 0 {
		r := []rune(s[max(0, from-4):from])
		if !ok(r[len(r)-1]) {
			return false
		}
	}
	for _, r := range s[to:] {
		return ok(r) && r != '+' && r != '#'
	}
	return true
}

// SplitList cuts a typed list ("Go, TypeScript and Docker") into its items.
func SplitList(s string) []string {
	var out []string
	for _, x := range regexp.MustCompile(`\s*(?:[,;\n•]|\s+(?:and|et|und)\s+)\s*`).Split(s, -1) {
		x = strings.Trim(strings.TrimSpace(x), ".!")
		x = regexp.MustCompile(`(?i)^(and|et|und|i know|i use|also)\s+`).ReplaceAllString(x, "")
		if x != "" && !contains(out, x) {
			out = append(out, x)
		}
	}
	return out
}

func contains(list []string, x string) bool {
	for _, y := range list {
		if strings.EqualFold(x, y) {
			return true
		}
	}
	return false
}

// Area is a kind of work.
type Area struct{ ID, Label string }

// Areas in the order they are offered. General must stay last.
var Areas = []Area{
	{"backend", "Backend"}, {"frontend", "Frontend"}, {"fullstack", "Full-stack"}, {"ai", "AI and machine learning"},
	{"data", "Data"}, {"cloud", "Cloud and DevOps"}, {"mobile", "Mobile"}, {"security", "Security"}, {"general", "Any software engineering"},
}

// AreaLabel returns the readable name of an area.
func AreaLabel(id string) string {
	for _, a := range Areas {
		if a.ID == id {
			return a.Label
		}
	}
	return id
}

var areaRE = []struct {
	id string
	re *regexp.Regexp
}{
	{"fullstack", regexp.MustCompile(`(?i)\bfull[\s-]?stack\b`)},
	{"ai", regexp.MustCompile(`(?i)\b(ai|ki|ia|a\.i\.|ml|llms?|genai|gen ai|agentic|agents?|machine learning|deep learning|artificial intelligence|künstliche intelligenz|intelligence artificielle|nlp|computer vision|ki-gestützte?)\b`)},
	{"backend", regexp.MustCompile(`(?i)\b(back[\s-]?end|api|golang|server[\s-]side)\b|\bGo\b (?:developer|engineer)`)},
	{"frontend", regexp.MustCompile(`(?i)\b(front[\s-]?end|ui developer|ui engineer|web developer|web development|web applications?)\b`)},
	{"mobile", regexp.MustCompile(`(?i)\b(mobile|ios|android|flutter|react native)\b`)},
	{"cloud", regexp.MustCompile(`(?i)\b(cloud|devops|sre|site reliability|platform|infrastructure|kubernetes)\b`)},
	{"data", regexp.MustCompile(`(?i)\b(data|analytics|bi|données|daten)\b`)},
	{"security", regexp.MustCompile(`(?i)\b(security|cyber\s?security|cybersecurity|sécurité|sicherheit|appsec)\b`)},
}

// AreasIn returns the kinds of work a title names.
func AreasIn(title string) []string {
	var out []string
	for _, a := range areaRE {
		if a.re.MatchString(title) {
			out = append(out, a.id)
		}
	}
	return out
}

var titleTail = regexp.MustCompile(`(?i)(\s*\((?:[mfwdxh]|all genders|div|gn|f/h|h/f)[^)]*\).*$|\s+(?:–|—|-|\||:)\s+.*$|\s+(?:for|at|within)\s+.*$)`)

// TitleAreas returns the kinds of work a job title names. The role comes first in
// a title, so "Full-Stack Developer (m/f/d) Robotics Data" is full-stack only.
// Words after it count when the first part names nothing.
func TitleAreas(title string) []string {
	if a := AreasIn(titleTail.ReplaceAllString(title, "")); len(a) > 0 {
		return a
	}
	return AreasIn(title)
}

// FindAreas reads the kinds of work from what a person typed.
func FindAreas(s string) []string {
	out := AreasIn(s)
	if regexp.MustCompile(`(?i)\b(any|general|software engineering|software engineer|everything|all)\b`).MatchString(s) && !contains(out, "general") {
		out = append(out, "general")
	}
	return out
}

// spoken languages: English name, then the names used in job posts.
var languages = []struct {
	name string
	re   *regexp.Regexp
}{
	{"English", regexp.MustCompile(`(?i)(?:^|[^\pL])(english|englisch(?:e|en|kenntnisse|sprachkenntnisse)?|anglais(?:e|es)?|anglophones?|inglés|ingles|angielski(?:ego)?)(?:$|[^\pL])`)},
	{"German", regexp.MustCompile(`(?i)(?:^|[^\pL])(german|deutsch(?:e|en|kenntnisse|sprachkenntnisse|sprachig|sprachige)?|allemand(?:e|es)?|alemán)(?:$|[^\pL])`)},
	{"French", regexp.MustCompile(`(?i)(?:^|[^\pL])(french|französisch(?:e|en|kenntnisse)?|français(?:e|es)?|francais(?:e|es)?|francophones?|francés)(?:$|[^\pL])`)},
	{"Spanish", regexp.MustCompile(`(?i)(?:^|[^\pL])(spanish|spanisch(?:e|en|kenntnisse)?|espagnol(?:e|es)?|español|castellano)(?:$|[^\pL])`)},
	{"Italian", regexp.MustCompile(`(?i)(?:^|[^\pL])(italian|italienisch(?:e|en)?|italien(?:ne)?|italiano)(?:$|[^\pL])`)},
	{"Dutch", regexp.MustCompile(`(?i)(?:^|[^\pL])(dutch|niederländisch(?:e|en)?|néerlandais(?:e)?|nederlands)(?:$|[^\pL])`)},
	{"Polish", regexp.MustCompile(`(?:^|[^\pL])(Polish|Polnisch(?:e|en)?|polonais(?:e)?|polski(?:ego)?)(?:$|[^\pL])`)},
	{"Portuguese", regexp.MustCompile(`(?i)(?:^|[^\pL])(portuguese|portugiesisch(?:e|en)?|portugais(?:e)?|português)(?:$|[^\pL])`)},
	{"Arabic", regexp.MustCompile(`(?i)(?:^|[^\pL])(arabic|arabisch(?:e|en)?|arabe|árabe|derja|tunisian arabic)(?:$|[^\pL])`)},
	{"Swedish", regexp.MustCompile(`(?i)(?:^|[^\pL])(swedish|svenska|schwedisch)(?:$|[^\pL])`)},
	{"Danish", regexp.MustCompile(`(?i)(?:^|[^\pL])(danish|dansk|dänisch)(?:$|[^\pL])`)},
	{"Norwegian", regexp.MustCompile(`(?i)(?:^|[^\pL])(norwegian|norsk|norwegisch)(?:$|[^\pL])`)},
	{"Finnish", regexp.MustCompile(`(?i)(?:^|[^\pL])(finnish|suomi|finnisch)(?:$|[^\pL])`)},
	{"Czech", regexp.MustCompile(`(?i)(?:^|[^\pL])(czech|čeština|tschechisch)(?:$|[^\pL])`)},
	{"Turkish", regexp.MustCompile(`(?i)(?:^|[^\pL])(turkish|türkçe|türkisch)(?:$|[^\pL])`)},
	{"Russian", regexp.MustCompile(`(?i)(?:^|[^\pL])(russian|russisch|russe)(?:$|[^\pL])`)},
	{"Ukrainian", regexp.MustCompile(`(?i)(?:^|[^\pL])(ukrainian|ukrainisch)(?:$|[^\pL])`)},
	{"Chinese", regexp.MustCompile(`(?i)(?:^|[^\pL])(chinese|mandarin|chinesisch|chinois)(?:$|[^\pL])`)},
	{"Japanese", regexp.MustCompile(`(?i)(?:^|[^\pL])(japanese|japanisch|japonais)(?:$|[^\pL])`)},
	{"Hindi", regexp.MustCompile(`(?i)(?:^|[^\pL])(hindi)(?:$|[^\pL])`)},
	{"Romanian", regexp.MustCompile(`(?i)(?:^|[^\pL])(romanian|rumänisch|română)(?:$|[^\pL])`)},
	{"Hungarian", regexp.MustCompile(`(?i)(?:^|[^\pL])(hungarian|ungarisch|magyar)(?:$|[^\pL])`)},
	{"Greek", regexp.MustCompile(`(?i)(?:^|[^\pL])(greek|griechisch)(?:$|[^\pL])`)},
}

// LanguageAt is a language and where it stands in a text.
type LanguageAt struct {
	Name     string
	From, To int
}

// FindLanguages returns the spoken languages named in s, in order.
func FindLanguages(s string) []LanguageAt {
	var out []LanguageAt
	for _, l := range languages {
		if m := l.re.FindStringSubmatchIndex(s); m != nil {
			out = append(out, LanguageAt{l.name, m[2], m[3]})
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a].From < out[b].From })
	return out
}

// Language returns the English name of one written language, or "".
func Language(s string) string {
	if l := FindLanguages(s); len(l) > 0 {
		return l[0].Name
	}
	return ""
}

var levels = map[string]int{"A1": 1, "A2": 2, "B1": 3, "B2": 4, "C1": 5, "C2": 6, "NATIVE": 7}

// Rank orders levels: A1 is 1, C2 is 6, native is 7, unknown is 0.
func Rank(level string) int { return levels[strings.ToUpper(strings.TrimSpace(level))] }

var (
	cefr       = regexp.MustCompile(`(?i)(?:^|[^\pL\d])([ABC][12])(?:$|[^\pL\d])`)
	levelWords = []struct {
		level string
		re    *regexp.Regexp
	}{
		{"native", regexp.MustCompile(`(?i)\b(native|mother tongue|bilingual|bilingue|langue maternelle|muttersprach\w*|first language)\b`)},
		{"A2", regexp.MustCompile(`(?i)\b(basic|beginner|a little|a bit|grundkenntnisse|notions|débutant|elementary)\b`)},
		{"B1", regexp.MustCompile(`(?i)\b(conversational|intermediate|moyen|intermédiaire|working knowledge)\b`)},
		{"C1", regexp.MustCompile(`(?i)\b(advanced|very good|excellent|sehr gute?n?|avancé|verhandlungssicher\w*|fließend\w*|fluent|fluently|fluency|courant|couramment|fluide|proficient|proficiency)\b`)},
		{"B2", regexp.MustCompile(`(?i)\b(good|gute?n?|bon|bonne|upper intermediate|professional)\b`)},
	}
)

// Level reads a level from words: "B2", "fluent", "notions". stated is false when
// it comes from a word, which is less exact than a CEFR level.
func Level(s string) (level string, stated bool) {
	if m := cefr.FindStringSubmatch(s); m != nil {
		return strings.ToUpper(m[1]), true
	}
	for _, w := range levelWords {
		if w.re.MatchString(s) {
			return w.level, false
		}
	}
	return "", false
}
