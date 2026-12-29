package facts

import (
	"strings"

	"github.com/DalyChouikh/jobproof/internal/pattern"
	"github.com/DalyChouikh/jobproof/internal/posting"
)

const workWeek = 5

// Office has Days 0 when the ad doesn't say how many days a week, and no Quote
// when only the job page's own label says so.
type Office struct {
	Place posting.Workplace `json:"place"`
	Days  int               `json:"days,omitempty"`
	Quote string            `json:"quote,omitempty"`
}

const (
	dayCount  = `(\d|one|two|three|four|five|une?|deux|trois|quatre|cinq|eine?n?|zwei|drei|vier|fünf|uno?|dos|tres|cuatro|cinco|dois|três|quatro)`
	dayWord   = `(?:days?|jours?|tage?n?|días?|dias?)`
	shortWeek = `(?:\s*(?:out of|sur|von|de)\s*(?:5|five|cinq|fünf|cinco))?`
)

var (
	daysAWeek   = pattern.MustCompile(`(?i)(?:^|[^\pL\d.,/])` + dayCount + `(?:\s*(?:-|–|to|or|à|ou|bis|oder|a|o)\s*` + dayCount + `)?\s*(?:full\s)?(?:` + dayWord + shortWeek + `|x)(?:$|[^\pL])`)
	outOfFive   = pattern.MustCompile(`(?i)` + dayWord + `\s*(?:out of|sur|von|de)\s*(?:5|five|cinq|fünf|cinco)`)
	weekWord    = pattern.MustCompile(`(?i)(week|semaine|woche|semana|/\s?wk)`)
	otherPeriod = pattern.MustCompile(`(?i)^\s*(?:(?:per|a|an|each|every|/|par|pro|im|por|al)\s*)(?:month|year|quarter|mois|an\b|année|trimestre|monat|jahr|quartal|mes\b|año|ano\b)`)
	officeWord  = pattern.MustCompile(`(?i)(\boffices?\b|on[- ]?site|in[- ]person|sur (?:site|place)|\bbureaux?\b|présentiel|vor ort|\bbüros?\b|präsenz|presencia|oficina|escritório)`)
	homeWord    = pattern.MustCompile(`(?i)(\bremote(?:ly)?\b|(?:from|at) home|home[- ]?office|télétravail|teletrabaj|teletrabalho|smart ?working|à distance|à domicile|a distancia|mobile[sn]? arbeiten)`)
	flexOffice  = pattern.MustCompile(`(?i)(flex(?:ible)?[- ]office|bureau flexible|flexible bureau|office (?:manager|365)|microsoft office|(?:back|front|middle)[- ]office)`)
	hybridWord  = pattern.MustCompile(`(?i)(\bhybrid(?:e[sn]?)?\b|híbrido)`)
	hybridJob   = pattern.MustCompile(`(?i)(hybrid[ -]+(?:remote |work(?:ing)? |onsite )?(?:position|role|job|work\b|working|model|modus|mode|set-?up|policy|schedule|presence|arrangement|capacity)|mode (?:de travail )?hybride|travail hybride|hybrides? (?:arbeit|modell)|modelo (?:de trabajo |de trabalho )?híbrido|trabajo híbrido|trabalho híbrido|^\W*hybrid\W*$)`)
	allRemote   = pattern.MustCompile(`(?i)((?:fully|100\s?%|completely|entirely|full)[- ]*(?:remote|télétravail|homeoffice|remoto)|remote[- ]only|(?:is|as) a remote (?:position|role|job)|télétravail (?:total|complet|à 100)|entièrement (?:en |à )(?:télétravail|distance|remote)|(?:vollständig|komplett) remote|totalmente (?:remot|en remoto))`)
	notRemote   = pattern.MustCompile(`(?i)(remote (?:work )?(?:is|isn['’]t) (?:not )?(?:possible|available|an option)|not a (?:fully )?remote (?:position|role|job)|no remote\b|(?:pas|sans) (?:de )?télétravail|kein(?:e)? (?:homeoffice|remote)|(?:fully|100\s?%|full[- ]time) (?:on[- ]?site|in[- ]office|in the office|in[- ]person|présentiel|presencial|vor ort))`)
	onSiteJob   = pattern.MustCompile(`(?i)(\bon[- ]?site (?:position|role|job)\b|\b(?:position|role|job) is on[- ]?site\b)`)
	saysYes     = pattern.MustCompile(`(?i)remote (?:work )?is (?:possible|available|an option)`)
	aside       = pattern.MustCompile(`(?i)(interview|entretien|entrevista|gespräch|debrief|étude de cas|exercise|business case|case study|assessment|onboarding|training|workshop|\btravel|trade ?show|\bevents?\b|allowance|stipend|equipment|benefits package|insurance|workforce|deployments?|infrastructure|\bSaaS\b|\bcustomers?\b|\bclients?\b|\bcloud\b)`)
)

// office looks for the days that the job wants someone in the office. A number of
// days at home says it too: up to 2 of 5 at home leaves 3.
func office(p *posting.Posting, sentences []string) *Office {
	var remote, hybrid, onSite *Office
	for _, s := range sentences {
		if aside.MatchString(s) {
			continue
		}
		if days, ok := OfficeDays(s); ok {
			return days
		}
		switch {
		case onSite == nil && (notRemote.MatchString(s) && !saysYes.MatchString(s) || onSiteJob.MatchString(s) && !hybridWord.MatchString(s) && !homeWord.MatchString(s)):
			onSite = &Office{Place: posting.OnSite, Days: workWeek, Quote: s}
		case remote == nil && allRemote.MatchString(s):
			remote = &Office{Place: posting.Remote, Quote: s}
		case hybrid == nil && hybridJob.MatchString(s):
			hybrid = &Office{Place: posting.Hybrid, Quote: s}
		}
	}
	for _, o := range []*Office{onSite, remote, hybrid} {
		if o != nil {
			return o
		}
	}
	switch {
	case p.Remote:
		return &Office{Place: posting.Remote}
	case p.Workplace != "":
		return &Office{Place: p.Workplace}
	}
	return nil
}

// OfficeDays reads one sentence, and returns false without a number of days in it.
func OfficeDays(s string) (*Office, bool) {
	plain := flexOffice.ReplaceAllStringFunc(s, func(m string) string { return strings.Repeat(" ", len(m)) })
	list := daysAWeek.FindAllStringSubmatchIndex(plain, -1)
	if list == nil {
		return nil, false
	}
	atOffice, atHome := officeWord.MatchString(plain), homeWord.MatchString(plain)
	aWeek := weekWord.MatchString(plain) || outOfFive.MatchString(plain) || hybridWord.MatchString(plain) || flexOffice.MatchString(s) || atOffice && atHome
	if !aWeek || !atOffice && !atHome {
		return nil, false
	}
	least := -1
	for i, m := range list {
		start, end := 0, len(plain)
		if i > 0 {
			start = list[i-1][1]
		}
		if i+1 < len(list) {
			end = list[i+1][0]
		}
		if otherPeriod.MatchString(plain[m[1]-1 : end]) {
			continue
		}
		low := toInt(plain[m[2]:m[3]])
		high := low
		if m[4] >= 0 {
			high = toInt(plain[m[4]:m[5]])
		}
		if low < 1 || high > workWeek || high < low {
			continue
		}
		switch where(plain[start:m[0]], plain[m[1]-1:end]) {
		case posting.OnSite:
			least = max(least, low)
		case posting.Remote:
			least = max(least, workWeek-high)
		}
	}
	switch {
	case least < 0:
		return nil, false
	case least == 0:
		return &Office{Place: posting.Remote, Quote: s}, true
	case least == workWeek:
		return &Office{Place: posting.OnSite, Days: least, Quote: s}, true
	}
	return &Office{Place: posting.Hybrid, Days: least, Quote: s}, true
}

// where says what a number of days is about: the nearest word after it, or else
// the nearest one before it.
func where(before, after string) posting.Workplace {
	first := func(s string) (office, home int) {
		office, home = len(s)+1, len(s)+1
		if at := officeWord.FindStringIndex(s); at != nil {
			office = at[0]
		}
		if at := homeWord.FindStringIndex(s); at != nil {
			home = at[0]
		}
		return office, home
	}
	if office, home := first(after); office != home {
		if office < home {
			return posting.OnSite
		}
		return posting.Remote
	}
	last := func(re *pattern.Pattern) int {
		at := re.FindAllStringIndex(before, -1)
		if at == nil {
			return -1
		}
		return at[len(at)-1][0]
	}
	switch office, home := last(officeWord), last(homeWord); {
	case office > home:
		return posting.OnSite
	case home > office:
		return posting.Remote
	}
	return ""
}

// TalksOfOffice reports whether words say where the work is done.
func TalksOfOffice(words string) bool {
	return officeWord.MatchString(words) || homeWord.MatchString(words) || hybridWord.MatchString(words)
}
