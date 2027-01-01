// Package terms is the vocabulary jobproof looks for: skills, spoken languages
// and kinds of work.
package terms

import (
	_ "embed"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/DalyChouikh/jobproof/internal/pattern"
	"github.com/DalyChouikh/jobproof/internal/quote"
)

//go:embed skills.txt
var skillsTXT string

var (
	skillByAlias = map[string]string{}
	skillNames   []string
)

func init() {
	for _, line := range strings.Split(strings.TrimSpace(strings.ReplaceAll(skillsTXT, "\r", "")), "\n") {
		f := strings.Split(line, "|")
		skillNames = append(skillNames, f[0])
		for _, a := range f {
			skillByAlias[strings.ToLower(a)] = f[0]
		}
	}
}

func Skills() []string { return skillNames }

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

type SkillAt struct {
	Name     string
	From, To int
}

func mentions(text string) []SkillAt {
	low := strings.ToLower(text)
	var out []SkillAt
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
			if want, ok := ambiguous[alias]; ok && (len(text) != len(low) || text[i:from] != want || (alias == "go" && !goContext(text, i, from)) || strings.HasPrefix(text[i:], "R&D")) {
				continue
			}
			out = append(out, SkillAt{name, i, from})
		}
	}
	sort.Slice(out, func(a, b int) bool {
		x, y := out[a], out[b]
		return x.From < y.From || (x.From == y.From && (x.To > y.To || (x.To == y.To && x.Name < y.Name)))
	})
	return out
}

func FindSkills(text string) []string {
	out := []string{}
	for _, m := range mentions(text) {
		if !slices.Contains(out, m.Name) {
			out = append(out, m.Name)
		}
	}
	return out
}

// SkillsAt finds every mention, but no "React" inside "React Native".
func SkillsAt(text string) []SkillAt {
	var out []SkillAt
	end := 0
	for _, m := range mentions(text) {
		if m.From >= end {
			out = append(out, m)
			end = m.To
		}
	}
	return out
}

var (
	beforeGo = pattern.MustCompile(`(?i)(,|/|\(|\bin|\bwith|\band|\bor|languages?:?|•)\s*$`)
	afterGo  = pattern.MustCompile(`^\s+(and|or|[Dd]eveloper|[Ee]ngineer|[Bb]ackend|services?|microservices?|code)\b`)
)

// goContext tells the language from the verb: "Go, Python" and "in Go." count,
// "Go beyond" and "Go-to-market" don't.
func goContext(s string, from, to int) bool {
	rest := s[to:]
	if rest == "" || strings.ContainsRune(",/)|;+&•\n", rune(rest[0])) {
		return true
	}
	if beforeGo.MatchString(s[max(0, from-14):from]) {
		return !strings.HasPrefix(rest, "-")
	}
	return afterGo.MatchString(rest)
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

var (
	separator   = pattern.MustCompile(`\s*(?:[,;\n•]|\s+(?:and|et|und)\s+)\s*`)
	listOpening = pattern.MustCompile(`(?i)^(and|et|und|i know|i use|also)\s+`)
)

func SplitList(s string) []string {
	var out []string
	for _, x := range separator.Split(s, -1) {
		x = strings.Trim(strings.TrimSpace(x), ".!")
		x = listOpening.ReplaceAllString(x, "")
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

const general = "general"

type Area struct{ ID, Label string }

// Areas are offered in this order, so general stays last.
var Areas = []Area{
	{"backend", "Backend"}, {"frontend", "Frontend"}, {"fullstack", "Full-stack"}, {"ai", "AI and machine learning"},
	{"data", "Data"}, {"cloud", "Cloud and DevOps"}, {"mobile", "Mobile"}, {"security", "Security"}, {general, "Any software engineering"},
}

func AreaLabel(id string) string {
	for _, a := range Areas {
		if a.ID == id {
			return a.Label
		}
	}
	return id
}

// IsOwnArea tells a kind of work that the user named in their own words from one of Areas.
func IsOwnArea(area string) bool {
	return !slices.ContainsFunc(Areas, func(a Area) bool { return a.ID == area })
}

var unhyphened = strings.NewReplacer("-", " ")

// OwnAreasIn returns the kinds of work in the user's own words that a title names.
func OwnAreasIn(title string, areas []string) []string {
	var out []string
	title = unhyphened.Replace(title)
	for _, a := range areas {
		if IsOwnArea(a) && !contains(out, a) && quote.Names(title, unhyphened.Replace(a)) {
			out = append(out, a)
		}
	}
	return out
}

var areaRE = []struct {
	id string
	re *pattern.Pattern
}{
	{"fullstack", pattern.MustCompile(`(?i)\bfull[\s-]?stack\b`)},
	{"ai", pattern.MustCompile(`(?i)\b(ai|ki|ia|a\.i\.|ml|llms?|genai|gen ai|agentic|agents?|machine learning|deep learning|artificial intelligence|künstliche intelligenz|intelligence artificielle|nlp|computer vision|ki-gestützte?)\b`)},
	{"backend", pattern.MustCompile(`(?i)\b(back[\s-]?end|api|golang|server[\s-]side)\b|\bGo\b (?:developer|engineer)`)},
	{"frontend", pattern.MustCompile(`(?i)\b(front[\s-]?end|ui developer|ui engineer|web developer|web development|web applications?)\b`)},
	{"mobile", pattern.MustCompile(`(?i)\b(mobile|ios|android|flutter|react native)\b`)},
	{"cloud", pattern.MustCompile(`(?i)\b(cloud|devops|sre|site reliability|platform|infrastructure|kubernetes)\b`)},
	{"data", pattern.MustCompile(`(?i)\b(data|analytics|bi|données|daten)\b`)},
	{"security", pattern.MustCompile(`(?i)(\b(?:security|cyber\pL*|ciber\pL*|appsec|infosec|devsecops|pentest\pL*|penetration[\s-]?test\pL*|soc analyst\pL*|(?:it|ot|informations|daten|netzwerk)?[\s-]?sicherheit\pL*|informatiebeveiliging|sicurezza informatica|seguridad (?:informática|de la información))|sécurité)`)},
}

var notSecurity = pattern.MustCompile(`(?i)(security clearance|social security|sécurité sociale|sécurité fonctionnelle|funktionale[nr]? sicherheit|cyber[\s-]?(?:physi|physical)\pL*)`)

// AreaNamed takes words that only name an area, such as "security jobs".
func AreaNamed(words string) string {
	words = strings.TrimSpace(aboutJobs.ReplaceAllString(words, ""))
	for _, a := range Areas {
		if a.ID != general && (strings.EqualFold(words, a.ID) || strings.EqualFold(words, a.Label)) {
			return a.ID
		}
	}
	for _, a := range areaRE {
		if words != "" && strings.TrimSpace(a.re.ReplaceAllString(words, "")) == "" {
			return a.id
		}
	}
	return ""
}

var aboutJobs = pattern.MustCompile(`(?i)(^\s*(?:(?:i )?(?:don['’]t|do not) (?:want|like|show(?: me)?)\s+)?(?:(?:no|not|never|any|all|anything(?: (?:about|with|in))?)\s+)?|[\s-]+related\b|\s+(?:jobs?|work|roles?|positions?|internships?)\s*$)`)

// About tells whether an area is a main part of a title. Three areas or more are a list
// of what a company does, unless the role itself names this one.
func About(title, area string) bool {
	const mostTogether = 2
	for _, part := range []string{Role(title), title} {
		if in := AreasIn(part); len(in) <= mostTogether && slices.Contains(in, area) {
			return true
		}
	}
	return false
}

func AreasIn(title string) []string {
	title = notSecurity.ReplaceAllString(title, " ")
	var out []string
	for _, a := range areaRE {
		if a.re.MatchString(title) {
			out = append(out, a.id)
		}
	}
	return out
}

var titleTail = pattern.MustCompile(`(?i)(\s*\((?:[mfwdxh]|all genders|div|gn|f/h|h/f)[^)]*\).*$|\s+(?:–|—|-|\||:)\s+.*$|\s+(?:for|at|within)\s+.*$)`)

// Role is the first part of a title: "Backend Intern" of "Backend Intern (m/f/d) - Payments".
func Role(title string) string { return titleTail.ReplaceAllString(title, "") }

// TitleAreas returns the kinds of work a job title names. The role comes first in
// a title, so "Full-Stack Developer (m/f/d) Robotics Data" is full-stack only.
// Words after it count when the first part names nothing.
func TitleAreas(title string) []string {
	if a := AreasIn(Role(title)); len(a) > 0 {
		return a
	}
	return AreasIn(title)
}

var halves = map[string][]string{"backend": {"fullstack"}, "frontend": {"fullstack"}, "fullstack": {"backend", "frontend"}}

// CloseArea tells whether the area shares half of its work with one of the others.
func CloseArea(area string, others []string) bool {
	return slices.ContainsFunc(halves[area], func(h string) bool { return slices.Contains(others, h) })
}

var (
	softwareWork = pattern.MustCompile(`(?i)(software|\bfirmware\b|\bprogramm(?:er|ier|eur|ador)|\b(?:web|app|game|frontend|backend|fullstack|sap)?[- ]?(?:developer|entwickler|développeu|desarrollador|sviluppator|developper)|(?:web|app|it|system|anwendungs)-?(?:development|entwicklung)|\binformati(?:k|que|ca|cs)|wirtschaftsinformatik|computer (?:science|engineer)|\b(?:web|it|qa|test automation|prompt|automation) (?:engineer|intern|praktik|werkstudent|working student)|\b(?:java|python|php|typescript|javascript|kotlin|golang|c\+\+|c#|react|angular|node\.?js|\.net)(?:$|[^\pL])|\b(?:devops|sre)\b|information technology|desenvolv|forward[- ]deployed|applied scientist|^engineering (?:intern|working student))`)
	notSoftware  = pattern.MustCompile(`(?i)(\bbusiness developer|real estate developer|leadership developer)`)
	technical    = pattern.MustCompile(`(?i)(engineer|ingenieur|ingénieur|ingeniero|scientist|architect)`)
	otherWork    = pattern.MustCompile(`(?i)(marketing|\bsales\b|vertrieb|\bseo\b|social media|\bcontent\b|recruit|talent|\bhr\b|human resources|personalwesen|people (?:ops|operations|partner)|\blegal\b|jurist|\blaw\b|attorney|datenschutz|data protection|\bfinanc|finanz|accounting|buchhalt|controlling|\btax\b|steuer|customer|kunden|account (?:exec|manag)|business development|partnership|procurement|einkauf|logisti|supply chain|teacher|tutor|writer|editor|graphic|grafik|(?:ui|ux|product|web) design|community|founder.{0,3}associate|communication|kommunikation|office (?:manag|assist)|insurance|versicherung|driver|fahrer|data entry|call cent|project manag|projektmanag|product manag|produktmanag|programm? manag)`)
	otherField   = pattern.MustCompile(`(?i)(construction|mechanical|electrical|elektro|maschinenbau|\bcivil\b|chemi|biolog|clinical|nurse|pflege)`)
)

// Software tells whether a title names work with software, such as "Java Developer"
// or "Backend Intern". "AI Marketing Intern" names AI, but isn't software work.
func Software(title string) bool {
	switch {
	case softwareWork.MatchString(notSoftware.ReplaceAllString(title, " ")):
		return true
	case len(AreasIn(title)) == 0 || otherField.MatchString(title):
		return false
	}
	return technical.MatchString(title) || !otherWork.MatchString(title)
}

// Technical is looser than Software: it only rules out what surely isn't.
func Technical(title string) bool {
	return Software(title) || technical.MatchString(title) || len(AreasIn(title)) > 0
}

func FindAreas(s string) []string {
	out := AreasIn(s)
	if pattern.MustCompile(`(?i)\b(any|general|software engineering|software engineer|everything|all)\b`).MatchString(s) && !contains(out, general) {
		out = append(out, general)
	}
	return out
}

var languages = []struct {
	name string
	re   *pattern.Pattern
}{
	{"English", pattern.MustCompile(`(?i)(?:^|[^\pL])(english|englisch(?:e|en|kenntnisse|sprachkenntnisse)?|anglais(?:e|es)?|anglophones?|inglés|ingles|angielski(?:ego)?)(?:$|[^\pL])`)},
	{"German", pattern.MustCompile(`(?i)(?:^|[^\pL])(german|deutsch(?:e|en|kenntnisse|sprachkenntnisse|sprachig|sprachige)?|allemand(?:e|es)?|alemán)(?:$|[^\pL])`)},
	{"French", pattern.MustCompile(`(?i)(?:^|[^\pL])(french|französisch(?:e|en|kenntnisse)?|français(?:e|es)?|francais(?:e|es)?|francophones?|francés)(?:$|[^\pL])`)},
	{"Spanish", pattern.MustCompile(`(?i)(?:^|[^\pL])(spanish|spanisch(?:e|en|kenntnisse)?|espagnol(?:e|es)?|español|castellano)(?:$|[^\pL])`)},
	{"Italian", pattern.MustCompile(`(?i)(?:^|[^\pL])(italian|italienisch(?:e|en)?|italien(?:ne)?|italiano)(?:$|[^\pL])`)},
	{"Dutch", pattern.MustCompile(`(?i)(?:^|[^\pL])(dutch|niederländisch(?:e|en)?|néerlandais(?:e)?|nederlands)(?:$|[^\pL])`)},
	{"Polish", pattern.MustCompile(`(?:^|[^\pL])(Polish|Polnisch(?:e|en)?|polonais(?:e)?|polski(?:ego)?)(?:$|[^\pL])`)},
	{"Portuguese", pattern.MustCompile(`(?i)(?:^|[^\pL])(portuguese|portugiesisch(?:e|en)?|portugais(?:e)?|português)(?:$|[^\pL])`)},
	{"Arabic", pattern.MustCompile(`(?i)(?:^|[^\pL])(arabic|arabisch(?:e|en)?|arabe|árabe|derja|tunisian arabic)(?:$|[^\pL])`)},
	{"Swedish", pattern.MustCompile(`(?i)(?:^|[^\pL])(swedish|svenska|schwedisch)(?:$|[^\pL])`)},
	{"Danish", pattern.MustCompile(`(?i)(?:^|[^\pL])(danish|dansk|dänisch)(?:$|[^\pL])`)},
	{"Norwegian", pattern.MustCompile(`(?i)(?:^|[^\pL])(norwegian|norsk|norwegisch)(?:$|[^\pL])`)},
	{"Finnish", pattern.MustCompile(`(?i)(?:^|[^\pL])(finnish|suomi|finnisch)(?:$|[^\pL])`)},
	{"Czech", pattern.MustCompile(`(?i)(?:^|[^\pL])(czech|čeština|tschechisch)(?:$|[^\pL])`)},
	{"Turkish", pattern.MustCompile(`(?i)(?:^|[^\pL])(turkish|türkçe|türkisch)(?:$|[^\pL])`)},
	{"Russian", pattern.MustCompile(`(?i)(?:^|[^\pL])(russian|russisch|russe)(?:$|[^\pL])`)},
	{"Ukrainian", pattern.MustCompile(`(?i)(?:^|[^\pL])(ukrainian|ukrainisch)(?:$|[^\pL])`)},
	{"Chinese", pattern.MustCompile(`(?i)(?:^|[^\pL])(chinese|mandarin|chinesisch|chinois)(?:$|[^\pL])`)},
	{"Japanese", pattern.MustCompile(`(?i)(?:^|[^\pL])(japanese|japanisch|japonais)(?:$|[^\pL])`)},
	{"Hindi", pattern.MustCompile(`(?i)(?:^|[^\pL])(hindi)(?:$|[^\pL])`)},
	{"Romanian", pattern.MustCompile(`(?i)(?:^|[^\pL])(romanian|rumänisch|română)(?:$|[^\pL])`)},
	{"Hungarian", pattern.MustCompile(`(?i)(?:^|[^\pL])(hungarian|ungarisch|magyar)(?:$|[^\pL])`)},
	{"Greek", pattern.MustCompile(`(?i)(?:^|[^\pL])(greek|griechisch)(?:$|[^\pL])`)},
}

// English is the language of the app itself.
const English = "English"

func Languages() []string {
	out := make([]string, len(languages))
	for i, l := range languages {
		out[i] = l.name
	}
	return out
}

type LanguageAt struct {
	Name     string
	From, To int
}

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

func Language(s string) string {
	if l := FindLanguages(s); len(l) > 0 {
		return l[0].Name
	}
	return ""
}

var levels = map[string]int{"A1": 1, "A2": 2, "B1": 3, "B2": 4, "C1": 5, "C2": 6, "NATIVE": 7}

func Rank(level string) int { return levels[strings.ToUpper(strings.TrimSpace(level))] }

var (
	cefr       = pattern.MustCompile(`(?i)(?:^|[^\pL\d])([ABC][12])(?:$|[^\pL\d])`)
	levelWords = []struct {
		level string
		re    *pattern.Pattern
	}{
		{"native", pattern.MustCompile(`(?i)\b(native|mother tongue|bilingual|bilingue|langue maternelle|muttersprach\w*|first language)\b`)},
		{"A2", pattern.MustCompile(`(?i)\b(basic|beginner|a little|a bit|grundkenntnisse|notions|débutant|elementary)\b`)},
		{"B1", pattern.MustCompile(`(?i)\b(conversational|intermediate|moyen|intermédiaire|working knowledge)\b`)},
		{"C1", pattern.MustCompile(`(?i)\b(advanced|very good|excellent|sehr gute?[ns]?|avancé|verhandlungssicher\w*|fließend\w*|fluent|fluently|fluency|courant|couramment|fluide|proficient|proficiency)\b`)},
		{"B2", pattern.MustCompile(`(?i)\b(good|gute?[ns]?|bon|bonne|upper intermediate|professional)\b`)},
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
