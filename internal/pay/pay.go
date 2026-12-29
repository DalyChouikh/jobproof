// Package pay reads amounts of pay from an ad and compares them with the least
// that the user accepts.
package pay

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"
)

type Per string

const (
	Hour  Per = "hour"
	Day   Per = "day"
	Week  Per = "week"
	Month Per = "month"
	Year  Per = "year"
)

const monthsPerYear = 12

// Basis says why an amount can't be compared with pay before tax.
type Basis string

const (
	AfterTax Basis = "after_tax"
	Target   Basis = "with_commission"
)

// Range has Min 0 for "up to", and Max 0 for "from". Per is empty when the ad
// names an amount without saying for how long.
type Range struct {
	Min      float64 `json:"min,omitempty"`
	Max      float64 `json:"max,omitempty"`
	Currency string  `json:"currency"`
	Per      Per     `json:"per,omitempty"`
	Basis    Basis   `json:"basis,omitempty"`
	Quote    string  `json:"quote,omitempty"`
}

// Field reads what a job site keeps as data, with words such as "per-year-salary",
// "1 YEAR" or "MONTH". It is empty without an amount and a known currency.
func Field(least, most float64, currency, interval string) []Range {
	r := Range{Min: least, Max: most, Currency: Code(currency)}
	if r.Currency == "" || least <= 0 && most <= 0 || most > 0 && most < least {
		return nil
	}
	words := strings.FieldsFunc(strings.ToLower(interval), func(c rune) bool { return c < 'a' || c > 'z' })
	if slices.Contains(words, "bi") || slices.Contains(words, "semi") || slices.Contains(words, "half") {
		return []Range{r}
	}
	for _, p := range []Per{Hour, Day, Week, Month, Year} {
		if slices.Contains(words, string(p)) {
			r.Per = p
		}
	}
	return []Range{r}
}

func (r Range) most() float64 {
	if r.Max == 0 {
		return math.Inf(1)
	}
	return r.Max
}

func (r Range) String() string {
	amount := ""
	switch {
	case r.Min == 0:
		amount = "up to " + Amount(r.Max, r.Currency)
	case r.Max == 0:
		amount = "from " + Amount(r.Min, r.Currency)
	case r.Min == r.Max:
		amount = Amount(r.Min, r.Currency)
	default:
		amount = Amount(r.Min, r.Currency) + " to " + Amount(r.Max, r.Currency)
	}
	if r.Per != "" {
		amount += r.Per.suffix()
	}
	switch r.Basis {
	case AfterTax:
		amount += " after tax"
	case Target:
		amount += " with commission"
	}
	return amount
}

func (p Per) suffix() string {
	if p == Hour {
		return " an hour"
	}
	return " a " + string(p)
}

// Least is the lowest pay before tax that the user accepts.
type Least struct {
	Amount   float64 `yaml:"amount" json:"amount"`
	Currency string  `yaml:"currency" json:"currency"`
	Per      Per     `yaml:"per" json:"per"`
}

func (l Least) String() string { return Amount(l.Amount, l.Currency) + l.Per.suffix() }

// Compare returns known false, with the reason, when only a guess could tell. It
// never converts currencies, and it never turns hours or days into months, because
// the ad rarely says how many there are.
func (l Least) Compare(r Range) (enough, known bool, why string) {
	perYear := r
	perYear.Per = Year // the longest time that pay is named for, so the worst case
	switch {
	case r.Per == "":
		if reaches, known, _ := l.Compare(perYear); known && reaches {
			return true, true, ""
		}
		return false, false, "the ad doesn't say if that is per month or per year"
	case r.Basis == AfterTax:
		return false, false, "that is after tax, and yours is before tax"
	case r.Basis == Target:
		return false, false, "that includes commission, which isn't certain"
	case r.Currency != l.Currency:
		return false, false, "your least is in " + l.Currency + ", and I don't convert currencies"
	}
	mine, theirs := l.Amount, r.most()
	switch {
	case r.Per == l.Per:
	case r.Per == Year && l.Per == Month:
		mine *= monthsPerYear
	case r.Per == Month && l.Per == Year:
		theirs *= monthsPerYear
	default:
		return false, false, "your least is per " + string(l.Per) + ", and the ad doesn't say how many hours or days there are"
	}
	return theirs >= mine, true, ""
}

type currency struct{ Code, Name, sign string }

// Currencies are offered in this order, after the ones of the user's own places.
var Currencies = []currency{
	{"EUR", "Euro", "€"}, {"USD", "US dollar", "$"}, {"GBP", "British pound", "£"}, {"CHF", "Swiss franc", ""},
	{"TND", "Tunisian dinar", ""}, {"MAD", "Moroccan dirham", ""}, {"DZD", "Algerian dinar", ""}, {"EGP", "Egyptian pound", ""},
	{"CAD", "Canadian dollar", "CA$"}, {"AUD", "Australian dollar", "A$"}, {"NZD", "New Zealand dollar", "NZ$"}, {"SGD", "Singapore dollar", "S$"}, {"HKD", "Hong Kong dollar", "HK$"},
	{"SEK", "Swedish krona", ""}, {"NOK", "Norwegian krone", ""}, {"DKK", "Danish krone", ""}, {"PLN", "Polish złoty", ""}, {"CZK", "Czech koruna", ""}, {"HUF", "Hungarian forint", ""}, {"RON", "Romanian leu", ""},
	{"TRY", "Turkish lira", "₺"}, {"AED", "UAE dirham", ""}, {"SAR", "Saudi riyal", ""}, {"QAR", "Qatari riyal", ""}, {"ILS", "Israeli shekel", "₪"},
	{"INR", "Indian rupee", "₹"}, {"JPY", "Japanese yen", "¥"}, {"CNY", "Chinese yuan", ""}, {"KRW", "South Korean won", "₩"}, {"BRL", "Brazilian real", "R$"}, {"MXN", "Mexican peso", ""}, {"ZAR", "South African rand", ""}, {"NGN", "Nigerian naira", "₦"}, {"KES", "Kenyan shilling", ""}, {"UAH", "Ukrainian hryvnia", "₴"},
}

// dollar is "$" in an ad that doesn't say whose dollar it is.
const dollar = "$"

var dollars = []string{"USD", "CAD", "AUD", "NZD", "SGD", "HKD"}

var usedIn = map[string]string{
	"TN": "TND", "MA": "MAD", "DZ": "DZD", "EG": "EGP", "US": "USD", "GB": "GBP", "CH": "CHF", "CA": "CAD", "AU": "AUD", "NZ": "NZD", "SG": "SGD", "HK": "HKD",
	"SE": "SEK", "NO": "NOK", "DK": "DKK", "PL": "PLN", "CZ": "CZK", "HU": "HUF", "RO": "RON", "TR": "TRY", "AE": "AED", "SA": "SAR", "QA": "QAR", "IL": "ILS",
	"IN": "INR", "JP": "JPY", "CN": "CNY", "KR": "KRW", "BR": "BRL", "MX": "MXN", "ZA": "ZAR", "NG": "NGN", "KE": "KES", "UA": "UAH",
	"EU": "EUR", "AT": "EUR", "BE": "EUR", "BG": "EUR", "HR": "EUR", "CY": "EUR", "EE": "EUR", "FI": "EUR", "FR": "EUR", "DE": "EUR", "GR": "EUR", "IE": "EUR", "IT": "EUR",
	"LV": "EUR", "LT": "EUR", "LU": "EUR", "MT": "EUR", "NL": "EUR", "PT": "EUR", "SK": "EUR", "SI": "EUR", "ES": "EUR",
}

// UsedIn returns "" for a country whose currency isn't in Currencies.
func UsedIn(country string) string { return usedIn[country] }

// Dollars settles whose dollar "$" is, when all of the ad's countries agree.
func (r Range) Dollars(countries []string) Range {
	if r.Currency != dollar {
		return r
	}
	whose := ""
	for _, c := range countries {
		code := usedIn[c]
		if !slices.Contains(dollars, code) {
			continue
		}
		if whose != "" && whose != code {
			return r
		}
		whose = code
	}
	r.Currency = cmp.Or(whose, dollar)
	return r
}

// Code understands a code, a sign or a name, such as "euros".
func Code(s string) string {
	s = strings.TrimSpace(s)
	if s == dollar {
		return "USD"
	}
	for _, c := range Currencies {
		if strings.EqualFold(s, c.Code) || c.sign != "" && s == c.sign || strings.EqualFold(s, c.Name) {
			return c.Code
		}
	}
	return words[strings.ToLower(s)]
}

var words = map[string]string{"euro": "EUR", "euros": "EUR", "dollar": "USD", "dollars": "USD", "pound": "GBP", "pounds": "GBP", "francs": "CHF", "dinar": "TND", "dinars": "TND", "dt": "TND", "dirham": "MAD", "dirhams": "MAD", "zł": "PLN", "zloty": "PLN"}

func Amount(n float64, code string) string {
	number := thousands(n)
	if code == dollar {
		return dollar + number
	}
	for _, c := range Currencies {
		if c.Code == code && c.sign != "" {
			return c.sign + number
		}
	}
	return number + " " + code
}

func thousands(n float64) string {
	whole := math.Floor(n)
	s := strconv.FormatFloat(whole, 'f', 0, 64)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	if cents := math.Round((n - whole) * 100); cents > 0 {
		s += "." + strconv.Itoa(100 + int(cents))[1:]
	}
	return s
}
