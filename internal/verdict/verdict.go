// Package verdict decides whether the user can apply, in plain code, so the same
// posting and the same profile always give the same answer.
package verdict

import (
	"cmp"
	"fmt"
	"strings"
	"time"

	"github.com/DalyChouikh/jobproof/internal/facts"
	"github.com/DalyChouikh/jobproof/internal/place"
	"github.com/DalyChouikh/jobproof/internal/posting"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/quote"
	"github.com/DalyChouikh/jobproof/internal/reading"
	"github.com/DalyChouikh/jobproof/internal/terms"
	"github.com/DalyChouikh/jobproof/internal/when"
)

type Level string

const (
	Can  Level = "can_apply"
	Ask  Level = "ask_first"
	Cant Level = "cant_apply"
)

func (l Level) Label() string {
	return map[Level]string{Can: "Can apply", Ask: "Ask first", Cant: "Can't apply"}[l]
}

func (l Level) bad() int { return map[Level]int{Can: 0, Ask: 1, Cant: 2}[l] }

type Row struct {
	Check string `json:"check"`
	Level Level  `json:"level"`
	Why   string `json:"why"`
	Quote string `json:"quote,omitempty"`
}

type Note struct {
	Missing  string `json:"missing"`
	Question string `json:"question"`
}

type Result struct {
	Verdict  Level    `json:"verdict"`
	Quick    bool     `json:"quick"` // made without AI
	Rows     []Row    `json:"rows"`
	Pay      *Pay     `json:"pay,omitempty"`
	Notes    []Note   `json:"notes,omitempty"`
	Warnings []string `json:"warnings,omitempty"`
	// Catch is the first thing about the job that the user said they don't want.
	Catch string `json:"-"`
	// GoodToKnow never changes the verdict or the score.
	GoodToKnow []facts.Extra     `json:"good_to_know,omitempty"`
	Dropped    []reading.Dropped `json:"dropped,omitempty"`
}

func (r *Result) row(check string, l Level, quote, why string, a ...any) {
	r.Rows = append(r.Rows, Row{check, l, fmt.Sprintf(why, a...), strings.TrimSpace(quote)})
}

func (r *Result) note(missing, question string) { r.Notes = append(r.Notes, Note{missing, question}) }

func (r *Result) unwanted(what, proof string) {
	r.Warnings = append(r.Warnings, what+proof)
	r.Catch = cmp.Or(r.Catch, what)
}

// Decide makes a quick check when ai is nil.
func Decide(p *posting.Posting, f facts.Facts, ai *reading.Reading, dropped []reading.Dropped, u *profile.Profile, now time.Time) Result {
	r := Result{Quick: ai == nil, Dropped: dropped}
	r.open(p)
	if p.Status == posting.Closed {
		r.finish()
		return r
	}
	r.GoodToKnow = f.GoodToKnow
	intern := u.Looking == profile.Internship
	if strings.TrimSpace(p.Text) != "" {
		r.kind(p, f, u)
		r.experience(f, u, now)
		r.degree(f, u)
		r.graduation(f, u)
		if intern {
			r.enrolment(p, f, ai, u)
		}
		r.permit(p, f, ai, u)
		r.languages(p, f, ai, u)
		r.start(f, ai, u)
		if intern {
			r.length(f, ai, u)
		}
		r.office(f, u)
		r.pay(p, f, u)
	}
	if strings.TrimSpace(p.Text) == "" {
		r.row("Text", Ask, "", "I have no text of this job, so I couldn't check anything in it")
	}
	r.warn(p, f, ai, u, now)
	r.finish()
	if r.Verdict == Cant {
		r.Notes, r.GoodToKnow = nil, nil
	}
	return r
}

func (r *Result) finish() {
	r.Verdict = Can
	for _, x := range r.Rows {
		if x.Level.bad() > r.Verdict.bad() {
			r.Verdict = x.Level
		}
	}
}

func (r *Result) open(p *posting.Posting) {
	switch p.Status {
	case posting.Open:
		proof := p.StatusProof
		if proof == "" {
			proof = "it takes applications"
		}
		r.row("Open", Can, "", "%s", strings.ToUpper(proof[:1])+proof[1:])
	case posting.Closed:
		r.row("Open", Cant, "", "Closed: %s", p.StatusProof)
	default:
		r.row("Open", Ask, "", "I can't tell if it's still open: %s", p.StatusProof)
	}
}

func (r *Result) enrolment(p *posting.Posting, f facts.Facts, ai *reading.Reading, u *profile.Profile) {
	home := ""
	if u.Study != nil {
		home = u.Study.Country
	}
	abroad := home != "" && len(p.Countries) > 0 && !place.Covers(p.Countries, home)
	fits := func(places []string) bool { return home != "" && place.Covers(places, home) }

	if f.OneSchool != "" && (u.Study == nil || !strings.Contains(u.Study.School, f.OneSchool)) {
		r.row("Studies", Ask, p.Title, "It seems to be only for students of %s", f.OneSchool)
		return
	}
	if ai != nil {
		e := ai.Enrolment
		switch {
		case e != nil && e.Need == "specific_place" && home == "":
			r.row("Studies", Ask, e.Quote, "It wants students of a school in %s; your profile doesn't say where you study", place.Names(e.Places))
			return
		case e != nil && e.Need == "specific_place" && !fits(e.Places):
			r.row("Studies", Cant, e.Quote, "It wants students of a school in %s; yours is in %s", place.Names(e.Places), place.Name(home))
			return
		case f.WorkingStudent && abroad:
			r.row("Studies", Ask, "", "It's a working-student job, and you study in another country")
			r.note("students from abroad", "Do you accept a student enrolled in "+place.Name(home)+" for this working-student job?")
			return
		case e != nil && e.Need != "specific_place":
			r.row("Studies", Can, e.Quote, "Your studies fit")
			return
		case e != nil:
			r.row("Studies", Can, e.Quote, "Your school is in the right place")
			return
		}
		// The AI said nothing. Was there a sentence about a place that it missed?
		for _, s := range f.Enrolment {
			if pl := facts.SchoolPlace(s); len(pl) > 0 && !fits(pl) {
				r.row("Studies", Ask, s, "The AI didn't mention this sentence about where you must study")
				return
			}
		}
	} else {
		for _, s := range f.Enrolment {
			if pl := facts.SchoolPlace(s); len(pl) > 0 && !fits(pl) {
				r.row("Studies", Ask, s, "It seems to want students of a school in %s; yours is in %s", place.Names(pl), place.Name(home))
				return
			}
		}
		if f.WorkingStudent && abroad {
			r.row("Studies", Ask, "", "It's a working-student job, and you study in another country")
			r.note("students from abroad", "Do you accept a student enrolled in "+place.Name(home)+" for this working-student job?")
			return
		}
	}
	switch {
	case f.MandatoryQuote != "":
		r.row("Studies", Can, f.MandatoryQuote, "It accepts internships that are part of a degree")
	case len(f.Enrolment) > 0:
		r.row("Studies", Can, f.Enrolment[0], "It wants a student, with no place given")
	case u.Mandatory == "yes":
		r.note("mandatory internships", "My degree requires this internship. Can you sign my school's internship agreement?")
	}
}

func askFromHome(u *profile.Profile) string {
	return "I live in " + place.Name(u.Country) + ". Can I do this job from there?"
}

func (r *Result) permit(p *posting.Posting, f facts.Facts, ai *reading.Reading, u *profile.Profile) {
	const check = "Right to work"
	for _, c := range p.Countries {
		if place.Covers(u.WorkIn, c) {
			r.row(check, Can, "", "You can already work in %s", place.Name(c))
			return
		}
	}
	ask := func() {
		where := "there"
		if len(p.Countries) > 0 {
			where = "in " + place.Names(p.Countries[:1])
		}
		r.note("work permit", "I live in "+place.Name(u.Country)+" and need a permit to work "+where+". Do you hire people in this situation?")
	}
	if ai != nil && ai.RightToWork != nil {
		q := ai.RightToWork.Quote
		switch ai.RightToWork.Need {
		case "company_helps":
			r.row(check, Can, q, "The company helps people who come from abroad")
		case "anywhere_remote":
			r.row(check, Can, q, "You can work from your own country")
		case "must_have_already":
			r.row(check, Cant, q, "It wants people who may already work or live there")
		default:
			r.row(check, Ask, q, "It mentions a permit, but not whether they help you get one")
			ask()
		}
		return
	}
	if f.VisaHelp != "" {
		r.row(check, Can, f.VisaHelp, "The company helps people who come from abroad")
		return
	}
	if len(f.Permit) > 0 {
		why := "Read this sentence about permits or living there"
		if ai != nil {
			why = "The AI didn't mention this sentence about permits or living there"
		}
		r.row(check, Ask, f.Permit[0], "%s", why)
		ask()
		return
	}
	if region := place.OutOfReach(p.Location, append([]string{u.Country}, u.WorkIn...)); region != "" {
		r.row(check, Ask, "", "The job is listed for %s, and you live in %s", region, place.Name(u.Country))
		r.note("working from abroad", askFromHome(u))
		return
	}
	if p.OnlyFrom && len(p.Countries) > 0 {
		r.row(check, Ask, "", "%s lists it only for people in %s", p.Source, place.Names(p.Countries))
		r.note("working from abroad", askFromHome(u))
		return
	}
	if len(p.Countries) > 0 || !p.Remote {
		ask()
	}
}

// what a level word asks for. "Fluent" in a job ad is looser than C1, so B2 passes.
func needed(level string, exact bool) int {
	n := terms.Rank(level)
	if n == 0 {
		return terms.Rank("B2")
	}
	if !exact && n == terms.Rank("C1") {
		return terms.Rank("B2")
	}
	return n
}

func (r *Result) languages(p *posting.Posting, f facts.Facts, ai *reading.Reading, u *profile.Profile) {
	have, listed := map[string]int{}, map[string]bool{}
	for _, l := range u.Languages {
		have[l.Name], listed[l.Name] = terms.Rank(l.Level), true
	}
	var list []facts.Language
	if ai == nil {
		list = f.Languages
	} else {
		named := map[string]bool{}
		for _, l := range ai.Languages {
			_, exact := terms.Level(l.Quote)
			list = append(list, facts.Language{Name: l.Name, Level: l.Level, Exact: exact, Need: l.Need, Quote: l.Quote})
			named[l.Name] = true
		}
		// A language the rules saw and the AI didn't mention needs a look, but only
		// if the user doesn't speak it well enough anyway.
		for _, l := range f.Languages {
			if !named[l.Name] && l.Need != facts.Plus && l.Need != facts.NotRequired && have[l.Name] < needed(l.Level, l.Exact) {
				r.row("Language", Ask, l.Quote, "The AI didn't mention this sentence about %s", l.Name)
			}
		}
	}
	var one []facts.Language
	bestGap := 99
	stated := false
	for _, l := range list {
		gap := max(0, needed(l.Level, l.Exact)-have[l.Name])
		if have[l.Name] == 0 {
			gap = 9
		}
		if l.Need != facts.Plus && l.Need != facts.NotRequired {
			stated = true
		}
		switch l.Need {
		case facts.OneOf:
			one = append(one, l)
			bestGap = min(bestGap, gap)
		case facts.Unclear:
			if gap > 0 {
				r.row("Language", Ask, l.Quote, "It isn't clear if %s is required or only useful", l.Name)
				r.note(l.Name, "Is "+l.Name+" required for this job, or only useful?")
			}
		case facts.Required:
			switch {
			case listed[l.Name] && have[l.Name] == 0:
				r.row("Language", Ask, l.Quote, "It requires %s; your profile doesn't say how well you speak it", l.Name)
			case l.Name == terms.English && !listed[l.Name]:
				// Whoever uses this app reads English, so the profile is more likely incomplete.
				r.row("Language", Ask, l.Quote, "It requires English, which isn't in your profile. If you speak it, add it there")
			default:
				r.language(l, gap, have[l.Name], ai == nil)
			}
		}
	}
	if len(one) > 0 {
		var names []string
		for _, l := range one {
			names = append(names, l.Name)
		}
		if bestGap == 0 {
			r.row("Language", Can, one[0].Quote, "%s is enough, and you have one of them", place.Join(names, "or"))
		} else {
			r.row("Language", Ask, one[0].Quote, "It wants %s; your level may be too low", place.Join(names, "or"))
		}
	}
	mentioned := false
	for _, l := range list {
		mentioned = mentioned || l.Name == f.WrittenIn
	}
	switch {
	case !mentioned && f.WrittenIn != "" && f.WrittenIn != "English" && have[f.WrittenIn] < terms.Rank("B2") && len(p.Text) > 300:
		r.row("Language", Ask, "", "The job is written in %s and doesn't say how well you must speak it", f.WrittenIn)
		r.note("working language", "Which language does the team work in? Is English enough?")
	case !stated && len(list) == 0:
		r.note("working language", "Which language does the team work in?")
	}
}

var levelNames = []string{"unknown", "A1", "A2", "B1", "B2", "C1", "C2", "native"}

func (r *Result) language(l facts.Language, gap, have int, quick bool) {
	level := "" // a level that comes from a word like "fluent" isn't shown as C1
	if l.Exact && l.Level != "" {
		level = " " + l.Level
	}
	switch {
	case gap == 0:
		r.row("Language", Can, l.Quote, "It asks for %s%s; yours is %s", l.Name, level, levelNames[have])
	case quick:
		r.row("Language", Ask, l.Quote, "It seems to require %s%s", l.Name, level)
	case gap == 1:
		r.row("Language", Ask, l.Quote, "It asks for %s%s; yours is %s, one level below", l.Name, level, levelNames[have])
	case have == 0:
		r.row("Language", Cant, l.Quote, "It requires %s, which isn't in your profile", l.Name)
	default:
		r.row("Language", Cant, l.Quote, "It requires %s%s; yours is %s", l.Name, level, levelNames[have])
	}
}

// outside counts the months between the job's start, moved by shift months, and the user's.
func outside(s *facts.Start, mine profile.Start, shift int) int {
	const always = 1 << 20
	from, to := s.From.Index()+shift, s.To.Index()+shift
	switch {
	case s.Onwards:
		to = always
	case s.To == "":
		to = from
	}
	latest := mine.To.Index()
	if mine.To == "" {
		latest = always
	}
	return max(0, from-latest, mine.From.Index()-to)
}

func (r *Result) start(f facts.Facts, ai *reading.Reading, u *profile.Profile) {
	if u.Start.From == "" {
		return
	}
	s := f.Start
	if ai != nil && ai.Start != nil {
		a := ai.Start
		x := &facts.Start{From: a.From, To: a.To, Onwards: a.Onwards, Flexible: a.Flexible, Soon: a.Soon, Quote: a.Quote}
		x.NoYear = s != nil && s.NoYear && s.From == x.From
		if s != nil && s.From != "" && x.From != "" && s.From != x.From && !s.Flexible && !x.Flexible {
			r.row("Start", Ask, x.Quote, "The AI read %s, the fixed rules read %s", x.From, s.From)
			return
		}
		s = x
	}
	switch {
	case s == nil:
		r.note("start", "I can start any time from "+when.Range(u.Start.From, u.Start.To)+". Does that work for you?")
		return
	case s.Flexible:
		r.row("Start", Can, s.Quote, "The start is flexible")
		return
	case s.From == "":
		r.row("Start", Ask, s.Quote, "It wants you as soon as possible; you can start from %s", u.Start.From)
		r.note("start", "I can start in "+u.Start.From.String()+". Is that too late?")
		return
	}
	away := outside(s, u.Start, 0)
	when_ := when.Range(s.From, s.To)
	if s.Onwards {
		when_ = when_ + " or later"
	}
	switch {
	case away == 0:
		r.row("Start", Can, s.Quote, "It starts in %s", when_)
	case away <= u.Rules.MonthsMargin:
		r.row("Start", Ask, s.Quote, "It starts in %s, just outside your months", when_)
		r.note("start", "Is the start in "+s.From.String()+" fixed, or can I start in "+u.Start.From.String()+"?")
	case s.NoYear && outside(s, u.Start, -12) <= u.Rules.MonthsMargin:
		r.row("Start", Ask, s.Quote, "It names a month without the year: %s fits, %s doesn't", s.From.Add(-12), s.From)
		r.note("start", "Is the start in "+s.From.Add(-12).String()+" or in "+s.From.String()+"?")
	default:
		r.row("Start", Cant, s.Quote, "It starts in %s; you can start from %s", when_, when.Range(u.Start.From, u.Start.To))
	}
}

func (r *Result) length(f facts.Facts, ai *reading.Reading, u *profile.Profile) {
	if u.Length.Min == 0 {
		return
	}
	l := f.Length
	if ai != nil && ai.Length != nil {
		x := &facts.Length{Min: ai.Length.Min, Max: ai.Length.Max, Quote: ai.Length.Quote}
		if l != nil && (l.Min != x.Min || l.Max != x.Max) && !overlap(l.Min, l.Max, x.Min, x.Max) {
			r.row("Length", Ask, x.Quote, "The AI read %s, the fixed rules read %s", span(x.Min, x.Max), span(l.Min, l.Max))
			return
		}
		l = x
	}
	if l == nil {
		r.note("length", fmt.Sprintf("Can the internship last %s?", span(u.Length.Min, u.Length.Max)))
		return
	}
	hi := l.Max
	if hi == 0 {
		hi = 99
	}
	longest := u.Length.Max
	if longest == 0 {
		longest = 99
	}
	away := 0
	if l.Min > longest {
		away = l.Min - longest
	} else if hi < u.Length.Min {
		away = u.Length.Min - hi
	}
	switch {
	case away == 0:
		r.row("Length", Can, l.Quote, "It lasts %s", span(l.Min, l.Max))
	case away <= u.Rules.MonthsMargin:
		r.row("Length", Ask, l.Quote, "It lasts %s; you need %s", span(l.Min, l.Max), span(u.Length.Min, u.Length.Max))
		r.note("length", fmt.Sprintf("Can the internship last %d months?", u.Length.Min))
	default:
		r.row("Length", Cant, l.Quote, "It lasts %s; you need %s", span(l.Min, l.Max), span(u.Length.Min, u.Length.Max))
	}
}

func overlap(a, b, c, d int) bool {
	if b == 0 {
		b = 99
	}
	if d == 0 {
		d = 99
	}
	return a <= d && c <= b
}

func span(lo, hi int) string {
	switch {
	case hi == 0:
		return fmt.Sprintf("%d months or longer", lo)
	case lo == hi:
		return fmt.Sprintf("%d months", lo)
	case lo <= 1:
		return fmt.Sprintf("up to %d months", hi)
	}
	return fmt.Sprintf("%d to %d months", lo, hi)
}

func (r *Result) warn(p *posting.Posting, f facts.Facts, ai *reading.Reading, u *profile.Profile, now time.Time) {
	unpaid := f.UnpaidQuote
	if ai != nil && ai.Unpaid != nil {
		unpaid = ai.Unpaid.Quote
	}
	if proof := fmt.Sprintf(": %q", unpaid); unpaid != "" && u.Rules.NeverUnpaid {
		r.unwanted("It's unpaid, and you don't want unpaid jobs", proof)
	} else if unpaid != "" {
		r.Warnings = append(r.Warnings, "It's unpaid"+proof)
	}
	for _, w := range u.Rules.Never {
		if quote.Names(p.Company+"\n"+p.Title+"\n"+p.Text, w) {
			r.unwanted(fmt.Sprintf("It mentions %q, which you don't want", w), "")
		}
	}
	for _, area := range u.Rules.NeverAreas {
		if terms.About(p.OwnTitle(), area) {
			r.unwanted(fmt.Sprintf("Its title names %s, which you don't want", terms.AreaLabel(area)), "")
		}
	}
	for _, o := range f.OrdersToAI {
		r.Warnings = append(r.Warnings, fmt.Sprintf("The posting tries to give orders to an AI; I ignored them: %q", o))
	}
	if p.PostedOn != "" {
		if d, err := time.Parse(time.DateOnly, p.PostedOn); err == nil {
			if days := int(now.Sub(d).Hours() / 24); days > u.Rules.HideAfterDays && p.Status != posting.Open {
				r.Warnings = append(r.Warnings, fmt.Sprintf("It was posted %d days ago and nobody confirms that it's still open", days))
			}
		}
	}
}
