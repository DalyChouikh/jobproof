package career

import (
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/DalyChouikh/jobproof/internal/link"
	"github.com/DalyChouikh/jobproof/internal/place"
	"github.com/DalyChouikh/jobproof/internal/terms"
)

// Found is what one resume says. Everything in it is written in the file.
type Found struct {
	File      string
	Entries   []Entry
	Skills    []string // known by name
	Mentioned []string // listed as skills, but not known by name
	Languages []Language
	Links     []string // to the user's own pages
	Study     Study
	Degree    string   // the highest one, finished or not
	Countries []string // named at the top, next to the user's name
	Areas     []string // named at the top
	Unsplit   []Kind   // sections that are there, but whose entries can't be told apart
	Sheet     Sheet

	links []link.Link // all of them, also those of the entries
}

// Language has no level when the resume doesn't state one. Exact is false when the
// level is a word, such as "fluent".
type Language struct {
	Name, Level string
	Exact       bool
	Quote       string
}

type Study struct {
	School, Country, Until string
}

type section string

const (
	top       section = ""
	skills            = section(SkillList)
	languages         = section(LanguageList)
	about     section = "about"
	contact   section = "contact"
	ignored   section = "ignored"
)

const headingWords = `(?:professional|work|working|relevant|industry|practical|internship|personal|academic|side|selected|key|main|technical|core|hard|soft|it|other|additional|professionnelles?|personnels?|académiques?|scolaires?|universitaires?|techniques?|informatiques?|linguistiques?|laboral|profesional|technische|praktische|berufliche[rs]?|akademische[rs]?|and|&|/|,|et|und|y|of|in|de|des|en)`

// headings are tried in this order.
var headings = []struct {
	section section
	re      *regexp.Regexp
}{
	{section(Certificate), heading(`certificat(?:e|ion)s?|licen[sc]es?|courses|training|trainings|zertifikate|zertifizierungen|certificados|certificaciones|formations complémentaires`)},
	{section(Other), heading(`volunteer(?:ing)?|volunteer experience|activities|extra-?curriculars?|extra-?curricular activities|leadership|awards?|hono(?:u)?rs|achievements|hackathons?|competitions?|community|publications?|engagements?|bénévolat|vie associative|activités|prix|distinctions|ehrenamt|auszeichnungen|voluntariado|premios`)},
	{section(Job), heading(`experiences?|history|employment|employment history|internships?|career|expériences?|stages?|parcours|berufserfahrung|erfahrung(?:en)?|praktika|werdegang|experiencia|prácticas`)},
	{section(Project), heading(`projects?|projets?|projekte?|proyectos?|open[ -]source(?: projects| contributions)?|realisations|réalisations|portfolio`)},
	{section(Education), heading(`education|studies|academic background|qualifications|formations?|études|cursus|diplômes?|scolarité|ausbildung|studium|bildung|bildungsweg|educación|formación|estudios`)},
	{languages, heading(`languages?|language skills|langues?|sprachen|sprachkenntnisse|idiomas|lenguas`)},
	{skills, heading(`skills?|skill set|technologies|technology|tools|stack|tech stack|frameworks|programming languages|languages (?:and|&) (?:frameworks|technologies|tools)|databases|compétences?|outils|technologien|kenntnisse|fähigkeiten|it-kenntnisse|edv-kenntnisse|habilidades|competenc(?:es|ies)|competencias|tecnologías|expertise`)},
	{about, heading(`summary|professional summary|profile|about|about me|objective|career objective|profil|kurzprofil|à propos|à propos de moi|über mich|perfil|resumen|sobre mí|résumé|accroche`)},
	{contact, heading(`contact|contact me|contact information|coordonnées|kontakt|contacto|links|liens`)},
	{ignored, heading(`personal information|personal details|persönliche daten|informations personnelles|interests?|hobbies|centres? d['’]intérêts?|loisirs|interessen|hobbys|intereses|references?|références?|referenzen|referencias`)},
}

func heading(words string) *regexp.Regexp {
	return regexp.MustCompile(`(?i)^(?:` + headingWords + `\s+)*(?:` + words + `)(?:\s+(?:` + headingWords + `|` + words + `))*$`)
}

const (
	mostHeadingWords = 5
	longestNumber    = 4 // "2. " in front of a heading
)

// headingOf also finds a heading that shares its line: "Languages: English (C1)".
func headingOf(line string) (s section, rest string, ok bool) {
	name, rest, colon := strings.Cut(line, ":")
	before := strings.IndexFunc(name, unicode.IsLetter)
	name = strings.TrimFunc(name, func(r rune) bool { return !unicode.IsLetter(r) })
	if name == "" || before > longestNumber || len(strings.Fields(name)) > mostHeadingWords || !colon && rest != "" {
		return top, "", false
	}
	for _, h := range headings {
		if h.re.MatchString(name) {
			return h.section, strings.TrimSpace(rest), true
		}
	}
	return top, "", false
}

var allSkills = regexp.MustCompile(`(?i)^\W*(?:[\pL]+ )?(?:skills|compétences|kenntnisse|fähigkeiten|habilidades|competencias)\b`)

type part struct {
	section section
	heading string
	lines   []line
}

func split(text string, links []link.Link) []part {
	parts := []part{{}}
	lines := strings.Split(text, "\n")
	at := make([][]link.Link, len(lines))
	for _, l := range links {
		if l.Line >= 0 && l.Line < len(at) {
			at[l.Line] = append(at[l.Line], l)
		}
	}
	for i := 0; i < len(lines); i++ {
		words, behind := lines[i], at[i]
		if words == "" {
			continue
		}
		now := &parts[len(parts)-1]
		s, rest, ok := headingOf(words)
		if !ok && i+1 < len(lines) && !strings.ContainsAny(words, "0123456789") { // a narrow column breaks a heading over two lines
			if s, rest, ok = headingOf(words + " " + lines[i+1]); ok && rest == "" {
				i++
				words += " " + lines[i]
			} else {
				ok = false
			}
		}
		if ok && rest != "" && len(terms.FindLanguages(rest)) == 0 {
			switch now.section {
			case skills: // "Languages: Go, Python" and "Tools: Git" are lines of the skills
				ok = false
			case section(Job), section(Project):
				if ok = allSkills.MatchString(words); ok { // one line, and the section may go on after it
					parts = append(parts, part{section: skills, lines: []line{{rest, behind}}}, part{section: now.section})
					continue
				}
			}
		}
		if !ok {
			now.lines = append(now.lines, line{words, behind})
			continue
		}
		next := part{section: s, heading: strings.TrimSpace(strings.TrimSuffix(strings.TrimSuffix(words, rest), ":"))}
		if rest != "" {
			next.heading = strings.TrimRight(next.heading, ": ")
			next.lines = []line{{rest, behind}}
		}
		parts = append(parts, next)
	}
	for i, p := range parts {
		body := strings.Join(wordsOf(p.lines), "\n")
		if p.section == languages && len(terms.FindLanguages(body)) == 0 && len(terms.FindSkills(body)) > 0 {
			parts[i].section = skills
		}
	}
	return parts
}

func wordsOf(lines []line) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = l.text
	}
	return out
}

// Version goes up when Read finds more in the same file.
const Version = 2

// Read finds what a resume says, with fixed rules.
func Read(file, text string, links []link.Link, now time.Time) Found {
	f := Found{File: file, Skills: terms.FindSkills(text), links: links}
	parts := split(text, links)
	longest := 0
	for _, l := range strings.Split(text, "\n") {
		longest = max(longest, utf8.RuneCountInString(l))
	}
	var spoken []string
	for _, p := range parts {
		words := wordsOf(p.lines)
		s := Section{Kind: Kind(p.section), Heading: p.heading}
		switch p.section {
		case top:
			head := strings.Join(words, "\n")
			f.Countries, f.Areas = place.Find(head), terms.AreasIn(head)
			f.Sheet.readTop(p.lines)
			continue
		case contact:
			for _, l := range p.lines {
				f.Sheet.readContact(l)
			}
			continue
		case about:
			f.Sheet.Summary = strings.TrimSpace(f.Sheet.Summary + " " + strings.Join(withoutBullets(words), " "))
			continue
		case ignored:
			continue
		case skills:
			s.Groups = groupsOf(p.lines, longest)
			f.mention(s.Groups)
		case languages:
			s.Lines = withoutBullets(words)
			spoken = append(spoken, words...)
		default:
			if len(p.lines) == 0 {
				continue
			}
			entries, clear := entriesOf(Kind(p.section), p.lines, longest)
			for i := range entries {
				entries[i].File = file
			}
			f.Entries = Merge(f.Entries, entries)
			s.Entries = entries
			if !clear {
				s.Lines = words
				if !slices.Contains(f.Unsplit, s.Kind) {
					f.Unsplit = append(f.Unsplit, s.Kind)
				}
			}
		}
		f.Sheet.Sections = append(f.Sheet.Sections, s)
	}
	if len(spoken) > 0 {
		f.Languages = Languages(strings.Join(spoken, " \n"))
	} else {
		for _, p := range parts {
			for _, l := range p.lines {
				if found := Languages(l.text); p.section != section(Job) && p.section != section(Project) && len(found) > 0 && found[0].Level != "" {
					f.Languages = append(f.Languages, found...)
				}
			}
		}
	}
	f.Links = f.ownPages(text)
	f.Study, f.Degree = readStudy(f.Entries, now), highestDegree(f.Entries)
	return f
}

func withoutBullets(lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = withoutBullet(l)
	}
	return out
}

var (
	betweenSkills = regexp.MustCompile(`\s*[,;|•·▪◦●\t]\s*|\s+[/–—-]\s+|\s{2,}`)
	label         = regexp.MustCompile(`^[\pL &/-]{2,40}:\s*`)
	inBrackets    = regexp.MustCompile(`\s*\([^)]*\)?`)
)

const (
	longestSkill   = 30
	mostSkillWords = 3
)

// mention keeps the skills that the resume lists and that no list of skills knows.
func (f *Found) mention(groups []Group) {
	var listed []string
	for _, g := range groups {
		listed = append(listed, g.Skills...)
	}
	for _, x := range listed {
		x = strings.Trim(inBrackets.ReplaceAllString(x, ""), " .:")
		words := len(strings.Fields(x))
		switch {
		case words == 0 || words > mostSkillWords || utf8.RuneCountInString(x) > longestSkill || !strings.ContainsFunc(x, unicode.IsLetter):
		case len(terms.FindSkills(x)) > 0 || slices.Contains(f.Skills, terms.Skill(x)) || terms.Language(x) != "":
		default:
			if level, _ := terms.Level(x); level != "" || slices.ContainsFunc(f.Mentioned, func(y string) bool { return strings.EqualFold(x, y) }) {
				continue
			}
			f.Mentioned = append(f.Mentioned, x)
		}
	}
}

// Languages gives each language the level written next to it. Most resumes
// write it after the name; some write it before ("Native Arabic, fluent English").
func Languages(text string) []Language {
	at := terms.FindLanguages(text)
	if len(at) == 0 {
		return nil
	}
	first, _ := terms.Level(text[:at[0].From])
	last, _ := terms.Level(text[at[len(at)-1].To:])
	before := first != "" && last == ""
	var out []Language
	for i, l := range at {
		from, to := l.From, len(text)
		if i+1 < len(at) {
			to = at[i+1].From
		}
		if before {
			from, to = 0, l.To
			if i > 0 {
				from = at[i-1].To
			}
		}
		quote := text[from:to]
		if !before && i+1 == len(at) {
			quote = ownLines(quote)
		}
		quote = strings.Join(strings.Fields(quote), " ")
		x := Language{Name: l.Name, Quote: strings.Trim(quote, " ,;|·•-(")}
		x.Level, x.Exact = terms.Level(quote)
		out = append(out, x)
	}
	return out
}

// ownLines ends the last language at its line. Its level can stand on the next one.
func ownLines(s string) string {
	first, rest, _ := strings.Cut(s, "\n")
	next, _, _ := strings.Cut(strings.TrimSpace(rest), "\n")
	if level, _ := terms.Level(first); level != "" || len(strings.Fields(next)) > 3 {
		return first
	}
	return first + " " + next
}

var schoolName = regexp.MustCompile(`(?i)(universit|universidad|institut|école|ecole|\bschool|college|hochschule|facult|akademie|academy|polytech|escuela|\b(?:insat|issat|enis|ensi|esprit|insa|epita|epitech|supinfo|supcom|enit|eth|kth|mit)\b)`)

// readStudy takes the studies that aren't over yet, or none. The parts it can't
// find stay empty.
func readStudy(entries []Entry, now time.Time) Study {
	var current *Entry
	for i, e := range entries {
		if e.Kind == Education && e.To != "" && e.To.last(now.AddDate(1000, 0, 0)) >= Now.month(now) && (current == nil || current.To == Now) {
			current = &entries[i]
		}
	}
	if current == nil {
		return Study{}
	}
	var s Study
	for _, p := range strings.Split(current.Title+between+strings.Join(current.Lines, between), between) {
		for _, piece := range strings.Split(p, ", ") {
			if s.School == "" && schoolName.MatchString(piece) {
				s.School = piece
			}
		}
	}
	if c := place.Find(current.Title + "\n" + strings.Join(current.Lines, "\n")); len(c) == 1 {
		s.Country = c[0]
	}
	if current.To != Now {
		s.Until = string(current.To)[:4]
	}
	return s
}

func highestDegree(entries []Entry) string {
	best := ""
	for _, e := range entries {
		if e.Kind != Education {
			continue
		}
		for _, d := range terms.FindDegrees(e.Title + "\n" + strings.Join(e.Lines, "\n")) {
			if terms.DegreeRank(d) > terms.DegreeRank(best) {
				best = d
			}
		}
	}
	return best
}

var (
	linkRE    = regexp.MustCompile(`(?i)\b(?:https?://)?(?:www\.)?(?:(?:github\.com|gitlab\.com|linkedin\.com/in|bitbucket\.org|behance\.net|dribbble\.com|kaggle\.com|huggingface\.co|stackoverflow\.com/users)/[\w./~%-]*[\w/])|\bhttps?://[^\s|,;)]+[\w/]`)
	personsRE = regexp.MustCompile(`(?i)^(?:(?:github\.com|gitlab\.com|bitbucket\.org|behance\.net|dribbble\.com|kaggle\.com|huggingface\.co)/[^/?#]+|linkedin\.com/in/[^/?#]+|stackoverflow\.com/users/.+)$`)
)

// ownPages are the links next to the user's name, those of icons, and the user's pages
// on well-known sites. A link to a project or a certificate belongs to its entry.
func (f *Found) ownPages(text string) []string {
	var out []string
	add := func(url string) {
		if url = address(url); !slices.ContainsFunc(out, func(o string) bool { return bare(o) == bare(url) }) {
			out = append(out, url)
		}
	}
	for _, l := range f.Sheet.Links {
		add(l.URL)
	}
	for _, l := range f.links {
		if isWeb(l.URL) && (l.Line == link.NoLine || personsRE.MatchString(bare(l.URL))) {
			add(l.URL)
		}
	}
	for _, l := range linkRE.FindAllString(text, -1) {
		if personsRE.MatchString(bare(address(l))) {
			add(l)
		}
	}
	return out
}

func bare(url string) string {
	_, url, _ = strings.Cut(strings.ToLower(url), "://")
	return strings.TrimSuffix(strings.TrimPrefix(url, "www."), "/")
}
