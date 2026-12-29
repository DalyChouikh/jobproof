package verdict

import (
	"fmt"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/facts"
	"github.com/DalyChouikh/jobproof/internal/pay"
	"github.com/DalyChouikh/jobproof/internal/posting"
	"github.com/DalyChouikh/jobproof/internal/profile"
)

const (
	officeCheck = "Office"
	mostAmounts = 3
	askRemote   = "Can I do this job fully remote?"
)

// Pay is what the ad says about money. It never changes the verdict, because it is
// the user's wish and not something that the job asks of them.
type Pay struct {
	Says   string `json:"says"`
	Enough *bool  `json:"enough,omitempty"` // nil when the user set no least pay, or when only a guess could tell
	Why    string `json:"why,omitempty"`
	Quote  string `json:"quote,omitempty"` // empty when it comes from the job page's own field
}

func (p Pay) String() string {
	if p.Why == "" {
		return p.Says
	}
	return p.Says + "; " + p.Why
}

func (r *Result) office(f facts.Facts, u *profile.Profile) {
	most, known := u.OfficeDays()
	if !known {
		return
	}
	yours := fmt.Sprintf("you said at most %d", most)
	question := fmt.Sprintf("Would %s a week in the office be possible?", dayCount(most))
	switch most {
	case 0:
		yours, question = "you want only remote work", askRemote
	case profile.AnyOfficeDays:
		yours = "any number is fine for you"
	}
	o := f.Office
	switch {
	case o == nil && most == 0:
		r.note("remote work", askRemote)
	case o == nil:
	case o.Place == posting.Remote:
		r.row(officeCheck, Can, o.Quote, "You can do it from home")
	case o.Days > most:
		r.row(officeCheck, Ask, o.Quote, "It wants %s a week in the office; %s", dayCount(o.Days), yours)
		r.note("office days", question)
	case o.Days > 0:
		r.row(officeCheck, Can, o.Quote, "It wants %s a week in the office; %s", dayCount(o.Days), yours)
	case most == profile.AnyOfficeDays:
		r.row(officeCheck, Can, o.Quote, "%s; any number of days is fine for you", onSite(o))
	case most == 0 || o.Place == posting.OnSite:
		r.row(officeCheck, Ask, o.Quote, "%s; %s", onSite(o), yours)
		r.note("office days", question)
	default:
		r.note("office days", "How many days a week do you want people in the office?")
	}
}

func onSite(o *facts.Office) string {
	if o.Place == posting.OnSite {
		return "It's on site, and the number of days isn't given"
	}
	return "Some of the work is in the office, and the number of days isn't given"
}

func dayCount(n int) string {
	if n == 1 {
		return "1 day"
	}
	return fmt.Sprintf("%d days", n)
}

func (r *Result) pay(p *posting.Posting, f facts.Facts, u *profile.Profile) {
	if len(f.Pay) == 0 {
		if u.Pay != nil && f.UnpaidQuote == "" {
			r.note("pay", "What does this job pay?")
		}
		return
	}
	var says []string
	amounts := make([]pay.Range, len(f.Pay))
	for i, x := range f.Pay {
		amounts[i] = x.Dollars(p.Countries)
		if i < mostAmounts {
			says = append(says, amounts[i].String())
		}
	}
	r.Pay = &Pay{Says: strings.Join(says, ", or "), Quote: f.Pay[0].Quote}
	if u.Pay == nil {
		return
	}
	enough, unsure := false, ""
	for _, x := range amounts {
		reaches, known, why := u.Pay.Compare(x)
		if !known && unsure == "" {
			unsure = why
		}
		enough = enough || reaches
	}
	switch {
	case enough:
		r.Pay.Why = "you want at least " + u.Pay.String()
	case unsure != "":
		r.Pay.Why = "I can't compare it: " + unsure
		return
	default:
		r.Pay.Why = "you want at least " + u.Pay.String()
		r.Warnings = append(r.Warnings, "It pays less than the least you want.")
	}
	r.Pay.Enough = &enough
}
