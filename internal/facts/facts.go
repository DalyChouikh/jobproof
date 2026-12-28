// Package facts finds what a job asks for with fixed rules, without AI. Rules are
// reliable for months, dates and lengths. For language, enrolment and permits
// they only point to the right sentence: its meaning is read by the AI or by the
// user.
package facts

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/DalyChouikh/jobproof/internal/place"
	"github.com/DalyChouikh/jobproof/internal/posting"
	"github.com/DalyChouikh/jobproof/internal/terms"
	"github.com/DalyChouikh/jobproof/internal/when"
)

// Need says how much a language matters.
type Need string

const (
	Required    Need = "required"
	Plus        Need = "plus"
	OneOf       Need = "one_of" // one of several languages is enough
	NotRequired Need = "not_required"
	Unclear     Need = "unclear"
)

// Language is a language the job mentions.
type Language struct {
	Name  string `json:"name"`
	Level string `json:"level,omitempty"`
	Exact bool   `json:"exact,omitempty"` // the level is written as A1 to C2
	Need  Need   `json:"need"`
	Quote string `json:"quote"`
}

// Start is when the job begins.
type Start struct {
	From     when.Month `json:"from,omitempty"`
	To       when.Month `json:"to,omitempty"`       // empty with OnwardsOK, or for one month
	Onwards  bool       `json:"onwards,omitempty"`  // "from February": later is fine
	Flexible bool       `json:"flexible,omitempty"` // "by agreement"
	Soon     bool       `json:"soon,omitempty"`     // "as soon as possible"
	Quote    string     `json:"quote"`
}

// Length is how long the job lasts, in months. Max 0 means "or longer".
type Length struct {
	Min   int    `json:"min"`
	Max   int    `json:"max"`
	Quote string `json:"quote"`
}

// Facts is everything the rules found.
type Facts struct {
	WrittenIn      string     `json:"written_in"` // language of the text itself
	Languages      []Language `json:"languages,omitempty"`
	Start          *Start     `json:"start,omitempty"`
	Length         *Length    `json:"length,omitempty"`
	Deadline       string     `json:"deadline,omitempty"`
	DeadlineQuote  string     `json:"deadline_quote,omitempty"`
	Enrolment      []string   `json:"enrolment,omitempty"` // sentences to read
	Permit         []string   `json:"permit,omitempty"`    // sentences to read
	VisaHelp       string     `json:"visa_help,omitempty"` // a sentence that offers help with a visa
	MandatoryQuote string     `json:"mandatory_quote,omitempty"`
	WorkingStudent bool       `json:"working_student,omitempty"`
	Internship     bool       `json:"internship,omitempty"`
	UnpaidQuote    string     `json:"unpaid_quote,omitempty"`
	Skills         []string   `json:"skills,omitempty"`
	Areas          []string   `json:"areas,omitempty"` // named by the title
	OrdersToAI     []string   `json:"orders_to_ai,omitempty"`
}

var (
	languageTalk = regexp.MustCompile(`(?i)(languages?|skills?|fluen|proficien|speak|spoken|written|\blevel\b|knowledge|native|command of|communicat|kenntnis|sprach|\bniveau\b|ma[iî]tris|courant|parl(?:e|é|ez)|idioma|nivel|\b[ABC][12]\b|required|mandatory|\bplus\b|advantage|asset|helpful|useful|not needed|bilingu|in Wort und Schrift|verhandlungssicher|fließend|environnement)`)
	// "German: Not required", as the job boards list it.
	boardLine    = regexp.MustCompile(`(?i)^(\pL+): (not required|required|fluent|native|basic|good|a plus|optional|[abc][12])\b`)
	notRequired  = regexp.MustCompile(`(?i)(not (?:a )?(?:strict )?(?:required|requirement|needed|necessary|mandatory|a must)|\bno (?:\pL+ )?(?:german|french|spanish|polish|dutch)\b|nicht (?:erforderlich|notwendig)|keine deutschkenntnisse|pas (?:requis|nécessaire|obligatoire)|n['’]est pas (?:requis|nécessaire|obligatoire)|without (?:any )?(?:german|french))`)
	plusWords    = regexp.MustCompile(`(?i)(\bplus\b|advantage|\basset\b|nice[ -]to[ -]have|\bbonus\b|\bhelpful\b|\buseful\b|optional|beneficial|preferred|\bideally\b|appreciated|welcome|von vorteil|wünschenswert|idealerweise|gerne auch|un atout|apprécié|souhaité|serait un|valorable|se valorar|would love)`)
	softWords    = regexp.MustCompile(`(?i)(\buseful\b|\bhelpful\b|preferred|\bideally\b|idealerweise|souhaité)`)
	notALanguage = regexp.MustCompile(`(?i)\b(german|french|spanish|english|polish|dutch|italian)\s+(aerospace|engineers?|company|companies|market|customers?|clients?|team|office|government|law|tech|startups?|scale-?ups?|cities|city|machine|railway|association|train|lessons?|classes|courses?|banks?|economy|leader|universit(?:y|ies)|states?|teaching)\b|(german|french|spanish|english) (?:and|&) \pL+ (?:markets?|teams?|customers?)|(?:language )?(?:courses?|classes|lessons?)[^.]{0,40}\b(?:in|incl\.?|including)\b[^.]{0,30}(german|french|english|spanish)|équipes? (?:françaises?|francophones? et)|bancaires? français`)
	orJoin       = regexp.MustCompile(`(?i)(and\s*/\s*or|\bor\b|\boder\b|und\s*/\s*oder|\bou\b|et\s*/\s*ou)`)

	startTalk = regexp.MustCompile(`(?i)(\bstart|\bbegin|\bcommenc|\bdébut|\bdémarr|\beintritt|\bbeginn|\bab (?:dem )?(?:sofort|\d|\pL+ 20)|à partir|dès (?:le |que )|earliest|frühest|kicks? off|\bcohort\b|\bintake\b|incorporaci|inicio|available from|\bfrom (?:\d|` + monthWord + `))`)
	notStart  = regexp.MustCompile(`(?i)(founded|since|gegründet|depuis|fondée|raised|\bsaw\b|start-?up|series [a-e]\b|posted|published|graduat|deadline|apply (?:by|before)|bewerbungsschluss|date limite|born|kick-?start|starting (?:salary|point)|get(?:ting)? started)`)
	flexible  = regexp.MustCompile(`(?i)(flexible (?:start|beginn|starting)|start(?:ing)?(?: date)?[^.]{0,20}(?:flexible|by (?:mutual |prior )?(?:agreement|arrangement)|negotiable|to be (?:agreed|discussed))|nach (?:absprache|vereinbarung)|by (?:prior |mutual )?(?:agreement|arrangement)|/ ?alignment|à convenir|(?:your|the) preferred start(?:ing)? date|date de début flexible)`)
	soon      = regexp.MustCompile(`(?i)(\basap\b|as soon as possible|immediate(?:ly)? (?:start|available|availability)?|start(?:ing)? (?:now|immediately)|ab sofort|schnellstmöglich|nächstmöglich|dès que possible|immédiat|de inmediato)`)
	onwards   = regexp.MustCompile(`(?i)(earliest|frühest|\bfrom\b|\bab\b|à partir|onwards?|or later|dès |or after|starting from|au plus tôt)`)
	range2    = regexp.MustCompile(`(?i)(\bto\b|\buntil\b|\band\b|\bor\b|\bbis\b|\bund\b|\boder\b|\bet\b|\bou\b|\bà\b|-|–|/)`)
	season    = regexp.MustCompile(`(?i)\b(spring|summer|autumn|fall|winter|printemps|été|automne|hiver|frühjahr|sommer|herbst)\s+(20\d\d)\b`)

	number      = `(\d{1,2}|one|two|three|four|five|six|seven|eight|nine|ten|twelve|deux|trois|quatre|cinq|sept|huit|drei|vier|fünf|sechs|acht|zwölf)`
	monthsRE    = regexp.MustCompile(`(?i)` + number + `\s*(?:months?\s*)?(?:(-|–|to|or|à|ou|bis|oder|/)\s*` + number + `)?[\s\-‑]*(?:\+\s*)?(?:months?|mois|monate?n?|meses)(?:$|[^\pL])`)
	lengthTalk  = regexp.MustCompile(`(?i)(\bduration\b|\bdurée\b|\bdauer\b|\bduración\b|\blength\b|zeitraum|\bfor (?:a period|\d|` + `six|three|four|five)|internships?|\bstages?\b|praktik|intern\b|working student|commit|period of|full[- ]time role|minimum|at least|mindestens|au moins|contract|pfe\b|recommended)`)
	notLength   = regexp.MustCompile(`(?i)(per month|a month|/ ?month|monthly|par mois|pro monat|/ ?monat|€|\beur\b|\bvacation|holiday|\bdays? off|\bleave\b|after \w+ months|once you|\bprobation|last \w+ months|past \w+ months|within (?:the )?(?:first |next )?\w+ months|months? ago|livrée?s? en|in (?:just |only )?\w+ months\b|over the (?:last|past)|every \w+ months|raised|experience|erfahrung|expérience|months? of (?:continuous )?(?:employment|work)|notice)`)
	atLeast     = regexp.MustCompile(`(?i)(at least|minimum|\bmin\.?\b|mindestens|au moins|or (?:more|longer)|\+)`)
	upTo        = regexp.MustCompile(`(?i)(up to|jusqu|bis zu|maximum|\bmax\.?\b|at most|hasta)`)
	numberWords = map[string]int{"one": 1, "two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "seven": 7, "eight": 8, "nine": 9, "ten": 10, "twelve": 12, "deux": 2, "trois": 3, "quatre": 4, "cinq": 5, "sept": 7, "huit": 8, "drei": 3, "vier": 4, "fünf": 5, "sechs": 6, "acht": 8, "zwölf": 12}

	enrolTalk   = regexp.MustCompile(`(?i)(\benrol|immatrikul|eingeschrieben|\bmatriculad|\binscrit|student (?:at|of|in)\b|(?:you are|you're|currently|as) an? (?:\pL+ ){0,4}student|\bstudierende|studierst|étudiant|currently (?:pursuing|studying)|pursuing (?:a|your)|studium|werkstudent|student status)`)
	notEnrol    = regexp.MustCompile(`(?i)(universities and industry|collaborat\w+ with|student discount|opportunity|équal)`)
	permitTalk  = regexp.MustCompile(`(?i)(\bvisa|work permit|residence permit|work and residence|right to work|work authori[sz]ation|authori[sz]ed to work|eligible to work|legally (?:entitled|allowed|able) to work|\beu citizen|citizens? of the (?:eu|european)|arbeitserlaubnis|aufenthalts|arbeitsgenehmigung|titre de séjour|autorisation de travail|permis de travail|permiso de trabajo|sponsor(?:ship)?\b|(?:must|already) (?:be )?(?:based|live|living|located|residing|resident) in|relocation (?:support|package|assistance))`)
	notPermit   = regexp.MustCompile(`(?i)(events? sponsor|sponsor(?:ed|ing)? (?:events?|by|teams?)|executive sponsor)`)
	permitHelp  = regexp.MustCompile(`(?i)(visa (?:sponsorship|support|assistance|help)|sponsor\w* (?:a |your |the )?(?:work )?visas?|we (?:can |do |will |also )?sponsor|(?:help|support|assist)\w* (?:you )?(?:with|in|to get|to obtain) (?:your |the |a )?(?:visa|work permit|residence permit)|relocation [^.]{0,60}(?:another country|other countries|abroad|international)|(?:another country|abroad|international)[^.]{0,60}relocation)`)
	negated     = regexp.MustCompile(`(?i)(\bno\b|\bnot\b|n['’]t\b|unable|cannot|without|\bkeine?n?\b|\bpas\b|unfortunately|leider)`)
	mandatory   = regexp.MustCompile(`(?i)(pflichtpraktik\w*|(?:mandatory|compulsory|curricular)(?:\s*/\s*voluntary)? internship|internship (?:is )?mandatory|mandatory as part of your studies|convention de stage|stage de fin d['’]études?|stages de fin d['’]études?|stage pfe|\bpfe\b|end[- ]of[- ]stud(?:y|ies) internship|projet de fin d['’]études?|prácticas curriculares|final[- ]year internship)`)
	workStudent = regexp.MustCompile(`(?i)(working student|werkstudent|student assistant|studentische (?:hilfskraft|aushilfe))`)
	internTitle = regexp.MustCompile(`(?i)(\bintern\b|\binterns\b|internship|\bstage\b|stagiaire|praktik|\bpfe\b|becari|prácticas|trainee|estágio|staż|tirocinio)`)
	unpaid      = regexp.MustCompile(`(?i)(\bunpaid\b|non rémunéré\w*|unbezahlt\w*|without (?:pay|compensation)|no (?:financial )?compensation|no remunerad\w*)`)
	deadlineRE  = regexp.MustCompile(`(?i)(deadline|apply (?:by|before|until)|applications? (?:close|due|until|by)|bewerbungsschluss|bewirb dich bis|date limite|candidatures? (?:avant|jusqu)|closing date|end date)`)
	orders      = regexp.MustCompile(`(?i)(ignore (?:all |any )?(?:your )?(?:previous|prior|above|earlier) (?:instructions|prompts?|rules)|disregard (?:all |any )?(?:previous|prior|above)|if you(?:'re|’re| are) (?:an? )?(?:ai|llm|language model|large language model|bot|chatgpt|claude|automated)\b|(?:note|attention|message|instructions?) (?:to|for) (?:any )?(?:ai|llms?|language models?|bots?|ai assistants?)\b|(?:ai|llm)s? (?:reading|processing|parsing|reviewing) this)`)
)

const monthWord = `(?:january|february|march|april|may|june|july|august|september|october|november|december|janvier|février|mars|avril|mai|juin|juillet|août|septembre|octobre|novembre|décembre|januar|februar|märz|juni|juli|oktober|dezember)`

// Find reads a posting with the rules.
func Find(p *posting.Posting, now time.Time) Facts {
	f := Facts{WrittenIn: writtenIn(p.Text), Areas: terms.TitleAreas(p.Title), Skills: terms.FindSkills(p.Title + "\n" + p.Text)}
	f.WorkingStudent = workStudent.MatchString(p.Title) || workStudent.MatchString(p.Employment)
	f.Internship = internTitle.MatchString(p.Title) || internTitle.MatchString(p.Employment)
	list := append([]string{p.Title}, posting.Sentences(p.Text)...)
	for i, s := range list {
		f.languages(s)
		if i > 0 && enrolTalk.MatchString(s) && !notEnrol.MatchString(s) {
			f.Enrolment = appendNew(f.Enrolment, s)
		}
		if permitTalk.MatchString(s) && !notPermit.MatchString(s) {
			if permitHelp.MatchString(s) && !negated.MatchString(s) {
				if f.VisaHelp == "" {
					f.VisaHelp = s
				}
			} else {
				f.Permit = appendNew(f.Permit, s)
			}
		}
		if f.MandatoryQuote == "" && mandatory.MatchString(s) {
			f.MandatoryQuote = s
		}
		if f.UnpaidQuote == "" && unpaid.MatchString(s) {
			f.UnpaidQuote = s
		}
		if f.Deadline == "" && deadlineRE.MatchString(s) {
			if d := when.Dates(s); len(d) > 0 {
				f.Deadline, f.DeadlineQuote = d[len(d)-1], s
			}
		}
		if orders.MatchString(s) {
			f.OrdersToAI = appendNew(f.OrdersToAI, s)
		}
	}
	f.Start = findStart(list, now)
	f.Length = findLength(list)
	return f
}

func appendNew(l []string, s string) []string {
	for _, x := range l {
		if x == s {
			return l
		}
	}
	return append(l, s)
}

/* ---------- languages ---------- */

func (f *Facts) languages(s string) {
	clean := notALanguage.ReplaceAllStringFunc(s, func(m string) string { return strings.Repeat(" ", len(m)) })
	at := terms.FindLanguages(clean)
	if len(at) == 0 || !(languageTalk.MatchString(clean) || boardLine.MatchString(strings.TrimSpace(clean))) {
		return
	}
	var one []Language // "German and/or English" share one level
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
		case i+1 < len(at) && either(clean[l.To:at[i+1].From]), i > 0 && either(clean[at[i-1].To:l.From]):
			x.Need = OneOf
		case plusWords.MatchString(clean[l.From:to]) || (len(at) == 1 && plusWords.MatchString(clean)):
			x.Need = Plus
			if softWords.MatchString(clean) && x.Level != "" {
				x.Need = Unclear // "German (B1), useful for …": wanted, but how much?
			}
		}
		if x.Need == OneOf {
			for _, y := range one {
				if x.Level == "" {
					x.Level, x.Exact = y.Level, y.Exact
				}
			}
			one = append(one, x)
		}
		f.add(x)
	}
}

var (
	joiner   = regexp.MustCompile(`(?i)(,|;|/|\band\b|\bund\b|\bet\b|\bor\b|\boder\b|\bou\b|\by\b|\bsowie\b)`)
	brackets = regexp.MustCompile(`\([^)]*\)`)
)

func blank(s string) string { return strings.Repeat(" ", len(s)) }

// either reports whether the words between two languages mean "one of them".
func either(between string) bool {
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

func writtenIn(text string) string {
	best, score := "", 0
	for _, l := range []string{"English", "German", "French", "Spanish", "Portuguese", "Italian", "Polish", "Dutch"} {
		if n := len(stop[l].FindAllStringIndex(text, -1)); n > score {
			best, score = l, n
		}
	}
	return best
}

/* ---------- start ---------- */

func findStart(list []string, now time.Time) *Start {
	var loose *Start
	for i, s := range list {
		if notStart.MatchString(s) && !regexp.MustCompile(`(?i)start(?:ing)? (?:date|on|in)\b`).MatchString(s) {
			continue
		}
		talk := startTalk.MatchString(s) || i == 0
		m := when.Months(s, now)
		m = years(m, now)
		if talk && len(m) > 0 {
			st := &Start{From: m[0], To: m[0], Quote: s, Flexible: flexible.MatchString(s)}
			if len(m) > 1 && m[1].Index() > m[0].Index() && m[1].Index()-m[0].Index() <= 8 && range2.MatchString(s) {
				st.To = m[1]
			} else if onwards.MatchString(s) && i > 0 {
				st.To, st.Onwards = "", true
			}
			if i > 0 {
				return st
			}
			loose = st
			continue
		}
		if x := season.FindStringSubmatch(s); x != nil && (talk || i == 0) && loose == nil {
			y, _ := strconv.Atoi(x[2])
			span := map[string][2]int{"spring": {3, 5}, "printemps": {3, 5}, "frühjahr": {3, 5}, "summer": {6, 8}, "été": {6, 8}, "sommer": {6, 8}, "autumn": {9, 11}, "fall": {9, 11}, "automne": {9, 11}, "herbst": {9, 11}, "winter": {1, 2}, "hiver": {1, 2}}[strings.ToLower(x[1])]
			loose = &Start{From: when.Of(y, span[0]), To: when.Of(y, span[1]), Quote: s}
			continue
		}
		if loose == nil && flexible.MatchString(s) {
			loose = &Start{Flexible: true, Quote: s}
		}
		if loose == nil && soon.MatchString(s) && startTalk.MatchString(s) {
			loose = &Start{Soon: true, Quote: s}
		}
	}
	return loose
}

// years drops months that can't be a start: long past or years away.
func years(m []when.Month, now time.Time) []when.Month {
	var out []when.Month
	n := when.Of(now.Year(), int(now.Month())).Index()
	for _, x := range m {
		if d := x.Index() - n; d >= -4 && d <= 20 {
			out = append(out, x)
		}
	}
	return out
}

/* ---------- length ---------- */

func toInt(s string) int {
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	return numberWords[strings.ToLower(s)]
}

var durationWord = regexp.MustCompile(`(?i)(\bduration\b|\bdurée\b|\bdauer\b|\bduración\b|zeitraum)`)

func findLength(list []string) *Length {
	var best *Length
	bestRank := 0
	for i, s := range list {
		if notLength.MatchString(s) && !durationWord.MatchString(s) {
			// A long line can hold both: keep going only if the length stands apart.
			if !regexp.MustCompile(`(?i)` + number + `[\s\-‑]*(?:months?|mois|monate?n?)[\s-]*(?:\(?\w+\)?\s+){0,3}(?:internship|stage|praktikum)`).MatchString(s) {
				continue
			}
		}
		if i > 0 && !lengthTalk.MatchString(s) {
			continue
		}
		m := monthsRE.FindStringSubmatchIndex(s)
		if m == nil {
			continue
		}
		a, b := toInt(s[m[2]:m[3]]), 0
		if m[6] >= 0 {
			b = toInt(s[m[6]:m[7]])
		}
		if a == 0 || a > 24 {
			continue
		}
		l := &Length{Min: a, Max: a, Quote: s}
		before := s[max(0, m[0]-25):m[1]]
		switch {
		case b > a:
			l.Max = b
		case atLeast.MatchString(before):
			l.Max = 0
		case upTo.MatchString(before):
			l.Min = 1
		}
		rank := 1
		if durationWord.MatchString(s) {
			rank = 3
		} else if i == 0 || regexp.MustCompile(`(?i)(internship|\bstage\b|praktikum)`).MatchString(s) {
			rank = 2
		}
		if rank > bestRank {
			best, bestRank = l, rank
		}
	}
	return best
}

/* ---------- places in a sentence ---------- */

var schoolPlace = regexp.MustCompile(`(?i)(?:universit\w*|hochschule|school|college|école|uni|institution)\b[^.;]{0,30}?\b(?:in|at|of|à|en|der|de)\b\s+([^.;]{2,60})`)

// SchoolPlace returns the countries where a sentence wants the user to be
// enrolled: "a university in Berlin or Brandenburg" gives Germany.
func SchoolPlace(sentence string) []string {
	var out []string
	if m := schoolPlace.FindStringSubmatch(sentence); m != nil {
		out = place.Find(m[1])
	}
	if m := regexp.MustCompile(`(?i)\b(german|french|spanish|polish|dutch|italian|eu|european|deutschen?)\s+(?:universit\w*|hochschule|school|college)`).FindStringSubmatch(sentence); m != nil {
		c := map[string]string{"german": "DE", "deutsche": "DE", "deutschen": "DE", "french": "FR", "spanish": "ES", "polish": "PL", "dutch": "NL", "italian": "IT", "eu": place.EU, "european": place.EU}[strings.ToLower(m[1])]
		if c != "" && !place.Has(out, c) {
			out = append(out, c)
		}
	}
	return out
}
