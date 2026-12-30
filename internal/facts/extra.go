package facts

import (
	"slices"
	"strconv"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/pattern"
	"github.com/DalyChouikh/jobproof/internal/place"
)

// Extra is something to know before applying that says nothing about whether the
// user can apply.
type Extra struct {
	About string `json:"about"`
	Says  string `json:"says"`
	Quote string `json:"quote"`
}

const (
	aboutOnCall  = "On call"
	aboutTimes   = "Working times"
	aboutHours   = "Hours"
	aboutTravel  = "Travel"
	aboutLicence = "Driving licence"
	aboutChecks  = "Background check"
	aboutSend    = "To send"
	aboutLetter  = "Cover letter"
	aboutTest    = "Test"
	aboutAI      = "AI"
)

var extraOrder = []string{aboutHours, aboutTimes, aboutOnCall, aboutTravel, aboutLicence, aboutSend, aboutLetter, aboutAI, aboutTest, aboutChecks}

type named struct {
	name string
	re   *pattern.Pattern
}

func namesIn(s string, list []named) []string {
	var out []string
	for _, x := range list {
		if x.re.MatchString(s) {
			out = append(out, x.name)
		}
	}
	return out
}

func extras(sentences []string) []Extra {
	var found []Extra
	add := func(about, says, quote string) {
		at := slices.IndexFunc(found, func(x Extra) bool { return x.About == about })
		switch {
		case says == "":
		case at < 0 || about == aboutSend && !slices.ContainsFunc(found, func(x Extra) bool { return x.Says == says }):
			found = append(found, Extra{about, says, quote})
		case strings.HasPrefix(found[at].Says, "No "), about == aboutTravel && found[at].Says == someTravel || about == aboutTimes && len(says) > len(found[at].Says):
			found[at] = Extra{about, says, quote}
		}
	}
	optional := false
	for _, sentence := range sentences {
		optional = underPlus(sentence, optional)
		s := untilIdeal(sentence)
		if orders.MatchString(s) {
			continue
		}
		if !optional && !plusWords.MatchString(s) && !desirable.MatchString(s) {
			add(aboutOnCall, onCall(s), sentence)
			add(aboutTimes, workingTimes(s), sentence)
			add(aboutTravel, travel(s), sentence)
			add(aboutLicence, licence(s), sentence)
		}
		add(aboutHours, hoursAWeek(s), sentence)
		add(aboutChecks, backgroundCheck(s), sentence)
		add(aboutTest, test(s), sentence)
		if aiRule.MatchString(s) && !theirAI.MatchString(s) {
			add(aboutAI, "It says how you may use it when you apply", sentence)
			continue
		}
		wanted, letter := toSend(s)
		add(aboutSend, wanted, sentence)
		add(aboutLetter, letter, sentence)
	}
	slices.SortStableFunc(found, func(a, b Extra) int {
		return slices.Index(extraOrder, a.About) - slices.Index(extraOrder, b.About)
	})
	return found
}

var (
	refusal   = pattern.MustCompile(`(?i)(\b(?:no|not|never|without|cannot|kein\w*|nicht|ohne|pas|sans|aucune?|geen|niet)\b|n['’]t\b)`)
	noRefusal = pattern.MustCompile(`(?i)((?:do not|don['’]t) (?:forget|hesitate|mind)|(?:geen|kein|no) proble+m|n['’]oublie[zr]? pas|n['’]hésite[zr]? pas|vergiss (?:bitte )?nicht|\bnot only\b|nicht nur|\bno (?:more|later|less) than\b)`)
)

func saysNo(s string) bool { return refusal.MatchString(noRefusal.ReplaceAllString(s, "")) }

var desirable = pattern.MustCompile(`(?i)\bdesirable\b`)

var (
	onCallWord = pattern.MustCompile(`(?i)(\bon[- ]call\b|rufbereitschaft|bereitschaftsdienst|\bastreintes?\b|\bpikett|consignatiedienst|storingsdienst|piketdienst)`)
	onCallDuty = pattern.MustCompile(`(?i)(participa|\btak(?:e|ing) part|\bjoin|\bshare|rotation|\brota\b|responsibilit|\bduty\b|\bduties\b|requir|comfortable|flexib|willing|available|open to|possible|implique|\byou(?: wi|['’])ll be on[- ]call|bereitschaft|pikett|dienst)`)
	notOnCall  = pattern.MustCompile(`(?i)(\b(?:no|without|without any|keine?n?|ohne|pas d['’]|sans|aucune) ?(?:on[- ]call|rufbereitschaft|bereitschaftsdienst|pikett|astreinte)|\bon[- ]call (?:\pL+ )?(?:is|are) not (?:required|needed|expected))`)
	takesPart  = pattern.MustCompile(`(?i)^\W*(?:you(?:['’]ll| will)? (?:also )?)?(?:participate|take part|share|join|carry)\b.{0,50}\bon[- ]call\b`)
	otherWork  = pattern.MustCompile(`(?i)(experience|experienced|expertise|understanding|\bhave been|proven|knowledge|practices|standards|culture|maturity|\bhelp\w* teams|advoca)`)
)

func onCall(s string) string {
	switch {
	case !onCallWord.MatchString(s):
		return ""
	case notOnCall.MatchString(s):
		return "No on-call duty"
	case saysNo(s):
		return ""
	case takesPart.MatchString(s), onCallDuty.MatchString(s) && !otherWork.MatchString(s):
		return "On-call duty comes with the job"
	}
	return ""
}

const shifts = "shifts"

const workWords = `\b(?:work|working|available|availability|flexib\w*|schedule|shifts?|cover|covering|coverage|arbeite\w*|bereit|travailler|disponib\w*|werken)\b`

var (
	unusualTimes = []named{
		{shifts, pattern.MustCompile(`(?i)(\b(?:nights?|day|evening|morning|afternoon|rotating|rotational|shifting|varying|varied|weekend|overnight|am|pm|swing)[ -]shifts?\b|\bshifts? (?:pattern|schedule|premium|allowance|available)|\bwork(?:ing)? (?:\pL+ ){0,3}shifts?\b|schicht(?:dienst|arbeit|system|betrieb|zulage|bereit)|(?:nacht|spät|früh|wechsel)schicht|travail posté|\b[23]x8\b|horaires décalés|\bshift (?:du matin|de l['’]après)|ploegendienst|turnos rotativos)`)},
		{"nights", pattern.MustCompile(`(?i)(` + workWords + `[^.;]{0,60}\b(?:nights?|overnight|nachts|de nuit)\b|\b(?:night|overnight)[ -]shifts?\b|nacht(?:schicht|dienst|arbeit)|\bnachts\b[^.;]{0,40}arbeit|travail de nuit)`)},
		{"weekends", pattern.MustCompile(`(?i)(` + workWords + `[^.;]{0,70}\b(?:weekends?|week-ends?|wochenenden?|saturdays?|sundays?|samstags?|sonntags?)\b|\bweekend (?:work|shifts?|coverage)|wochenendarbeit|\b(?:wochenenden?|weekend)\b[^.;]{0,40}\b(?:arbeit\w*|werken))`)},
	}
	holidays   = named{"holidays", pattern.MustCompile(`(?i)(\bholidays?\b|feiertag|jours fériés)`)}
	otherTimes = pattern.MustCompile(`(?i)(wellness|three-day|company[- ](?:wide|weekend)|weekend (?:chef|hack|trip|bier)|weekends? off|\b(?:game|movie|pizza|team|quiz|karaoke|poker|fun|hotel|start-?up)s? nights?|\b(?:conduct|manage|lead|plan|optimi[sz])\w* )`)
	shiftLine  = pattern.MustCompile(`(?i)^\W*shifts?(?: \pL+)?\s?[:-].*(?:\d|\pLday\b)`)
)

func workingTimes(s string) string {
	times := namesIn(s, unusualTimes)
	hasHours := shiftLine.MatchString(s)
	switch {
	case len(times) == 0 && !hasHours, otherTimes.MatchString(s), saysNo(s):
		return ""
	case hasHours && (len(times) == 0 || slices.Equal(times, []string{shifts})):
		return "It names the times of your shift"
	case hasHours && times[0] != shifts:
		times = append([]string{shifts}, times...)
	}
	if len(times) > 1 || times[0] != shifts {
		times = append(times, namesIn(s, []named{holidays})...)
	}
	return "It can mean " + place.Join(times, "and")
}

const (
	fewestHours = 8
	mostHours   = 60
)

var (
	weekHours   = pattern.MustCompile(`(?i)(?:(\bmin\.?|mindestens|at least|minimum|\bab|\bfrom)\s|(\bmax\.?|up to|bis zu|maximum)\s)?(\d{1,2}(?:[.,]\d+)?)(?:\s?(?:-|–|to|bis|à|tot)\s?(\d{1,2}(?:[.,]\d+)?))?\s?-?\s?(?:hours?|hrs?|h|std\.?|stunden|heures|horas|uur)\b\.?\s?-?(?:/|\b(?:per|a|each|pro|die|par|por|in der)\b)?\s?(?:week|woche|sem\b|semaine|semana|work ?week)`)
	timeOfOther = pattern.MustCompile(`(?i)(\bsav(?:e|es|ed|ing)\b|\bspar(?:t|en)\b|customers?|kunden|clients?|support (?:is )?available|overtime|überstunden)`)
)

func hoursAWeek(s string) string {
	m := weekHours.FindStringSubmatch(s)
	if m == nil || timeOfOther.MatchString(s) {
		return ""
	}
	least, most := strings.Replace(m[3], ",", ".", 1), strings.Replace(m[4], ",", ".", 1)
	from, _ := strconv.ParseFloat(least, 64)
	to, _ := strconv.ParseFloat(most, 64)
	if from < fewestHours || max(from, to) > mostHours {
		return ""
	}
	switch {
	case to > from:
		return least + " to " + most + " hours a week"
	case m[1] != "":
		return "At least " + least + " hours a week"
	case m[2] != "":
		return "Up to " + least + " hours a week"
	}
	return least + " hours a week"
}

const (
	someTravel = "The job includes travel"
	travelWord = `(?:travel|travell?ing)\b`
	travelStem = `(?:travel|reiseanteil|reise|reisen|dienstreisen|déplacements)`
	share      = `(up to |bis zu |jusqu['’]à |maximum |max\.? ?)?\(?(\d{1,2}) ?%?(?:\s?(?:-|–|to|bis|à)\s?(\d{1,2}))? ?(?:%|percent|prozent)\s?(\+|or more)?`
)

var (
	travelTalk  = pattern.MustCompile(`(?i)(\b(?:willing\w*|able|ability|available|open|ready|flexib\w*|comfortable|happy|expect\w*|requir\w*|must|will|need\w*|involves?|includes?|mind)\b[^.;]{0,60}\b` + travelWord + `|\bcan (?:also )?` + travelWord + `|\b` + travelWord + `[^.;]{0,50}(?:\brequired|\bexpected|\bpart of|\bmandatory|\bas needed|\bup to|\d ?%|of the time|\bmay be)|\b(?:occasional|regular|frequent|some|significant|domestic|international|business|weekend)(?: \pL+){0,3} ` + travelWord + `|^\W*travel(?: \pL+)?\s?:|^\W*travel (?:to|at|approximately|regularly|occasionally|frequently|and network|as needed)\b|\bwith travel\W*$|\breiseanteil\b|\blust\b[^.;]{0,60}\bzu reisen\b|reisebereit|reisetätigkeit|dienstreisen|\b(?:gelegentlich\w*|regelmäßig\w*|bereit)\b[^.;]{0,30}\breisen\b|reisbereid|itinérant|\bdéplacements\b)`)
	noTravel    = pattern.MustCompile(`(?i)(\b(?:no|without) (?:\pL+ )?travel\b|\btravel (?:is )?not (?:required|needed|expected)|(?:n['’]t|\bnot) (?:\pL+ )?(?:need|have|required|expected|involve|include|require)(?: to)? travel|\bkeine? (?:dienst)?reise|reisebereitschaft [^.;]{0,20}nicht (?:erforderlich|nötig|notwendig)|\b(?:pas|sans|aucun) (?:de )?déplacement)`)
	paidTravel  = pattern.MustCompile(`(?i)(travell?ers?\b|travel(?:perk| (?:industry|tech\w*|market\w*|insurance|benefits?|expenses?|reimburs\w*|allowance|stipend|arrangements?|plans?|agenc\w*|polic\w*|platform|perks?|cost|discounts?|options?|compensation|budget|management|products?|accident|credits?|start-?up|compan\w*|brands?|experience|sustainabl\w*|and (?:spend|expense)|& expense))|(?:air|social|corporate|sustainable) travel|freedom to travel|flexibility of travel|travel the world|commut|deutschlandticket|reimburs|public transport|frais de déplacement|fahrtkosten|per km|\bleisure\b|\bbook(?:ing)?\b|\bteilnahme an\b|\b(?:it|this|that) (?:will |can )?(?:also )?travels?\b)`)
	otherShare  = pattern.MustCompile(`(?i)(?:%|percent|prozent)\)?\s(?:\pL+ )?(?:remote|home[- ]?office|hybrid|bonus|discount|rabatt|office|in the office)\b`)
	travelShare = pattern.MustCompile(`(?i)` + travelStem + `[^;]{0,140}?` + share + `|` + share + ` (?:of )?(?:\pL+ ){0,2}` + travelStem)
)

func travel(s string) string {
	switch {
	case noTravel.MatchString(s):
		return "No travel"
	case !travelTalk.MatchString(s) || paidTravel.MatchString(s) || saysNo(s):
		return ""
	}
	m := travelShare.FindStringSubmatch(s)
	if m == nil || otherShare.MatchString(s) {
		return someTravel
	}
	upTo, least, most, more := m[1]+m[5], m[2]+m[6], m[3]+m[7], m[4]+m[8]
	switch {
	case most != "":
		return least + " to " + most + "% of the time"
	case more != "":
		return least + "% of the time or more"
	case upTo != "":
		return "Up to " + least + "% of the time"
	}
	return "About " + least + "% of the time"
}

var licenceWord = pattern.MustCompile(`(?i)(\bdriving licen[cs]e|\bdriver['’]?s['’]? licen[cs]e|\bführerschein(?:e|s)?\b|\bfahrerlaubnis\b|\bpermis (?:de conduire|b\b)|carn[eé]t? de conducir|\brijbewijs\b)`)

func licence(s string) string {
	if licenceWord.MatchString(s) && !saysNo(s) {
		return "It asks for one"
	}
	return ""
}

var (
	record      = pattern.MustCompile(`(?i)(criminal (?:record|and background)|\bDBS\b|führungszeugnis|casier judiciaire|certificate of (?:good )?conduct|\bVOG\b|antecedentes penales)`)
	drugTest    = pattern.MustCompile(`(?i)(drug[- ](?:test|screen))`)
	background  = pattern.MustCompile(`(?i)(background (?:check|screening|investigation|verification)|pre-employment (?:check|screen)|(?:reference|criminal) and background)`)
	referees    = pattern.MustCompile(`(?i)(reference checks?\b)`)
	maybe       = pattern.MustCompile(`(?i)\b(?:may|might|gegebenenfalls|ggf)\b`)
	otherChecks = pattern.MustCompile(`(?i)(never ask|criminal histor|expertise|knowledge|experience|\bmanag|administ|legally permissible|workflow|we handle|focus on)`)
)

func backgroundCheck(s string) string {
	switch {
	case otherChecks.MatchString(s), saysNo(s):
	case drugTest.MatchString(s):
		return "One is part of hiring, with a drug test"
	case background.MatchString(s) && maybe.MatchString(s):
		return "One may be part of hiring"
	case background.MatchString(s):
		return "One is part of hiring"
	case record.MatchString(s):
		return "Your criminal record is checked"
	case referees.MatchString(s):
		return "They ask people who worked with you"
	}
	return ""
}

const coverLetter = "a cover letter"

const letterWord = `(?:cover letters?|motivation(?:al)? letter|letter of motivation|\banschreiben|motivationsschreiben|lettres? de motivation|carta de (?:presentación|motivación)|motivatiebrief)`

var (
	letterWords = pattern.MustCompile(`(?i)` + letterWord)
	papers      = []named{
		{"your portfolio", pattern.MustCompile(`(?i)(\b(?:your|an?|updated|dein|ihr|ton|votre|je) portfolio\b)`)},
		{"work samples", pattern.MustCompile(`(?i)((?:work|writing|code) samples?\b|arbeitsproben?\b)`)},
		{"your grades", pattern.MustCompile(`(?i)(\btranscripts?\b|relevés? de notes|noten(?:spiegel|übersicht|auszug)|leistungsübersicht)`)},
		{"certificates", pattern.MustCompile(`(?i)(zeugnisse\b|\bdiplom(?:e|as)\b|\bcertificates\b)`)},
		{"references", pattern.MustCompile(`(?i)(\b(?:two|three|\d|provide|names? of)(?: \pL+)? references\b)`)},
		{"your salary expectation", pattern.MustCompile(`(?i)(salary expectations?|desired salary|gehaltsvorstellung|gehaltswunsch|lohnvorstellung|prétentions salariales|expectativas salariales)`)},
		{"your earliest start", pattern.MustCompile(`(?i)((?:earliest|preferred|possible|desired) (?:possible )?start(?:ing)? date|frühestmöglich\w* (?:eintritt|start|beginn)\w*|eintrittstermin)`)},
	}

	sendTalk  = pattern.MustCompile(`(?i)(\b(?:send|submit|include|attach|upload|enclose|apply with|along with|ask for|we review|look at your)\b|applications? with\b|\bwith your application\b|\bschick|\bsende?\b|\bfüge?\b|\bnenne?n?\b|erzähl|bewerbung|unter angabe|\bstuur|\benvoy|\benvoie|\bpostule|\bjoi(?:ns|gnez|ndre)\b|votre candidature|nous examinons)`)
	otherSend = pattern.MustCompile(`(?i)(redact|\bomit|voluntar|\bforecast|customers?\b|kunden)`)
	english   = pattern.MustCompile(`(?i)(?:\b(?:cvs?|resume|résumé|lebenslauf|applications?|bewerbung(?:sunterlagen)?|candidature)\b[^.;]{0,30}\b(?:in|auf|en)\s+(english|englisch|anglais|german|deutsch|allemand|french|französisch|français|dutch|spanish)\b)`)

	noLetter = pattern.MustCompile(`(?i)((?:\bno\b|\bskip\b|(?:n['’]t|\bnot) (?:need|send|include|attach|write|add|want|require|ask for)|\bwithout\b|\bkein\w*|\bohne\b|verzicht\w*|\bpas besoin d|\bsans\b|\bgeen\b)[^.;]{0,30}` + letterWord + `|` + letterWord + `[^.;]{0,40}(?:\b(?:not|nicht) (?:needed|required|necessary|nötig|notwendig|erforderlich)|n['’]t (?:needed|required|necessary)|weglassen|verzicht|(?:brauch|benötig)\w*[^.;]{0,20}\bnicht\b|\bpas nécessaire))`)
	lacksIt  = pattern.MustCompile(`(?i)\b(?:without|ohne|sans)\b[^.;]{0,20}` + letterWord + `[^.;]{0,60}(?:\bnot\b|n['’]t\b|\bnicht\b|\bne\b|\bpas\b|reject|ignor)`)
	longOne  = pattern.MustCompile(`(?i)\b(?:lang\w*|long|seitenlang\w*)\b[^.;]{0,20}` + letterWord)
	freely   = pattern.MustCompile(`(?i)(\boptional\b|freiwillig|facultati|\bif you (?:like|want)\b|\bnot mandatory|nicht (?:zwingend|verpflichtend)|\bpas obligatoire)`)
)

var inEnglish = map[string]string{
	"english": "English", "englisch": "English", "anglais": "English", "german": "German", "deutsch": "German", "allemand": "German",
	"french": "French", "französisch": "French", "français": "French", "dutch": "Dutch", "spanish": "Spanish",
}

func toSend(s string) (wanted, aboutTheLetter string) {
	list := namesIn(s, papers)
	if m := english.FindStringSubmatch(s); m != nil {
		list = append(list, "your application in "+inEnglish[strings.ToLower(m[1])])
	}
	sends := len(list) > 0 && sendTalk.MatchString(s) && !otherSend.MatchString(s) && !saysNo(s)
	if !letterWords.MatchString(s) {
		if sends {
			return capital(list), ""
		}
		return "", ""
	}
	switch {
	case lacksIt.MatchString(s):
		return capital([]string{coverLetter}), ""
	case freely.MatchString(s):
		return "", "Optional"
	case noLetter.MatchString(s) && longOne.MatchString(s):
		return "", "A long one isn't needed"
	case noLetter.MatchString(s):
		return "", "Not needed"
	case sends:
		return capital(append([]string{coverLetter}, list...)), ""
	case sendTalk.MatchString(s) && !saysNo(s):
		return capital([]string{coverLetter}), ""
	}
	return "", ""
}

func capital(list []string) string {
	s := place.Join(list, "and")
	if s == "" {
		return ""
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

var (
	tests = []named{
		{"a take-home task", pattern.MustCompile(`(?i)(take[- ]?home)`)},
		{"a coding test", pattern.MustCompile(`(?i)(coding (?:challenge|test|exercise|interview)|live coding|codility|codesignal|hackerrank)`)},
		{"a technical test", pattern.MustCompile(`(?i)(technical (?:assessment|test|exercise|assignment|challenge)\b|test technique)`)},
		{"a case study", pattern.MustCompile(`(?i)(\bcase study\b|fallstudie\b|cas pratique|étude de cas)`)},
		{"a trial day", pattern.MustCompile(`(?i)(probetag\b|probearbeit(?:en|stag)?\b|trial day)`)},
	}
	hiringStep = pattern.MustCompile(`(?i)(interview|\bround\b|\bstage\b|\bstep\b|\bour process\b|hiring process|→|\bwe(?:['’]ll| will)? (?:send|invite|ask) you|invit|entretien|gespräch|bewerbungs|assignment)`)
	otherTest  = pattern.MustCompile(`(?i)(organisier|\bbuild |\bdevelop|\bconduct|\bdevices?\b|frameworks?\b)`)
)

func test(s string) string {
	if !hiringStep.MatchString(s) || otherTest.MatchString(s) || saysNo(s) {
		return ""
	}
	return capital(namesIn(s, tests))
}

const aiWord = `\b(?:AI|KI|IA|ChatGPT|LLMs?)\b`

var (
	aiRule  = pattern.MustCompile(`(?i)(` + aiWord + `[- ](?:generated|written) (?:\pL+ ){0,2}(?:cover letters?|applications?|cvs?|resumes?|answers?|responses?)|\b(?:use|using|rely|rather than|without|help of|assistance of)\b[^.;]{0,40}` + aiWord + `[^.;]{0,80}\b(?:your (?:application|answers|cover letter|cv|resume)|(?:the|our|your) (?:interviews?|hiring process)|during (?:the |our )?interviews?|when (?:you )?apply)|` + aiWord + ` (?:policy|guidelines)[^.]{0,60}\b(?:interview|candidates?|appl))`)
	theirAI = pattern.MustCompile(`(?i)(\bwe (?:\pL+ )?use\b|\b(?:uses|leverages)\b|\bour AI\b)`)
)
