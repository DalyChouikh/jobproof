package pay

import (
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/DalyChouikh/jobproof/internal/pattern"
)

const (
	number = `\d{1,3}(?:[.,\x{00a0}\x{202f} '’]\d{3})+(?:[.,]\d{1,2})?|\d+(?:[.,]\d{1,2})?`
	money  = `(?:USD|CAD|AUD|NZD|SGD|HKD)\s?\$|R\$|CA\$|C\$|US\$|A\$|AU\$|NZ\$|S\$|HK\$|[$€£₹¥₩₺₪₦₴]|(?:EUR|USD|GBP|CHF|CAD|AUD|NZD|SGD|HKD|TND|MAD|DZD|EGP|SEK|NOK|DKK|PLN|CZK|HUF|RON|TRY|AED|SAR|QAR|ILS|INR|JPY|CNY|KRW|BRL|MXN|ZAR|NGN|KES|UAH|euros?|dollars?|dinars?|zł|DT)\b`
	// one amount with its currency on either side or on none: "$95.4K", "1200 €", "250,000"
	amount = `(` + money + `)?\s?(` + number + `)(\s?[kK]\b)?(?:\s?(` + money + `))?`
	joint  = `\s*(?:-|–|—|to|and|bis|und|à|a|et|y|e|até|tot|en)\s*`
)

var (
	anyMoney = pattern.MustCompile(`(?i)` + money)

	single = pattern.MustCompile(`(?i)` + amount + `(\s?\+)?`)
	double = pattern.MustCompile(`(?i)` + amount + joint + amount + `(\s?\+)?`)

	large = pattern.MustCompile(`(?i)^\s?(?:m|bn|b|mm|t|mio|mrd|mds?|million\w*|millones|milliards?|billion\w*|trillion\w*|milliarden|%|percent)\b|^\s?%`)

	payWord = pattern.MustCompile(`(?i)(salar|salaire|gehalt|vergütung|entlohnung|verdienst|rémunér|gratification|indemnité de stage|compensation|\bpay\b|pay range|\bpaid\b|\bwages?\b|lohn\b|\bstipend\b|remunera|\bbrut\b|brutto|\bgross\b|\bbefore tax(?:es)?\b|\byou(?:['’]ll| will| can)? earn\b|\bbruto\b|\bOTE\b|on[- ]target|day rate|daily rate|hourly rate|tagessatz|\bTJM\b|base range)`)
	// other money in an ad: the company's, and what comes on top of the pay
	otherMoney = pattern.MustCompile(`(?i)(rais(?:ed|ing)|fund|series [a-h]\b|revenue|turnover|\bARR\b|valu(?:ed|ation)|invest|chiffre d['’]affaires|umsatz|facturación|\bdeals?\b|contract value|budget|\bspen[dt]|\bsav(?:e|ed|ings?)\b|reimburs|expense|allowance|voucher|ticket|\bmeals?\b|lunch|\bfood\b|\bgym\b|sport|training|learning|education|equipment|home[- ]office|remote work|relocation|housing|transport|commut|mobility|internet|\bphone\b|well-?(?:ness|being)|bonus|bonif|prime\b|referral|\bequity\b|stock|\bshares?\b|donat|per (?:user|seat|customer|night)|\bcustomers?\b|\btransactions?\b|zuschuss|budget|weiterbildung|guthaben|remboursement|frais|mutuelle|chèque|cadeau|\bfee\b|\bfine\b|\bpremium\b|\bprice\b|\bcosts?\b|401)`)

	periods = []struct {
		per Per
		re  *pattern.Pattern
	}{
		{Hour, pattern.MustCompile(`(?i)(?:(?:\b(?:per|an|a|par|pro|die|por|la|each)|/|de l['’])\s*(?:hours?|hr|h|heure|stunde|std|hora|uur)\b|\bhourly|stündlich|stundenlohn)`)},
		{Day, pattern.MustCompile(`(?i)(?:(?:\b(?:per|a|par|pro|por|each)|/)\s*(?:day|jour|tag|dag|día|dia)\b|\b(?:daily|day) rate|tagessatz|\bTJM\b)`)},
		{Week, pattern.MustCompile(`(?i)(?:(?:\b(?:per|a|par|pro|por|each)|/)\s*(?:week|semaine|woche|semana)\b|\bweekly)`)},
		{Month, pattern.MustCompile(`(?i)(?:(?:\b(?:per|a|par|pro|im|por|al|each)|/)\s*(?:months?|mo|mois|monat|maand|mes|mês)\b|\bmonthly|mensuel|monatlich|mensual|mensa(?:l|is)\b)`)},
		{Year, pattern.MustCompile(`(?i)(?:(?:\b(?:per|a|par|pro|im|por|al|each)|/)\s*(?:years?|yr|an|année|jahr|jaar|año|ano)\b|\bannual|\bannuel|\byearly|\bjährlich|jahres(?:gehalt|brutto)|\bp\.\s?a\.|\bper annum|\banual)`)},
	}

	// "40 hours per week" and "30 days of holiday per year" say nothing about the pay
	otherCount = pattern.MustCompile(`(?i)\d+\s*-?\s*(?:hours?|hrs?|h|heures?|stunden|std|horas?|uur|days?|jours?|tage|días|dagen|weeks?|wochen|semaines?)\b(?: \pL+){0,3}\s*(?:per|a|an|each|/|par|pro|por|im)\s*(?:day|week|month|year|jour|semaine|mois|an|année|tag|woche|monat|jahr|semana|mes|año|dag|maand|jaar)\b`)
	commission = pattern.MustCompile(`(?i)^\W*commissions?\W*$`)
	netWord    = pattern.MustCompile(`(?i)(\bnet\b|\bnets?\b|\bnetto\b|\bneto\b|after tax)`)
	targetWord = pattern.MustCompile(`(?i)(\bOTE\b|on[- ]target|with commission|incl\w* (?:commission|variable))`)
	fromWord   = pattern.MustCompile(`(?i)(?:\bfrom|starting(?: at| from)?|\bminimum(?: \pL+){0,3} of|at least|à partir d['e’]\s?|\bdès|\bab|\bdesde|a partir de|mindestens)\s*$`)
	upToWord   = pattern.MustCompile(`(?i)(?:up to|\bmax(?:imum|\.)?(?: of)?|jusqu['’](?:à|a)|bis zu|hasta|até)\s*$`)
	clause     = pattern.MustCompile(`(?i)[+;,(•|]|\bplus\b|\band\b|\bund\b|\bet\b|\by\b`)
	filler     = pattern.MustCompile(`(?i)[^\pL\d]+`)
)

const (
	near     = 60 // letters around an amount that say what it is
	heading  = 60
	fewWords = 2
	digits   = "0123456789"
	widest   = 10 // how many times more the end of a range can be than its start
)

// Find returns the amounts in a sentence that are the job's pay. The heading above
// it helps when the sentence is only an amount.
func Find(sentence, above string) []Range {
	if !strings.ContainsAny(sentence, digits) || !anyMoney.MatchString(sentence) {
		return nil
	}
	headed := len(above) < heading && payWord.MatchString(above) && !otherMoney.MatchString(above)
	var out []Range
	for _, f := range amounts(sentence) {
		if commission.MatchString(f.before) || otherMoney.MatchString(f.before) || otherMoney.MatchString(f.after) || f.Currency == "" {
			continue
		}
		if !headed && f.Per != Hour && !payWord.MatchString(sentence) && !f.alone(sentence) {
			continue
		}
		f.Quote = strings.TrimSpace(sentence)
		if !slices.Contains(out, f.Range) {
			out = append(out, f.Range)
		}
	}
	return out
}

// In is Find for words that an AI already read as pay, so they need no word for it.
func In(sentence string) []Range { return Find(sentence, "pay") }

// Read understands what a person types about themselves, such as "1500 euros a
// month". What they leave out stays empty.
func Read(text string) (Least, bool) {
	list := amounts(text)
	if len(list) == 0 {
		return Least{}, false
	}
	f := list[0]
	if f.Currency == dollar {
		f.Currency = "USD"
	}
	return Least{Amount: max(f.Min, f.Max), Currency: f.Currency, Per: f.Per}, max(f.Min, f.Max) > 0
}

type found struct {
	Range
	text, before, after string
}

func amounts(s string) []found {
	if !strings.ContainsAny(s, digits) {
		return nil
	}
	type span struct {
		at      []int
		doubled bool
	}
	doubles := map[int][]int{}
	for _, at := range double.FindAllStringSubmatchIndex(s, -1) {
		if least, most := ends(s, at); currencyOf(s, at, 1, 4, 5, 8) != "" && most <= widest*least {
			doubles[at[0]] = at
		}
	}
	var spans []span
	taken := 0
	for _, at := range single.FindAllStringSubmatchIndex(s, -1) {
		if at[0] < taken {
			continue
		}
		two, doubled := doubles[at[0]]
		if doubled {
			at = two
		}
		spans = append(spans, span{at, doubled})
		taken = at[1]
	}
	anywhere := sync.OnceValue(func() Per { return period(s) })
	var out []found
	end := 0
	for i, x := range spans {
		next := len(s)
		if i+1 < len(spans) {
			next = spans[i+1].at[0]
		}
		before, after := s[max(end, x.at[0]-near):x.at[0]], s[x.at[1]:next]
		end = x.at[1]
		if large.MatchString(after) {
			continue
		}
		f := found{text: s[x.at[0]:x.at[1]], before: before, after: untilClause(after)}
		f.fill(s, x.at, x.doubled)
		if f.Per == "" {
			f.Per = period(s[x.at[1]:next])
		}
		if f.Per == "" {
			f.Per = period(before)
		}
		if f.Per == "" {
			f.Per = anywhere()
		}
		switch around := before + " " + f.after; {
		case netWord.MatchString(around):
			f.Basis = AfterTax
		case targetWord.MatchString(around):
			f.Basis = Target
		}
		out = append(out, f)
	}
	return out
}

// ends reads both amounts of "$160k - 240k" and of "$390 - $400k".
func ends(s string, at []int) (least, most float64) {
	thousandsToo := group(s, at, 7) != ""
	least, most = value(group(s, at, 2), group(s, at, 3) != ""), value(group(s, at, 6), thousandsToo)
	if thousandsToo && least < 1000 {
		least *= 1000
	}
	return min(least, most), max(least, most)
}

func (f *found) fill(s string, at []int, doubled bool) {
	f.Min = value(group(s, at, 2), group(s, at, 3) != "")
	f.Currency = currencyOf(s, at, 1, 4)
	f.Max = f.Min
	if doubled {
		f.Min, f.Max = ends(s, at)
		f.Currency = currencyOf(s, at, 1, 4, 5, 8)
		return
	}
	switch {
	case group(s, at, 5) != "" || fromWord.MatchString(f.before):
		f.Max = 0
	case upToWord.MatchString(f.before):
		f.Min = 0
	}
}

func group(s string, at []int, n int) string {
	if 2*n+1 >= len(at) || at[2*n] < 0 {
		return ""
	}
	return s[at[2*n]:at[2*n+1]]
}

// currencyOf prefers a code to a sign, because "$100,000 CAD" isn't US dollars.
func currencyOf(s string, at []int, groups ...int) string {
	code := ""
	for _, g := range groups {
		switch w := group(s, at, g); {
		case w == "":
		case w == dollar:
			if code == "" {
				code = dollar
			}
		case w == "C$" || w == "c$":
			return "CAD"
		case strings.EqualFold(w, "US$"):
			return "USD"
		case strings.EqualFold(w, "AU$"):
			return "AUD"
		default:
			if named := Code(strings.TrimRight(w, " $")); named != "" && (code == "" || code == dollar) {
				code = named
			} else if signed := Code(w); signed != "" && (code == "" || code == dollar) {
				code = signed
			}
		}
	}
	return code
}

func untilClause(s string) string {
	if at := clause.FindStringIndex(s); at != nil {
		s = s[:at[0]]
	}
	return s[:min(len(s), near)]
}

func period(s string) Per {
	s = otherCount.ReplaceAllString(s, " ")
	first, per := len(s)+1, Per("")
	for _, p := range periods {
		if at := p.re.FindStringIndex(s); at != nil && at[0] < first {
			first, per = at[0], p.per
		}
	}
	return per
}

// alone reports whether a line holds little more than the amount, as in
// "$116,000 - $145,000 a year".
func (f *found) alone(sentence string) bool {
	rest := strings.Replace(sentence, f.text, " ", 1)
	for _, p := range periods {
		rest = p.re.ReplaceAllString(rest, " ")
	}
	return f.Per != "" && len(strings.Fields(filler.ReplaceAllString(rest, " "))) <= fewWords
}

var decimals = pattern.MustCompile(`[.,]\d{1,2}$`)

func value(s string, thousand bool) float64 {
	fraction := decimals.FindString(s)
	whole := strings.TrimSuffix(s, fraction)
	digits := strings.Map(func(r rune) rune {
		if r < '0' || r > '9' {
			return -1
		}
		return r
	}, whole)
	n, _ := strconv.ParseFloat(digits+strings.Replace(fraction, ",", ".", 1), 64)
	if thousand {
		n *= 1000
	}
	return n
}
