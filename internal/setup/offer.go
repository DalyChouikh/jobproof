package setup

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"time"

	"github.com/DalyChouikh/jobproof/internal/ask"
	"github.com/DalyChouikh/jobproof/internal/pay"
	"github.com/DalyChouikh/jobproof/internal/profile"
)

const anyPay = "any"

// The first five stand at their own number, because in the chat people type a
// number of days as often as the number of an option.
var officeDays = []ask.Option{
	{Value: "1", Label: "At most 1 day a week"}, {Value: "2", Label: "At most 2 days a week"}, {Value: "3", Label: "At most 3 days a week"}, {Value: "4", Label: "At most 4 days a week"},
	{Value: strconv.Itoa(profile.AnyOfficeDays), Label: "Any number, even all 5"}, {Value: "0", Label: "None, I only want remote work"},
}

var (
	noOffice   = regexp.MustCompile(`(?i)\b(remote|none|never|zero|0|from home|télétravail)\b`)
	fullOffice = regexp.MustCompile(`(?i)\b(any|all|every|whatever|don['’]?t (?:care|mind)|fine|full|always)\b`)
	someDays   = regexp.MustCompile(`\b[1-5]\b`)
	noLeast    = regexp.MustCompile(`(?i)^\s*(any\w*|none|no|nothing|whatever|0|(?:i )?don['’]?t (?:care|mind)|no (?:minimum|least|limit)|any pay.*)\s*[.!]?\s*$`)
)

func officeFromWords(s string) []string {
	switch days := someDays.FindString(s); {
	case days != "":
		return []string{days}
	case noOffice.MatchString(s):
		return []string{"0"}
	case fullOffice.MatchString(s):
		return []string{strconv.Itoa(profile.AnyOfficeDays)}
	}
	return nil
}

type leastPay struct {
	Least    float64 `json:"least"`
	Currency string  `json:"currency"`
	Per      pay.Per `json:"per"`
}

func (a *leastPay) read(text string, _ time.Time) error {
	if noLeast.MatchString(text) {
		return nil
	}
	l, ok := pay.Read(text)
	if !ok {
		return errors.New("I didn't find an amount. Try: 1500 euros a month, or: any")
	}
	a.Least, a.Currency, a.Per = l.Amount, l.Currency, l.Per
	return nil
}

func (a *leastPay) check() error {
	if a.Least == 0 {
		*a = leastPay{}
		return nil
	}
	if a.Least < 0 {
		return errors.New("the least pay can't be below zero")
	}
	code := pay.Code(a.Currency)
	switch {
	case a.Currency == "":
		return errors.New("say the currency too, for example 1500 euros a month")
	case code == "":
		return fmt.Errorf("I don't know the currency %q. Use its code, such as EUR", a.Currency)
	}
	a.Currency = code
	switch a.Per {
	case pay.Hour, pay.Day, pay.Month, pay.Year:
		return nil
	}
	return errors.New("say if that is per month, per year, per day or per hour")
}

func (a *leastPay) least() *pay.Least {
	if a.Least == 0 {
		return nil
	}
	return &pay.Least{Amount: a.Least, Currency: a.Currency, Per: a.Per}
}

func (a *leastPay) sentence() string {
	if l := a.least(); l != nil {
		return "You want at least " + l.String() + ", before tax."
	}
	return "Any pay is fine."
}

func (a *leastPay) save(p *profile.Profile) { p.Pay = a.least() }

// currencies start with those of the user's own places.
func currencies(p *profile.Profile) []ask.Option {
	var first, rest []ask.Option
	mine := map[string]bool{}
	for _, c := range append(append([]string{}, p.Places...), p.Country) {
		mine[pay.UsedIn(c)] = true
	}
	for _, c := range pay.Currencies {
		o := ask.Option{Value: c.Code, Label: c.Name + " (" + c.Code + ")"}
		if mine[c.Code] {
			first = append(first, o)
		} else {
			rest = append(rest, o)
		}
	}
	return append(first, rest...)
}

func payPlan(p *profile.Profile) plan {
	var saved pay.Least
	per, amount := []string(nil), []string(nil)
	if p.Pay != nil {
		saved = *p.Pay
		per, amount = []string{string(saved.Per)}, []string{strconv.FormatFloat(saved.Amount, 'f', -1, 64)}
	}
	return plan{
		field: func(got [][]string) *ask.Field {
			switch {
			case len(got) == 0:
				return &ask.Field{
					Ask: "Is there a least pay that you would accept?", Hint: "I show what each ad pays, and warn you when it's less. It never changes the verdict.", Picked: per,
					Options: []ask.Option{{Value: anyPay, Label: "No, any pay is fine"}, {Value: string(pay.Month), Label: "Yes, an amount per month"}, {Value: string(pay.Year), Label: "Yes, an amount per year"}, {Value: string(pay.Day), Label: "Yes, an amount per day"}, {Value: string(pay.Hour), Label: "Yes, an amount per hour"}},
				}
			case got[0][0] == anyPay:
				return nil
			case len(got) == 1:
				return &ask.Field{Ask: "In which currency?", Options: currencies(p), Picked: filled(saved.Currency), Alias: pay.Code}
			case len(got) == 2:
				return &ask.Field{Ask: "How much per " + got[0][0] + ", before tax?", Example: "1500", Picked: amount}
			}
			return nil
		},
		answer: func(got [][]string) answer {
			if got[0][0] == anyPay {
				return &leastPay{}
			}
			l, ok := pay.Read(got[2][0])
			if !ok {
				return &badAnswer{errors.New("type the amount as a number, for example 1500")}
			}
			return &leastPay{l.Amount, got[1][0], pay.Per(got[0][0])}
		},
	}
}

// badAnswer is typed text that has no value to keep.
type badAnswer struct{ error }

func (a *badAnswer) read(string, time.Time) error { return a.error }
func (a *badAnswer) check() error                 { return a.error }
func (a *badAnswer) sentence() string             { return "" }
func (a *badAnswer) save(*profile.Profile)        {}
