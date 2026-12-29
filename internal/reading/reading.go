// Package reading keeps only what an AI can prove about a posting: every claim
// needs a quote that is in the text and holds the evidence.
package reading

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/DalyChouikh/jobproof/internal/facts"
	"github.com/DalyChouikh/jobproof/internal/pay"
	"github.com/DalyChouikh/jobproof/internal/place"
	"github.com/DalyChouikh/jobproof/internal/posting"
	"github.com/DalyChouikh/jobproof/internal/quote"
	"github.com/DalyChouikh/jobproof/internal/terms"
	"github.com/DalyChouikh/jobproof/internal/when"
)

// Reading is what the AI fills in. Every part is optional: leaving one out means
// "the posting doesn't say".
type Reading struct {
	Languages   []Language  `json:"languages,omitempty"`
	Enrolment   *Enrolment  `json:"enrolment,omitempty"`
	RightToWork *Permit     `json:"right_to_work,omitempty"`
	Start       *Start      `json:"start,omitempty"`
	Length      *Length     `json:"length,omitempty"`
	Unpaid      *Claim      `json:"unpaid,omitempty"`
	Kind        *Kind       `json:"kind,omitempty"`
	Experience  *Experience `json:"experience,omitempty"`
	Degree      *Degree     `json:"degree,omitempty"`
	Skills      []Skill     `json:"skills,omitempty"`
	Area        *Area       `json:"area,omitempty"`
	Pay         *Claim      `json:"pay,omitempty"` // code reads the amounts from the quote
	Office      *Office     `json:"office,omitempty"`
}

type Claim struct {
	Quote string `json:"quote"`
}

// Language: need is required, plus, one_of, not_required or unclear.
type Language struct {
	Name  string     `json:"name"`
	Level string     `json:"level,omitempty"`
	Need  facts.Need `json:"need"`
	Quote string     `json:"quote"`
}

// Enrolment: need is any_school, specific_place, not_needed.
type Enrolment struct {
	Need    string   `json:"need"`
	Places  []string `json:"places,omitempty"`
	Accepts string   `json:"accepts,omitempty"`
	Quote   string   `json:"quote"`
}

// Permit: need is company_helps, must_have_already, permit_mentioned or
// anywhere_remote.
type Permit struct {
	Need  string `json:"need"`
	Quote string `json:"quote"`
}

type Start struct {
	From     when.Month `json:"from,omitempty"`
	To       when.Month `json:"to,omitempty"`
	Onwards  bool       `json:"onwards,omitempty"`
	Flexible bool       `json:"flexible,omitempty"`
	Soon     bool       `json:"soon,omitempty"`
	Quote    string     `json:"quote"`
}

// Length is in months; max 0 means "or longer".
type Length struct {
	Min   int    `json:"min"`
	Max   int    `json:"max"`
	Quote string `json:"quote"`
}

type Kind struct {
	Is    facts.Kind `json:"is"`
	Quote string     `json:"quote"`
}

type Experience struct {
	Years int    `json:"years"`
	Quote string `json:"quote"`
}

type Degree struct {
	Lowest       string `json:"lowest"`
	OrExperience bool   `json:"or_experience,omitempty"`
	Quote        string `json:"quote"`
}

// Skill: need is required, plus or not_asked, for a skill that the ad only mentions.
type Skill struct {
	AnyOf []string `json:"any_of"`
	Need  string   `json:"need"`
	Quote string   `json:"quote"`
}

type Area struct {
	Is    string `json:"is"`
	Quote string `json:"quote"`
}

// Office has Days 0 when the posting gives no number.
type Office struct {
	Place posting.Workplace `json:"place"`
	Days  int               `json:"days,omitempty"`
	Quote string            `json:"quote"`
}

// UnmarshalJSON also reads the older form, a bare word, which proves nothing.
func (a *Area) UnmarshalJSON(b []byte) error {
	type plain Area
	if json.Unmarshal(b, &a.Is) == nil {
		return nil
	}
	return json.Unmarshal(b, (*plain)(a))
}

const (
	notAsked = "not_asked"
	workWeek = 5
)

const Form = `{
  "languages": [{"name": "German", "level": "B1", "need": "required | plus | one_of | not_required | unclear", "quote": "exact words"}],
  "enrolment": {"need": "any_school | specific_place | not_needed", "places": ["Germany"], "quote": "exact words"},
  "right_to_work": {"need": "company_helps | must_have_already | permit_mentioned | anywhere_remote", "quote": "exact words"},
  "start": {"from": "2027-02", "to": "2027-04", "onwards": false, "flexible": false, "soon": false, "quote": "exact words"},
  "length": {"min": 4, "max": 6, "quote": "exact words"},
  "unpaid": {"quote": "exact words"},
  "kind": {"is": "internship | permanent | freelance", "quote": "exact words"},
  "experience": {"years": 2, "quote": "exact words"},
  "degree": {"lowest": "vocational | bachelor | master | phd", "or_experience": false, "quote": "exact words"},
  "skills": [{"any_of": ["AWS", "Google Cloud"], "need": "required | plus | not_asked", "quote": "exact words"}],
  "area": {"is": "backend | frontend | fullstack | ai | data | cloud | mobile | security", "quote": "exact words"},
  "pay": {"quote": "exact words"},
  "office": {"place": "remote | hybrid | onsite", "days": 3, "quote": "exact words"}
}`

type Dropped struct {
	What  string `json:"what"`
	Why   string `json:"why"`
	Quote string `json:"quote,omitempty"`
}

// Parse reads the AI's JSON, with or without a Markdown fence around it.
func Parse(b []byte) (*Reading, error) {
	b = bytes.TrimSpace(b)
	if i := bytes.IndexByte(b, '{'); i > 0 {
		b = b[i:]
	}
	if i := bytes.LastIndexByte(b, '}'); i >= 0 {
		b = b[:i+1]
	}
	var r Reading
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, fmt.Errorf("the reading isn't valid JSON for this form: %w", err)
	}
	// Anything outside the form has no effect, a verdict included. An answer with
	// nothing from the form is a mistake, not an empty reading.
	var got, form map[string]json.RawMessage
	_ = json.Unmarshal(b, &got)
	_ = json.Unmarshal([]byte(Form), &form)
	for k := range got {
		if _, ok := form[k]; ok {
			return &r, nil
		}
	}
	return nil, errors.New("this reading has none of the form's parts; run check again to see the form")
}

// Check removes every claim that the posting doesn't prove.
func Check(r *Reading, text string, written time.Time) []Dropped {
	var out []Dropped
	page := quote.Plain(text)
	fewest := 2
	ok := func(what, words, wants string, evidence func(string) bool) bool {
		switch q := quote.Plain(words); {
		case q == "":
			out = append(out, Dropped{what, "no quote", ""})
		case len(strings.Fields(q)) < fewest:
			out = append(out, Dropped{what, "the quote is too short to prove it", words})
		case !strings.Contains(page, q):
			out = append(out, Dropped{what, "the quote isn't in the posting", words})
		case !evidence(words):
			out = append(out, Dropped{what, "the quote doesn't mention " + wants, words})
		default:
			return true
		}
		return false
	}

	var langs []Language
	for _, l := range r.Languages {
		name := terms.Language(l.Name)
		if name == "" {
			out = append(out, Dropped{"language " + l.Name, "unknown language", l.Quote})
			continue
		}
		l.Name = name
		switch l.Need {
		case facts.Required, facts.Plus, facts.OneOf, facts.NotRequired, facts.Unclear:
		default:
			out = append(out, Dropped{"language " + name, "unknown need " + strconv.Quote(string(l.Need)), l.Quote})
			continue
		}
		if ok("language "+name, l.Quote, name, func(q string) bool {
			for _, x := range terms.FindLanguages(q) {
				if x.Name == name {
					return true
				}
			}
			return false
		}) {
			if terms.Rank(l.Level) == 0 {
				l.Level, _ = terms.Level(l.Level)
			}
			langs = append(langs, l)
		}
	}
	r.Languages = langs

	if e := r.Enrolment; e != nil {
		valid := e.Need == "any_school" || e.Need == "specific_place" || e.Need == "not_needed"
		if !valid {
			out = append(out, Dropped{"enrolment", "unknown need " + strconv.Quote(e.Need), e.Quote})
		}
		if !valid || !ok("enrolment", e.Quote, "studies", schoolWord.MatchString) {
			r.Enrolment = nil
		} else if e.Need == "specific_place" {
			var places []string
			for _, p := range e.Places {
				if c := place.Find(p); len(c) > 0 && !place.Has(places, c[0]) {
					places = append(places, c[0])
				}
			}
			if e.Places = places; len(places) == 0 || !anyPlace(e.Quote, places) {
				out = append(out, Dropped{"enrolment", "the quote doesn't name that place", e.Quote})
				r.Enrolment = nil
			}
		}
	}

	if p := r.RightToWork; p != nil {
		valid := p.Need == "company_helps" || p.Need == "must_have_already" || p.Need == "permit_mentioned" || p.Need == "anywhere_remote"
		if !valid {
			out = append(out, Dropped{"right to work", "unknown need " + strconv.Quote(p.Need), p.Quote})
		}
		if !valid || !ok("right to work", p.Quote, "a permit, a visa or where you must live", permitWord.MatchString) {
			r.RightToWork = nil
		}
	}

	if s := r.Start; s != nil {
		if s.From != "" && !s.From.Valid() || s.To != "" && !s.To.Valid() {
			out = append(out, Dropped{"start", "months must look like 2027-02", s.Quote})
			r.Start = nil
		} else if !ok("start", s.Quote, "that start", func(q string) bool {
			if s.From == "" {
				return s.Flexible || s.Soon
			}
			if len(when.Months(q, written)) == 0 {
				return seasonWord.MatchString(q)
			}
			for _, m := range when.Months(q, written) {
				if m == s.From || m == s.To {
					return true
				}
			}
			return false
		}) {
			r.Start = nil
		}
	}

	if l := r.Length; l != nil {
		if l.Min < 0 || l.Max < 0 || l.Min > 36 || (l.Max != 0 && l.Max < l.Min) || (l.Min == 0 && l.Max == 0) {
			out = append(out, Dropped{"length", "impossible number of months", l.Quote})
			r.Length = nil
		} else if !ok("length", l.Quote, "that number of months", func(q string) bool {
			return (l.Min > 0 && hasNumber(q, l.Min)) || (l.Max > 0 && hasNumber(q, l.Max))
		}) {
			r.Length = nil
		}
	}

	if u := r.Unpaid; u != nil && !ok("unpaid", u.Quote, "that there is no pay", facts.Unpaid) {
		r.Unpaid = nil
	}
	if k := r.Kind; k != nil && !ok("kind of job", k.Quote, strconv.Quote(string(k.Is)), k.Is.Says) {
		r.Kind = nil
	}
	if e := r.Experience; e != nil && !ok("experience", e.Quote, "that number of years", func(q string) bool {
		return e.Years > 0 && hasNumber(q, e.Years) && yearWord.MatchString(q)
	}) {
		r.Experience = nil
	}
	if d := r.Degree; d != nil && !ok("degree", d.Quote, "that degree", func(q string) bool {
		return slices.Contains(terms.FindDegrees(q), d.Lowest)
	}) {
		r.Degree = nil
	}
	if a := r.Area; a != nil && !ok("area", a.Quote, "that kind of work", func(q string) bool {
		return slices.Contains(terms.AreasIn(q), a.Is)
	}) {
		r.Area = nil
	}
	if p := r.Pay; p != nil && !ok("pay", p.Quote, "an amount of pay", func(q string) bool { return len(pay.In(q)) > 0 }) {
		r.Pay = nil
	}
	if o := r.Office; o != nil {
		o.Place = posting.WorkplaceOf(string(o.Place))
		if o.Place == "" || o.Days < 0 || o.Days > workWeek || o.Place == posting.Remote && o.Days > 0 {
			out = append(out, Dropped{"office", "unknown place, or days that don't fit it", o.Quote})
			r.Office = nil
		} else if !ok("office", o.Quote, "that many days, or where the work is done", func(q string) bool {
			return facts.TalksOfOffice(q) && (o.Days == 0 || hasNumber(q, o.Days) || hasNumber(q, workWeek-o.Days))
		}) {
			r.Office = nil
		} else if read, known := facts.OfficeDays(o.Quote); known {
			o.Place, o.Days = read.Place, read.Days
		}
	}

	fewest = 1 // many ads list one skill on each line
	r.Skills = slices.DeleteFunc(r.Skills, func(s Skill) bool {
		what := "skill " + strings.Join(s.AnyOf, " or ")
		if s.Need != string(facts.Required) && s.Need != string(facts.Plus) && s.Need != notAsked {
			out = append(out, Dropped{what, "unknown need " + strconv.Quote(s.Need), s.Quote})
			return true
		}
		return !ok(what, s.Quote, "every skill in it", func(q string) bool {
			for i, name := range s.AnyOf {
				s.AnyOf[i] = terms.Skill(name)
				if !quote.Names(q, name) && !slices.Contains(terms.FindSkills(q), s.AnyOf[i]) {
					return false
				}
			}
			return len(s.AnyOf) > 0
		})
	})
	return out
}

// Into adds what the AI proved to what the rules found. The rules' other facts
// stay, because an AI can overlook a sentence.
func (r *Reading) Into(f facts.Facts) facts.Facts {
	if r == nil {
		return f
	}
	if k := r.Kind; k != nil {
		switch k.Is {
		case facts.Intern:
			f.Internship = f.Internship || !f.Senior && f.Permanent == ""
		case facts.Permanent:
			if f.Permanent == "" {
				f.Permanent = k.Quote
			}
		case facts.Freelance:
			f.Freelance = true
		}
	}
	if e := r.Experience; e != nil {
		f.Experience = &facts.Experience{Years: e.Years, Quote: e.Quote}
	}
	if d := r.Degree; d != nil {
		f.Degree = &facts.Degree{Lowest: d.Lowest, Equal: d.OrExperience, Quote: d.Quote}
	}
	if a := r.Area; a != nil && len(f.Areas) == 0 {
		f.Areas, f.AreaQuote = []string{a.Is}, a.Quote
	}
	if p := r.Pay; p != nil {
		f.AddPay(pay.In(p.Quote)...)
	}
	// Between two numbers of days, the higher one stays, so the user hears about it.
	if o := r.Office; o != nil && (f.Office == nil || o.Days >= f.Office.Days) {
		f.Office = &facts.Office{Place: o.Place, Days: o.Days, Quote: o.Quote}
	}
	var needs []facts.SkillNeed
	named := map[string]bool{}
	for _, s := range r.Skills {
		for _, name := range s.AnyOf {
			named[name] = true
		}
		if s.Need != notAsked {
			needs = append(needs, facts.SkillNeed{AnyOf: s.AnyOf, Plus: s.Need == string(facts.Plus), Quote: s.Quote})
		}
	}
	asked := slices.ContainsFunc(needs, func(n facts.SkillNeed) bool { return !n.Plus })
	for _, n := range f.SkillNeeds {
		if !(asked && n.Work) && !slices.ContainsFunc(n.AnyOf, func(name string) bool { return named[name] }) {
			needs = append(needs, n)
		}
	}
	f.SkillNeeds = needs
	return f
}

var (
	schoolWord = regexp.MustCompile(`(?i)(enrol|immatrikul|eingeschrieben|matricul|inscrit|student|studi|étudi|universit|hochschule|school|école|degree|bachelor|master|stage de fin|pflichtpraktik|mandatory|compulsory|convention|curricul|internship|praktik)`)
	permitWord = regexp.MustCompile(`(?i)(visa|permit|right to work|authori[sz]|eligible|citizen|passport|sponsor|relocat|reside|resident|living in|live in|based in|located in|arbeitserlaubnis|aufenthalt|séjour|travail|permiso|remote|anywhere|worldwide|any country|remoto|télétravail)`)
	seasonWord = regexp.MustCompile(`(?i)(spring|summer|autumn|fall|winter|printemps|été|automne|hiver|frühjahr|sommer|herbst)`)
	yearWord   = regexp.MustCompile(`(?i)(?:^|[^\pL])(years?|yrs?|ans?|années?|jahr\w*|años?)(?:$|[^\pL])`)
)

func anyPlace(words string, codes []string) bool {
	found := append(place.Find(words), facts.SchoolPlace(words)...)
	for _, c := range codes {
		if place.Has(found, c) {
			return true
		}
	}
	return false
}

var words = map[int]string{1: "one|un|une|ein|einen", 2: "two|deux|zwei|dos", 3: "three|trois|drei|tres", 4: "four|quatre|vier|cuatro", 5: "five|cinq|fünf|cinco", 6: "six|sechs|seis", 7: "seven|sept|sieben", 8: "eight|huit|acht", 9: "nine|neuf|neun", 10: "ten|dix|zehn", 12: "twelve|douze|zwölf|doce"}

func hasNumber(q string, n int) bool {
	if regexp.MustCompile(`(?:^|\D)0?` + strconv.Itoa(n) + `(?:\D|$)`).MatchString(q) {
		return true
	}
	w, ok := words[n]
	return ok && regexp.MustCompile(`(?i)(?:^|[^\pL])(`+w+`)(?:$|[^\pL])`).MatchString(q)
}
