package facts

import (
	"slices"
	"strconv"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/pattern"
	"github.com/DalyChouikh/jobproof/internal/terms"
)

// laterDegree is about a degree that the job leads to, not one that it asks for.
var laterDegree = pattern.MustCompile(`(?i)(\bthesis\b|abschlussarbeit|masterarbeit|\bmémoire\b|considering (?:doing )?an? (?:\pL+ )?(?:ph\.?d|doctora|master))`)

// Experience is the number of years the job asks for.
type Experience struct {
	Years int    `json:"years"`
	Most  int    `json:"most,omitempty"` // when it depends, as in "5 years, or 3 with a PhD"
	Quote string `json:"quote"`
	// Several is true when the ad only says "several years", and Years is what I count for it.
	Several bool `json:"several,omitempty"`
}

// Degree is the lowest one that is enough.
type Degree struct {
	Lowest string `json:"lowest"`
	Equal  bool   `json:"equal,omitempty"` // an equivalent is enough, too
	Quote  string `json:"quote"`
}

// Graduation is the years in which the job wants people to finish their studies.
type Graduation struct {
	From  int    `json:"from"`
	To    int    `json:"to,omitempty"`    // 0 means "or later"
	Exact bool   `json:"exact,omitempty"` // it names months or seasons, not only years
	Quote string `json:"quote"`
}

type Kind string

const (
	Intern    Kind = "internship"
	Permanent Kind = "permanent"
	Freelance Kind = "freelance"
)

const (
	severalYears  = 3
	mostYears     = 20 // more than that is the age of a company
	longestSpan   = 6  // years between two graduation dates
	countedNumber = `(\d{1,2}|two|three|four|five|six|seven|eight|ten|deux|trois|quatre|cinq|zwei|drei|vier|fünf|dos|tres|cinco)`
)

var (
	yearsRE      = pattern.MustCompile(`(?i)(?:^|[^\pL\d.,/])` + countedNumber + `\s*\+?\s*(?:(?:-|–|—|to|or|à|ou|bis|oder|a|o)\s*\d{1,2}\s*\+?\s*)?(?:years?|yrs?|ans?|années?|jahren?|jahre|años?)(?:$|[^\pL])`)
	someYears    = pattern.MustCompile(`(?i)((?:several|many|multiple|a number of) years|(?:mehr|lang)jährige\w* (?:\pL+ )?(?:\pL*erfahrung|praxis)|plusieurs années|(?:varios|muchos) años|meerdere jaren|jarenlange)`)
	workTalk     = pattern.MustCompile(`(?i)(years? (?:of )?(?:building|developing|running|operating|leading|managing|designing|writing|shipping|working)|experience|ervaring|expérience|erfahrung|experiencia|expertise|track record|professional|in a similar role|hands-on)`)
	aboutCompany = pattern.MustCompile(`(?i)\b(we|we're|our|us|founded|founders?|nous|notre|nos|wir|unser\w*|nuestr\w*|company|entreprise|unternehmen|gmbh|dienstleister|anbieter)\b`)
	aboutYou     = pattern.MustCompile(`(?i)\b(you|your|you're|vous|votre|vos|tu|ton|sie|ihre?|du|deine?|tienes|tu|candidates?|must|required?|minimum|at least|au moins|mindestens)\b`)
	notNeeded    = pattern.MustCompile(`(?i)(don['’]t need|do not need|not (?:need|required|necessary)|isn['’]t (?:needed|required)|no (?:prior |previous )?experience|contract of|\bcdd\b|years? (?:old|ago)|anniversary|warranty|vesting|visa)`)
	preferred    = pattern.MustCompile(`(?i)(preferred|preferably|\bideal(?:ly)?\b|idéalement|idealerweise|desirable|would be (?:great|nice))`)
	sameWorth    = pattern.MustCompile(`(?i)(or \d{1,2}\+? years|or (?:an? )?(?:equivalent|equal|similar|comparable)|equivalent (?:practical |work |professional )?experience|ou (?:expérience )?équivalent|oder (?:eine )?(?:vergleichbar|gleichwertig|ähnlich)|o equivalente|or relevant experience)`)
	graduates    = pattern.MustCompile(`(?i)(graduat|class of|diplômé|diplomation|absolvent|abschluss (?:im|in))`)
	calendarYear = pattern.MustCompile(`\b20[2-4]\d\b`)
	partOfYear   = pattern.MustCompile(`(?i)\b(spring|summer|fall|autumn|winter|semester|january|february|march|april|may|june|july|august|september|october|november|december|jan|feb|mar|apr|jun|jul|aug|sept?|oct|nov|dec|janvier|février|mars|avril|mai|juin|juillet|août|septembre|octobre|novembre|décembre|printemps|été|automne|hiver|sommer|herbst|frühjahr|juni|juli|oktober|dezember)\b`)
	orLater      = pattern.MustCompile(`(?i)(or later|or beyond|and beyond|onwards?|or after|not? (?:earlier|before)|ou (?:après|plus tard)|oder später)`)
	seniorTitle  = pattern.MustCompile(`(?i)(?:^|[^\pL(])(senior|sr\.?|lead|principal|staff|head of|director|vp|chief|confirmé\w*|expérimenté\w*|erfahrene\w*)(?:$|[^\pL)])`)
	juniorTitle  = pattern.MustCompile(`(?i)\b(junior|graduate|entry[ -]level|débutant\w*|new grad)\b`)
	permanentJob = pattern.MustCompile(`(?i)(?:^|[^\pL])(permanent|cdi|unbefristet\w*|festanstellung|indefinido|tempo indeterminato)(?:$|[^\pL])`)
	permanentAd  = pattern.MustCompile(`(?i)(?:^|[^\pL])(permanent (?:contract|position|role|job|employment)|contrat à durée indéterminée|unbefristete\w* \pL+|contrato indefinido)(?:$|[^\pL])|\bCDI\b`)
	freelanceJob = pattern.MustCompile(`(?i)\b(freelanc\w*|contractor|contract|indépendant\w*|freiberuf\w*)\b`)
	internWord   = pattern.MustCompile(`(?i)(\binterns?\b|internship|\bstages?\b|stagiaire|praktik|\bpfe\b|alternan|apprenti|becari|prácticas|estágio|estagi|staż|stáž|tirocini|co-op|working student|werkstudent)`)
)

// Senior tells whether a title asks for somebody with years of experience.
func Senior(title string) bool {
	return seniorTitle.MatchString(title) && !juniorTitle.MatchString(title)
}

// Says tells whether these words speak of this kind of job.
func (k Kind) Says(words string) bool {
	switch k {
	case Intern:
		return internWord.MatchString(words)
	case Permanent:
		return permanentJob.MatchString(words)
	case Freelance:
		return freelanceJob.MatchString(words)
	}
	return false
}

// level finds what one sentence asks of the user's career so far. plus is true
// under a heading such as "Nice to have".
func (f *Facts) level(sentence string, plus bool) {
	s := untilIdeal(sentence)
	if plus || (plusWords.MatchString(s) || preferred.MatchString(s)) && !strings.Contains(strings.ToLower(s), "required") {
		return
	}
	others := aboutCompany.MatchString(s) && !aboutYou.MatchString(s)
	switch least, most := years(s); {
	case others:
	case least > 0 && (f.Experience == nil || f.Experience.Several || least > f.Experience.Years):
		f.Experience = &Experience{Years: least, Quote: sentence}
		if most > least {
			f.Experience.Most = most
		}
	case f.Experience == nil && someYears.MatchString(s) && workTalk.MatchString(s) && !notNeeded.MatchString(s):
		f.Experience = &Experience{Years: severalYears, Several: true, Quote: sentence}
	}
	if d := terms.FindDegrees(s); f.Degree == nil && len(d) > 0 && d[0] != "school" && !others && (!laterDegree.MatchString(s) || enrolTalk.MatchString(s)) {
		f.Degree = &Degree{d[0], sameWorth.MatchString(s), sentence}
	}
	if f.Graduation == nil && graduates.MatchString(s) {
		var found []int
		for _, y := range calendarYear.FindAllString(s, -1) {
			n, _ := strconv.Atoi(y)
			found = append(found, n)
		}
		if len(found) > 0 && slices.Max(found)-slices.Min(found) <= longestSpan {
			f.Graduation = &Graduation{slices.Min(found), slices.Max(found), partOfYear.MatchString(s), sentence}
			if orLater.MatchString(s) {
				f.Graduation.To = 0
			}
		}
	}
}

func years(s string) (least, most int) {
	if !workTalk.MatchString(s) || notNeeded.MatchString(s) {
		return 0, 0
	}
	for _, m := range yearsRE.FindAllStringSubmatch(s, -1) {
		n := toInt(m[1])
		if n == 0 || n > mostYears {
			continue
		}
		if least == 0 || n < least {
			least = n
		}
		most = max(most, n)
	}
	return least, most
}
