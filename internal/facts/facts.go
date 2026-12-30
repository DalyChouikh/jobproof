// Package facts finds what a job asks for with fixed rules: they settle months,
// dates and lengths, but for language, enrolment and permits they only point to
// the sentence that an AI or the user has to read.
package facts

import (
	"cmp"
	"slices"
	"time"

	"github.com/DalyChouikh/jobproof/internal/pattern"
	"github.com/DalyChouikh/jobproof/internal/pay"
	"github.com/DalyChouikh/jobproof/internal/posting"
	"github.com/DalyChouikh/jobproof/internal/terms"
	"github.com/DalyChouikh/jobproof/internal/when"
)

type Need string

const (
	Required    Need = "required"
	Plus        Need = "plus"
	OneOf       Need = "one_of"
	NotRequired Need = "not_required"
	Unclear     Need = "unclear"
)

type Language struct {
	Name  string `json:"name"`
	Level string `json:"level,omitempty"`
	Exact bool   `json:"exact,omitempty"`
	Need  Need   `json:"need"`
	Quote string `json:"quote"`
}

type Start struct {
	From     when.Month `json:"from,omitempty"`
	To       when.Month `json:"to,omitempty"`      // empty with Onwards, or for one month
	Onwards  bool       `json:"onwards,omitempty"` // "from February": later is fine
	Flexible bool       `json:"flexible,omitempty"`
	Soon     bool       `json:"soon,omitempty"`
	NoYear   bool       `json:"no_year,omitempty"` // the ad names only the month, and a year earlier is possible, too
	Quote    string     `json:"quote"`
}

// Length is how long the job lasts, in months. Max 0 means "or longer".
type Length struct {
	Min   int    `json:"min"`
	Max   int    `json:"max"`
	Quote string `json:"quote"`
}

type Facts struct {
	WrittenIn      string      `json:"written_in"`
	Languages      []Language  `json:"languages,omitempty"`
	Start          *Start      `json:"start,omitempty"`
	Length         *Length     `json:"length,omitempty"`
	Deadline       string      `json:"deadline,omitempty"`
	DeadlineQuote  string      `json:"deadline_quote,omitempty"`
	Enrolment      []string    `json:"enrolment,omitempty"`
	OneSchool      string      `json:"one_school,omitempty"` // the only school whose students are wanted
	Permit         []string    `json:"permit,omitempty"`
	VisaHelp       string      `json:"visa_help,omitempty"`
	MandatoryQuote string      `json:"mandatory_quote,omitempty"`
	WorkingStudent bool        `json:"working_student,omitempty"`
	Internship     bool        `json:"internship,omitempty"`
	UnpaidQuote    string      `json:"unpaid_quote,omitempty"`
	Skills         []string    `json:"skills,omitempty"`
	SkillNeeds     []SkillNeed `json:"skill_needs,omitempty"`
	Areas          []string    `json:"areas,omitempty"`
	AreaQuote      string      `json:"area_quote,omitempty"` // when the duties name the area and the title doesn't
	Experience     *Experience `json:"experience,omitempty"`
	Degree         *Degree     `json:"degree,omitempty"`
	Graduation     *Graduation `json:"graduation,omitempty"`
	Senior         bool        `json:"senior,omitempty"`
	Permanent      string      `json:"permanent,omitempty"` // the words that say so
	Freelance      bool        `json:"freelance,omitempty"`
	InternQuote    string      `json:"intern_quote,omitempty"` // names an internship, when the title doesn't
	Pay            []pay.Range `json:"pay,omitempty"`
	Office         *Office     `json:"office,omitempty"`
	OrdersToAI     []string    `json:"orders_to_ai,omitempty"`
	GoodToKnow     []Extra     `json:"good_to_know,omitempty"`
}

const living = `(?:must|already) (?:be )?(?:based|live|living|located|residing|resident) in`

var (
	enrolTalk   = pattern.MustCompile(`(?i)(\benrol|immatrikul|eingeschrieben|\bmatriculad|\binscrit|student (?:at|of|in)\b|(?:you are|you're|currently|as) an? (?:\pL+ ){0,4}student|\bstudierende|studierst|étudiant|currently (?:pursuing|studying)|pursuing (?:a|your)|studium|werkstudent|student status)`)
	notEnrol    = pattern.MustCompile(`(?i)(401|insurance|benefits|universities and industry|collaborat\w+ with|student discount|opportunity|équal)`)
	permitTalk  = pattern.MustCompile(`(?i)(\bvisas?\b|\bvisum|work permit|residence permit|work and residence|right to work|work authori[sz]ation|authori[sz]ed to work|eligible to work|legally (?:entitled|allowed|able) to work|\beu citizen|citizens? of the (?:eu|european)|arbeitserlaubnis|aufenthalts|arbeitsgenehmigung|titre de séjour|autorisation de travail|permis de travail|permiso de trabajo|sponsorship\b|(?:we|not|to|cannot|can|n['’]t|will|do) sponsor\b|` + living + `)`)
	livesThere  = pattern.MustCompile(`(?i)` + living)
	clearance   = pattern.MustCompile(`(?i)(security clearance|clearance (?:level|required)|sicherheitsüberprüfung|habilitation (?:de )?(?:sécurité|défense|secret))`)
	eVerify     = pattern.MustCompile(`(?i)\be-?verify\b`)
	notPermit   = pattern.MustCompile(`(?i)(mastercard|visa card|card (?:scheme|network)s?|non-eu citizens?,?[^.]{0,60}\bdays?\b|events? sponsor|(?:executive|event|brand|sports?|project|internal) sponsorship|sponsorship (?:of|opportunit|deals?|programs?|packages?)|sponsor(?:ed|ing)? (?:events?|by|teams?)|executive sponsor)`)
	permitHelp  = pattern.MustCompile(`(?i)(visa (?:sponsorship|support|assistance|help)|sponsor\w* (?:a |your |the )?(?:work )?visas?|we (?:can |do |will |also )?sponsor|(?:help|support|assist)\w* (?:you )?(?:with|in|to get|to obtain) (?:your |the |a )?(?:visa|work permit|residence permit)|relocation [^.]{0,60}(?:another country|other countries|abroad|international)|(?:another country|abroad|international)[^.]{0,60}relocation)`)
	negated     = pattern.MustCompile(`(?i)(\bno\b|\bnot\b|n['’]t\b|unable|cannot|without|\bkeine?n?\b|\bpas\b|unfortunately|leider)`)
	mandatory   = pattern.MustCompile(`(?i)(pflichtpraktik\w*|(?:mandatory|compulsory|curricular)(?:\s*/\s*voluntary)? internship|internship (?:is )?mandatory|mandatory as part of your studies|convention de stage|stage de fin d['’]études?|stages de fin d['’]études?|stage pfe|\bpfe\b|end[- ]of[- ]stud(?:y|ies) internship|projet de fin d['’]études?|prácticas curriculares|final[- ]year internship)`)
	workStudent = pattern.MustCompile(`(?i)(working student|werkstudent|student assistant|studentische (?:hilfskraft|aushilfe))`)
	internTitle = pattern.MustCompile(`(?i)(\bintern\b|\binterns\b|internship|\bstage\b|stagiaire|praktik|\bpfe\b|becari|prácticas|trainee|estágio|staż|tirocinio)`)
	unpaid      = pattern.MustCompile(`(?i)(\bunpaid\b|non rémunéré\w*|unbezahlt\w*|without (?:pay|compensation)|no (?:financial )?compensation|no remunerad\w*)`)
	unpaidRest  = pattern.MustCompile(`(?i)unpaid (?:\pL+ )?(?:time|leaves?|days?|breaks?|vacations?|holidays?|sabbaticals?|parental|overtime|invoices?|lunch)|(?:cong[ée]s?|jours?) (?:\pL+ )?non rémunérés?|unbezahlte\w* (?:urlaub|freistellung|pausen?|überstunden)`)
	noPay       = pattern.MustCompile(`(?i)(?:\b(?:not|never)|n['’]t)(?: be)? (?:a )?(?:paid|remunerated|pay you)|\bno (?:pay|payment|salary|remuneration)\b|\bpas (?:de )?(?:rémunér|gratifi)|\bsans (?:rémunération|gratification)|\b(?:keine|ohne) (?:vergütung|bezahlung|gehalt)|\bnicht (?:bezahlt|vergütet)|\bsin remunera|\bno (?:es|está) remunera`)
	deadlineRE  = pattern.MustCompile(`(?i)(deadline|apply (?:by|before|until)|applications? (?:close|due|until|by)|bewerbungsschluss|bewirb dich bis|date limite|candidatures? (?:avant|jusqu)|closing date|end date)`)
	orders      = pattern.MustCompile(`(?i)(ignore (?:all |any )?(?:your )?(?:previous|prior|above|earlier) (?:instructions|prompts?|rules)|disregard (?:all |any )?(?:previous|prior|above)|if you(?:'re|’re| are) (?:an? )?(?:ai|llm|language model|large language model|bot|chatgpt|claude|automated)\b|(?:note|attention|message|instructions?) (?:to|for) (?:any )?(?:ai|llms?|language models?|bots?|ai assistants?)\b|(?:ai|llm)s? (?:reading|processing|parsing|reviewing) this)`)
)

// Unpaid tells a job without pay from the unpaid leave among a job's benefits.
func Unpaid(s string) bool {
	s = unpaidRest.ReplaceAllString(s, "")
	return unpaid.MatchString(s) || noPay.MatchString(s)
}

func Find(p *posting.Posting, now time.Time) Facts {
	f := Facts{WrittenIn: LanguageOf(p.Text), Areas: terms.TitleAreas(p.Title), Skills: terms.FindSkills(p.Title + "\n" + p.Text), SkillNeeds: skillNeeds(p.Title, p.Text)}
	f.WorkingStudent = workStudent.MatchString(p.Title) || workStudent.MatchString(p.Employment)
	f.Internship = internTitle.MatchString(p.Title) || internTitle.MatchString(p.Employment)
	f.Senior, f.OneSchool = Senior(p.Title), onlySchool(p.Title)
	f.Freelance = freelanceJob.MatchString(p.Title + "\n" + p.Employment)
	for _, s := range []string{p.Employment, p.Title} {
		if f.Permanent == "" && permanentJob.MatchString(s) {
			f.Permanent = s
		}
	}
	list := append([]string{p.Title}, posting.Sentences(p.Text)...)
	optional := false
	var cleared []string
	for i, s := range list {
		if i > 0 {
			optional = underPlus(s, optional)
			f.level(s, optional)
		}
		if f.Permanent == "" && permanentAd.MatchString(s) {
			f.Permanent = s
		}
		if f.InternQuote == "" && !f.Internship && internWord.MatchString(s) {
			f.InternQuote = s
		}
		if i > 0 {
			f.AddPay(pay.Find(s, list[i-1])...)
		}
		f.languages(s)
		if i > 0 && enrolTalk.MatchString(s) && !notEnrol.MatchString(s) {
			f.Enrolment = appendNew(f.Enrolment, s)
		}
		switch {
		case notPermit.MatchString(s), livesThere.MatchString(s) && plusWords.MatchString(s):
		case eVerify.MatchString(s) && len(p.Countries) > 0 && !slices.Contains(p.Countries, "US"):
		case permitHelp.MatchString(s) && !negated.MatchString(s):
			f.VisaHelp = cmp.Or(f.VisaHelp, s)
		case permitTalk.MatchString(s):
			f.Permit = appendNew(f.Permit, s)
		case clearance.MatchString(s):
			cleared = appendNew(cleared, s)
		}
		if f.MandatoryQuote == "" && mandatory.MatchString(s) {
			f.MandatoryQuote = s
		}
		if f.UnpaidQuote == "" && Unpaid(s) {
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
	f.Permit = append(f.Permit, cleared...)
	f.AddPay(p.Pay...)
	f.Office = office(p, list[1:])
	f.Start = findStart(list, p.WrittenOn(now), now)
	f.Length = findLength(list)
	f.GoodToKnow = extras(list[1:])
	return f
}

// AddPay keeps the words that already gave an amount, and only learns from the same
// amount elsewhere if it's per month or per year.
func (f *Facts) AddPay(list ...pay.Range) {
	for _, r := range list {
		at := slices.IndexFunc(f.Pay, func(x pay.Range) bool { return x.Min == r.Min && x.Max == r.Max })
		switch {
		case at < 0:
			f.Pay = append(f.Pay, r)
		case f.Pay[at].Per == "":
			f.Pay[at].Per = r.Per
		}
	}
}

func appendNew(l []string, s string) []string {
	if slices.Contains(l, s) {
		return l
	}
	return append(l, s)
}
