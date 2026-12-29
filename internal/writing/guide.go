package writing

import (
	_ "embed"
	"regexp"
	"slices"
	"strings"

	"github.com/goccy/go-yaml"
)

//go:embed guide.yaml
var guideFile []byte

type source struct {
	Name string `yaml:"name"`
	Link string `yaml:"link"`
}

// Tip is what a guide advises, and where it says so.
type Tip struct {
	Say   string `json:"say"`
	Guide string `json:"guide"`
	Link  string `json:"link"`
}

type phrases struct {
	From  string              `yaml:"from"`
	For   []Kind              `yaml:"for"` // empty means all
	Why   string              `yaml:"why"`
	Words map[string][]string `yaml:"words"`
}

type claim struct {
	What  string   `yaml:"what"`
	Words []string `yaml:"words"`
}

type guide struct {
	Sources map[string]source `yaml:"sources"`
	Tips    []struct {
		For        []Kind `yaml:"for"`
		From       string `yaml:"from"`
		Internship bool   `yaml:"internship"`
		User       bool   `yaml:"user"` // only the user can do it, not who writes the text
		Say        string `yaml:"say"`
	} `yaml:"tips"`
	Avoid  []phrases `yaml:"avoid"`
	Claims []claim   `yaml:"claims"`
}

var advice = loadGuide()

func loadGuide() *guide {
	var g guide
	if err := yaml.UnmarshalWithOptions(guideFile, &g, yaml.Strict()); err != nil {
		panic(err)
	}
	return &g
}

func (g *guide) tip(from, say string) Tip {
	return Tip{say, g.Sources[from].Name, g.Sources[from].Link}
}

func Tips(k Kind, internship bool) []Tip {
	return append(tipsFor(k, internship, false), tipsFor(k, internship, true)...)
}

// UserTips are only about what the user does with the finished text.
func UserTips(k Kind) []Tip { return tipsFor(k, false, true) }

func tipsFor(k Kind, internship, user bool) []Tip {
	var out []Tip
	for _, t := range advice.Tips {
		if slices.Contains(t.For, k) && (internship || !t.Internship) && t.User == user {
			out = append(out, advice.tip(t.From, t.Say))
		}
	}
	return out
}

var patterns = map[string]*regexp.Regexp{}

func init() {
	add := func(words []string) {
		for _, w := range words {
			patterns[w] = pattern(w)
		}
	}
	for _, a := range advice.Avoid {
		for _, words := range a.Words {
			add(words)
		}
	}
	for _, c := range advice.Claims {
		add(c.Words)
	}
}

// pattern reads "*" as the rest of a word, and "…" as a few words in between.
func pattern(phrase string) *regexp.Regexp {
	s := regexp.QuoteMeta(phrase)
	s = strings.ReplaceAll(s, `\*`, `\pL*`)
	s = strings.ReplaceAll(s, " … ", `\b.{1,60}?\b`)
	s = strings.ReplaceAll(s, " ", `\s+`)
	s = strings.ReplaceAll(s, "'", `['’]`)
	return regexp.MustCompile(`(?i)(?:^|[^\pL\pN])(` + s + `)(?:$|[^\pL\pN'’])`)
}

// saying returns the words of the text that match a phrase of the guide.
func saying(text, phrase string) string {
	if m := patterns[phrase].FindStringSubmatch(text); m != nil {
		return m[1]
	}
	return ""
}
