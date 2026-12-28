// Package reading checks what an AI says about a posting. The AI must quote the
// posting for every claim. Code then checks that the quote is really there and
// that it holds the evidence. A claim that fails is dropped.
package reading

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/DalyChouikh/jobproof/internal/facts"
	"github.com/DalyChouikh/jobproof/internal/place"
	"github.com/DalyChouikh/jobproof/internal/terms"
	"github.com/DalyChouikh/jobproof/internal/when"
)

// Reading is what the AI fills in. Every part is optional: leaving one out means
// "the posting doesn't say".
type Reading struct {
	Languages   []Language `json:"languages,omitempty"`
	Enrolment   *Enrolment `json:"enrolment,omitempty"`
	RightToWork *Permit    `json:"right_to_work,omitempty"`
	Start       *Start     `json:"start,omitempty"`
	Length      *Length    `json:"length,omitempty"`
	Unpaid      *Claim     `json:"unpaid,omitempty"`
	Area        string     `json:"area,omitempty"`
	Fit         *Fit       `json:"fit,omitempty"`
}

// Claim is a yes with its proof.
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
	Places  []string `json:"places,omitempty"` // countries, for specific_place
	Accepts string   `json:"accepts,omitempty"`
	Quote   string   `json:"quote"`
}

// Permit: need is company_helps, must_have_already, permit_mentioned or
// anywhere_remote.
type Permit struct {
	Need  string `json:"need"`
	Quote string `json:"quote"`
}

// Start is when the job begins.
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

// Fit is the AI's opinion, used only for the score and never for the verdict.
type Fit struct {
	Skills float64 `json:"skills"` // 0 to 1
	Track  float64 `json:"track"`  // 0 to 1
	Why    string  `json:"why"`
}

// Form explains the reading to an AI, as an example it can copy.
const Form = `{
  "languages": [{"name": "German", "level": "B1", "need": "required | plus | one_of | not_required | unclear", "quote": "exact words"}],
  "enrolment": {"need": "any_school | specific_place | not_needed", "places": ["Germany"], "quote": "exact words"},
  "right_to_work": {"need": "company_helps | must_have_already | permit_mentioned | anywhere_remote", "quote": "exact words"},
  "start": {"from": "2027-02", "to": "2027-04", "onwards": false, "flexible": false, "soon": false, "quote": "exact words"},
  "length": {"min": 4, "max": 6, "quote": "exact words"},
  "unpaid": {"quote": "exact words"},
  "area": "backend | frontend | fullstack | ai | data | cloud | mobile | security | general",
  "fit": {"skills": 0.7, "track": 1.0, "why": "one short sentence"}
}`

// Dropped is a claim that failed the check.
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
func Check(r *Reading, text string, now time.Time) []Dropped {
	var out []Dropped
	page := plain(text)
	ok := func(what, quote, wants string, evidence func(string) bool) bool {
		switch q := plain(quote); {
		case q == "":
			out = append(out, Dropped{what, "no quote", ""})
		case len(strings.Fields(q)) < 2:
			out = append(out, Dropped{what, "the quote is too short to prove it", quote})
		case !strings.Contains(page, q):
			out = append(out, Dropped{what, "the quote isn't in the posting", quote})
		case !evidence(quote):
			out = append(out, Dropped{what, "the quote doesn't mention " + wants, quote})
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
			if len(when.Months(q, now)) == 0 {
				return seasonWord.MatchString(q)
			}
			for _, m := range when.Months(q, now) {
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

	if u := r.Unpaid; u != nil && !ok("unpaid", u.Quote, "pay", payWord.MatchString) {
		r.Unpaid = nil
	}
	if r.Area != "" && terms.AreaLabel(r.Area) == r.Area {
		out = append(out, Dropped{"area", "unknown area " + strconv.Quote(r.Area), ""})
		r.Area = ""
	}
	if f := r.Fit; f != nil {
		f.Skills, f.Track = min(1, max(0, f.Skills)), min(1, max(0, f.Track))
	}
	return out
}

var (
	schoolWord = regexp.MustCompile(`(?i)(enrol|immatrikul|eingeschrieben|matricul|inscrit|student|studi|étudi|universit|hochschule|school|école|degree|bachelor|master|stage de fin|pflichtpraktik|mandatory|compulsory|convention|curricul|internship|praktik)`)
	permitWord = regexp.MustCompile(`(?i)(visa|permit|right to work|authori[sz]|eligible|citizen|passport|sponsor|relocat|reside|resident|living in|live in|based in|located in|arbeitserlaubnis|aufenthalt|séjour|travail|permiso|remote|anywhere|worldwide|any country|remoto|télétravail)`)
	seasonWord = regexp.MustCompile(`(?i)(spring|summer|autumn|fall|winter|printemps|été|automne|hiver|frühjahr|sommer|herbst)`)
	payWord    = regexp.MustCompile(`(?i)(paid|pay|rémunér|bezahl|vergüt|compensation|remunera|gratif)`)
)

func anyPlace(quote string, codes []string) bool {
	found := append(place.Find(quote), facts.SchoolPlace(quote)...)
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

// plain makes two copies of the same words equal: case, spaces, quote marks and
// dashes don't count.
func plain(s string) string {
	var b strings.Builder
	gap := false
	for _, r := range strings.ToLower(s) {
		switch {
		case unicode.IsSpace(r) || r == '\u200b' || r == '*' || r == '_':
			gap = true
			continue
		case r == '’' || r == '‘' || r == '`' || r == '´':
			r = '\''
		case r == '“' || r == '”' || r == '„' || r == '«' || r == '»':
			r = '"'
		case r == '–' || r == '—' || r == '‑' || r == '−':
			r = '-'
		}
		if gap && b.Len() > 0 {
			b.WriteByte(' ')
		}
		gap = false
		b.WriteRune(r)
	}
	return strings.Trim(b.String(), " .…\"")
}
