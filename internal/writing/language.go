package writing

import (
	"embed"
	"slices"
	"strings"
	"sync"
	"text/template"
	"time"

	"github.com/goccy/go-yaml"
	"golang.org/x/text/language"
	"golang.org/x/text/language/display"

	"github.com/DalyChouikh/jobproof/internal/posting"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/when"
)

const English = "English"

// Languages are the ones that jobproof can write in.
var Languages = []string{English, "French", "German", "Spanish"}

// LanguageFor is the language of the ad, or English when jobproof can't write that one.
func LanguageFor(ad string) string {
	if slices.Contains(Languages, ad) {
		return ad
	}
	return English
}

//go:embed languages/*.yaml
var languageFiles embed.FS

type greeting struct {
	To      string `yaml:"to"`
	Company string `yaml:"company"` // empty where nobody writes to a company like that
	All     string `yaml:"all"`
	End     string `yaml:"end"`
}

type email struct {
	Subject string `yaml:"subject"`
	Body    string `yaml:"body"`
}

type tongue struct {
	Code       string            `yaml:"code"`
	Months     []string          `yaml:"months"`
	Day        string            `yaml:"day"`
	Month      string            `yaml:"month"`
	One        string            `yaml:"one"`
	Range      string            `yaml:"range"`
	Length     string            `yaml:"length"`
	LetterFile string            `yaml:"letter_file"`
	Letter     greeting          `yaml:"letter"`
	Mail       greeting          `yaml:"mail"`
	Start      string            `yaml:"start"`
	Talk       string            `yaml:"talk"`
	Small      []string          `yaml:"small_after_greeting"`
	Subject    string            `yaml:"subject"`
	Emails     map[Kind]email    `yaml:"emails"`
	Questions  map[string]string `yaml:"questions"` // by what the ad leaves open
}

var tongues = loadTongues()

func loadTongues() map[string]*tongue {
	out := map[string]*tongue{}
	for _, name := range Languages {
		b, err := languageFiles.ReadFile("languages/" + name + ".yaml")
		if err != nil {
			panic(err)
		}
		var t tongue
		if err := yaml.UnmarshalWithOptions(b, &t, yaml.Strict()); err != nil {
			panic(err)
		}
		out[name] = &t
	}
	return out
}

// LetterName is what a file with a cover letter is called in that language.
func LetterName(language string) string { return tongues[LanguageFor(language)].LetterFile }

// Today is the date for the top of a letter.
func Today(language string, now time.Time) string {
	return tongues[LanguageFor(language)].day(now.Format(time.DateOnly))
}

// Code is the short name of the language, such as "de".
func Code(language string) string { return tongues[LanguageFor(language)].Code }

func fill(text string, values any) string {
	var b strings.Builder
	if err := template.Must(template.New("").Option("missingkey=error").Parse(text)).Execute(&b, values); err != nil {
		panic(err)
	}
	return strings.TrimSpace(b.String())
}

func (t *tongue) day(date string) string {
	d, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return ""
	}
	return fill(t.Day, map[string]any{"Day": d.Day(), "Month": t.Months[d.Month()-1], "Year": d.Year()})
}

func (t *tongue) month(m when.Month) string {
	d, err := time.Parse("2006-01", string(m))
	if err != nil {
		return ""
	}
	return fill(t.Month, map[string]any{"Month": t.Months[d.Month()-1], "Year": d.Year()})
}

func (t *tongue) start(s profile.Start) string {
	from, to := t.month(s.From), t.month(s.To)
	switch {
	case from == "":
		return ""
	case to == "" || to == from:
		return fill(t.One, map[string]any{"From": from})
	}
	if s.From[:4] == s.To[:4] {
		from, _, _ = strings.Cut(from, " ")
	}
	return fill(t.Range, map[string]any{"From": from, "To": to})
}

func (t *tongue) length(l profile.Length) string {
	least, most := l.Min, l.Max
	if most == 0 {
		least, most = 0, l.Min
	}
	if least == most {
		least = 0
	}
	if most == 0 {
		return ""
	}
	return fill(t.Length, map[string]any{"Min": least, "Max": most})
}

func (t *tongue) country(code string) string {
	region, err := language.ParseRegion(code)
	if err != nil {
		return code
	}
	return display.Regions(language.MustParse(t.Code)).Name(region)
}

var codes = sync.OnceValue(func() map[string]language.Tag {
	out := map[string]language.Tag{}
	for a := 'a'; a <= 'z'; a++ {
		for b := 'a'; b <= 'z'; b++ {
			if tag, err := language.Parse(string([]rune{a, b})); err == nil {
				out[display.English.Languages().Name(tag)] = tag
			}
		}
	}
	return out
})

// speech is what a language with that English name is called. It's empty for anything else.
func (t *tongue) speech(name string) string {
	tag, ok := codes()[name]
	if !ok {
		return ""
	}
	return display.Languages(language.MustParse(t.Code)).Name(tag)
}

func (t *tongue) greet(o Order, company string) (hello, bye string) {
	g := t.Mail
	if o.Kind == Letter {
		g = t.Letter
	}
	to := strings.Trim(strings.Join(strings.Fields(o.To), " "), ",: ")
	values := map[string]any{"To": to, "Company": company, "Woman": strings.HasPrefix(to, "Frau "), "Man": strings.HasPrefix(to, "Herr ")}
	switch {
	case to != "":
		hello = fill(g.To, values)
	case company != "" && g.Company != "":
		hello = fill(g.Company, values)
	default:
		hello = g.All
	}
	return hello, fill(g.End, values)
}

// Greeting is how a text starts when nobody's name is known.
func Greeting(k Kind, language, company string) string {
	hello, _ := tongues[LanguageFor(language)].greet(Order{Kind: k}, posting.CompanyName(company))
	return hello
}

// afterGreeting starts small where the greeting ends with a comma and the sentence goes
// on after it, as in German.
func (t *tongue) afterGreeting(s string) string {
	first, rest, _ := strings.Cut(s, " ")
	if small := strings.ToLower(first); small != first && slices.Contains(t.Small, small) {
		return small + " " + rest
	}
	return s
}

// title leaves out what only the ad needs, such as "(m/f/d)".
func title(p *posting.Posting) string {
	return strings.TrimSpace(genders.ReplaceAllString(p.Title, ""))
}
