package facts

import (
	"strconv"
	"strings"
	"time"

	"github.com/DalyChouikh/jobproof/internal/pattern"
	"github.com/DalyChouikh/jobproof/internal/when"
)

var (
	startTalk  = pattern.MustCompile(`(?i)(\bstart|\bbegin|\bcommenc|\bdébut|\bdémarr|\beintritt|\bbeginn|\bab (?:dem )?(?:sofort|\d|\pL+ 20)|à partir|dès (?:le |que )|earliest|frühest|kicks? off|\bcohort\b|\bintake\b|incorporaci|inicio|available from|\bfrom (?:\d|` + monthWord + `))`)
	hiring     = pattern.MustCompile(`(?i)((?:start|begin|commenc|open)\w* (?:\pL+ ){0,2}(?:review|interview|screen|shortlist|recruit|select|hiring)|(?:reviews?|interviews?|screenings?|selection|recruitment|hiring|application)(?: process| period| window| phase| rounds?)? (?:will )?(?:start|begin|commence|open)|applications? (?:will )?open|bewerbungsphase|candidatures? (?:ouvert|à partir))`)
	notStart   = pattern.MustCompile(`(?i)(founded|since|gegründet|depuis|fondée|raised|\bsaw\b|start-?up|series [a-e]\b|posted|published|graduat|deadline|apply (?:by|before)|bewerbungsschluss|date limite|born|kick-?start|annual|company[- ]wide|off-?site|retreat|new (?:office|building|headquarters)|neue[sn]? büro|nouveaux? bureaux?|starting (?:salary|point)|get(?:ting)? started)`)
	flexible   = pattern.MustCompile(`(?i)(flexible (?:start|beginn|starting)|start(?:ing)?(?: date)?[^.]{0,20}(?:flexible|by (?:mutual |prior )?(?:agreement|arrangement)|negotiable|to be (?:agreed|discussed))|nach (?:absprache|vereinbarung)|by (?:prior |mutual )?(?:agreement|arrangement)|/ ?alignment|à convenir|(?:your|the) preferred start(?:ing)? date|date de début flexible)`)
	soon       = pattern.MustCompile(`(?i)(\basap\b|as soon as possible|immediate(?:ly)? (?:start|available|availability)?|start(?:ing)? (?:now|immediately)|ab sofort|schnellstmöglich|nächstmöglich|dès que possible|immédiat|de inmediato)`)
	onwards    = pattern.MustCompile(`(?i)(earliest|frühest|\bfrom\b|\bab\b|à partir|onwards?|or later|dès |or after|starting from|au plus tôt)`)
	startDate  = pattern.MustCompile(`(?i)start(?:ing)? (?:date|on|in)\b`)
	startLabel = pattern.MustCompile(`(?i)(\bstart(?:ing)? date|date de début|\bstart(?:datum|termin)|eintrittsdatum)`)
	range2     = pattern.MustCompile(`(?i)(\bto\b|\buntil\b|\band\b|\bor\b|\bbis\b|\bund\b|\boder\b|\bet\b|\bou\b|\bà\b|-|–|/)`)
	season     = pattern.MustCompile(`(?i)\b(spring|summer|autumn|fall|winter|printemps|été|automne|hiver|frühjahr|sommer|herbst)\s+(20\d\d)\b`)
)

const monthWord = `(?:january|february|march|april|may|june|july|august|september|october|november|december|janvier|février|mars|avril|mai|juin|juillet|août|septembre|octobre|novembre|décembre|januar|februar|märz|juni|juli|oktober|dezember)`

func findStart(list []string, written, now time.Time) *Start {
	var loose *Start
	for i, s := range list {
		if notStart.MatchString(s) && !startDate.MatchString(s) || hiring.MatchString(s) && !startLabel.MatchString(s) {
			continue
		}
		talk := startTalk.MatchString(s) || i == 0
		m := plausible(when.Months(s, written), now)
		if talk && len(m) > 0 {
			st := &Start{From: m[0], To: m[0], Quote: s, Flexible: flexible.MatchString(s)}
			st.NoYear = !calendarYear.MatchString(s) && len(plausible([]when.Month{m[0].Add(-12)}, written)) > 0
			if len(m) > 1 && m[1].Index() > m[0].Index() && m[1].Index()-m[0].Index() <= 8 && range2.MatchString(s) {
				st.To = m[1]
				for i := 2; i < len(m) && m[i].Index() == st.To.Index()+1; i++ {
					st.To = m[i]
				}
				if _, end := inSeason(s); end.Index() > st.To.Index() {
					st.To = end
				}
			} else if onwards.MatchString(s) && i > 0 {
				st.To, st.Onwards = "", true
			}
			if i > 0 {
				return st
			}
			loose = st
			continue
		}
		if from, to := inSeason(s); from != "" && (talk || i == 0) && loose == nil {
			loose = &Start{From: from, To: to, Quote: s}
			continue
		}
		if loose == nil && talk && flexible.MatchString(s) {
			loose = &Start{Flexible: true, Quote: s}
		}
		if loose == nil && soon.MatchString(s) && startTalk.MatchString(s) {
			loose = &Start{Soon: true, Quote: s}
		}
	}
	return loose
}

var seasons = map[string][2]int{"spring": {3, 5}, "printemps": {3, 5}, "frühjahr": {3, 5}, "summer": {6, 8}, "été": {6, 8}, "sommer": {6, 8}, "autumn": {9, 11}, "fall": {9, 11}, "automne": {9, 11}, "herbst": {9, 11}, "winter": {1, 2}, "hiver": {1, 2}}

func inSeason(s string) (from, to when.Month) {
	x := season.FindStringSubmatch(s)
	if x == nil {
		return "", ""
	}
	year, _ := strconv.Atoi(x[2])
	months := seasons[strings.ToLower(x[1])]
	return when.Of(year, months[0]), when.Of(year, months[1])
}

func plausible(m []when.Month, now time.Time) []when.Month {
	var out []when.Month
	n := when.Of(now.Year(), int(now.Month())).Index()
	for _, x := range m {
		if d := x.Index() - n; d >= -4 && d <= 20 {
			out = append(out, x)
		}
	}
	return out
}
