package setup

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/DalyChouikh/jobproof/internal/place"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/terms"
	"github.com/DalyChouikh/jobproof/internal/when"
)

// answer is what one question produces. Agents fill the fields as JSON; in the
// terminal, read fills them from what the user typed.
type answer interface {
	read(text string, now time.Time) error // from plain words
	check() error                          // normalise, and say what is missing
	sentence() string                      // what the user confirms
	save(p *profile.Profile)
}

// choice is the answer to a question with ready-made options.
type choice struct {
	Choice  string   `json:"choice,omitempty"`
	Choices []string `json:"choices,omitempty"`
	q       *Question
}

func (a *choice) read(text string, _ time.Time) error {
	text = strings.TrimSpace(text)
	if text == "" {
		return errors.New("pick one of the options, by its number or its name")
	}
	pick := func(s string) (string, bool) {
		s = strings.ToLower(strings.TrimSpace(s))
		if n, err := strconv.Atoi(s); err == nil && n >= 1 && n <= len(a.q.Options) {
			return a.q.Options[n-1].Value, true
		}
		for _, o := range a.q.Options {
			if s == strings.ToLower(o.Value) || s == strings.ToLower(o.Label) {
				return o.Value, true
			}
		}
		for _, o := range a.q.Options {
			if len(s) > 2 && strings.HasPrefix(strings.ToLower(o.Label), s) {
				return o.Value, true
			}
		}
		return "", false
	}
	if a.q.Kind == Choice {
		v, ok := pick(text)
		if !ok {
			if a.q.fromWords != nil {
				if w := a.q.fromWords(text); len(w) == 1 {
					a.Choice = w[0]
					return nil
				}
			}
			return fmt.Errorf("I don't see which option %q is. Type its number, 1 to %d", text, len(a.q.Options))
		}
		a.Choice = v
		return nil
	}
	parts := regexp.MustCompile(`[,;\s]+`).Split(text, -1)
	var nums []string
	for _, x := range parts {
		if v, ok := pick(x); ok && regexp.MustCompile(`^\d+$`).MatchString(x) {
			nums = append(nums, v)
		}
	}
	if len(nums) > 0 {
		a.Choices = nums
		return nil
	}
	for _, x := range terms.SplitList(text) {
		if v, ok := pick(x); ok {
			a.Choices = append(a.Choices, v)
		}
	}
	if len(a.Choices) == 0 && a.q.fromWords != nil {
		a.Choices = a.q.fromWords(text)
	}
	if len(a.Choices) == 0 {
		return fmt.Errorf("I don't recognise an option in %q. Type the numbers, for example 1, 3", text)
	}
	return nil
}

func (a *choice) check() error {
	list := a.Choices
	if a.q.Kind == Choice {
		list = []string{a.Choice}
	}
	if len(list) == 0 || list[0] == "" {
		return errors.New("no option was picked")
	}
	for _, v := range list {
		if a.q.label(v) == "" {
			return fmt.Errorf("%q isn't one of the options", v)
		}
	}
	return nil
}

func (a *choice) sentence() string {
	if a.q.Kind == Choice {
		return a.q.label(a.Choice)
	}
	var l []string
	for _, v := range a.Choices {
		l = append(l, a.q.label(v))
	}
	return place.Join(l, "and")
}

func (a *choice) save(p *profile.Profile) { a.q.saveChoice(p, a) }

// home: where the user lives and may work.
type home struct {
	Country string   `json:"country"`
	WorkIn  []string `json:"work_in"`
}

var onlyThere = regexp.MustCompile(`(?i)\b(only|just)\s+(there|here|in my country)\b|\bsame\b|\bnowhere else\b`)

func (a *home) read(text string, _ time.Time) error {
	found := place.Find(text)
	if len(found) == 0 {
		return errors.New("I didn't find a country. Try: I live in Tunisia and can work only there")
	}
	a.Country = found[0]
	if m := regexp.MustCompile(`(?i)\b(live|living|based|from|reside|habite|wohne|vivo)\b[^.;,]*`).FindString(text); m != "" {
		if f := place.Find(m); len(f) > 0 {
			a.Country = f[0]
		}
	}
	if m := regexp.MustCompile(`(?i)\b(can (?:already |legally )?work|work permit|allowed to work|right to work|citizen|passport|permit)\b.*`).FindString(text); m != "" && !onlyThere.MatchString(m) {
		a.WorkIn = place.Find(m)
	}
	if len(a.WorkIn) == 0 {
		a.WorkIn = []string{a.Country}
	}
	return nil
}

func (a *home) check() error {
	c := place.Code(a.Country)
	if c == "" {
		return fmt.Errorf("I don't know the country %q", a.Country)
	}
	a.Country = c
	var err error
	if a.WorkIn, err = codes(a.WorkIn); err != nil {
		return err
	}
	if len(a.WorkIn) == 0 {
		return errors.New("say in which countries you can already work without a permit")
	}
	if place.InEU(a.Country) && place.Has(a.WorkIn, a.Country) && !place.Has(a.WorkIn, place.EU) {
		return nil // living in the EU doesn't mean being allowed to work in all of it
	}
	return nil
}

func (a *home) sentence() string {
	return fmt.Sprintf("You live in %s. You can work without a permit in %s.", place.Name(a.Country), place.Names(a.WorkIn))
}

func (a *home) save(p *profile.Profile) { p.Country, p.WorkIn = a.Country, a.WorkIn }

func codes(in []string) ([]string, error) {
	var out []string
	for _, x := range in {
		if strings.EqualFold(strings.TrimSpace(x), "remote") {
			if !place.Has(out, "remote") {
				out = append(out, "remote")
			}
			continue
		}
		c := place.Code(x)
		if c == "" {
			return nil, fmt.Errorf("I don't know the country %q", x)
		}
		if !place.Has(out, c) {
			out = append(out, c)
		}
	}
	return out, nil
}

// study: where the user is enrolled.
type study struct {
	School  string `json:"school"`
	Country string `json:"country"`
	Until   string `json:"until"`
	home    string
}

var year = regexp.MustCompile(`\b20[2-4]\d\b`)

func (a *study) read(text string, now time.Time) error {
	a.Until = year.FindString(text)
	if f := place.Find(text); len(f) > 0 {
		a.Country = f[0]
	} else {
		a.Country = a.home
	}
	a.School = school(text)
	return nil
}

var (
	finish  = regexp.MustCompile(`(?i)[\s,;.(]*\b(?:and\s+|et\s+|und\s+)?(?:(?:i|je|ich|we)\b[' ]*(?:ll|m|will|am|expect to|should|suis|werde)?\s*)?(?:until|till|to|graduat\w*|finish\w*|end\w*|done|diplômé\w*|jusqu\S*|bis|fertig|in|en|for|class of|expected)\b(?:\s+\S+){0,4}?\s+20[2-4]\d.*$`)
	anyYear = regexp.MustCompile(`[\s,;.(]*\b20[2-4]\d\b.*$`)
	studyAt = regexp.MustCompile(`(?i)^(?:.*?\b(?:stud\w+|étudi\w*|student\w*|enrolled|inscrit\w*|go|year|année|jahr|engineering|science|informatik|informatique|degree|bachelor|master|licence)\b.*?)\s(?:at|to|in|à|a|an der|an|der|dans)\s+(?:the\s+|l['’]\s*)?`)
	tail    = regexp.MustCompile(`(?i)^(.+?)(?:\s*[,(]\s*|\s+(?:in|en|au|aux)\s+)([^,()]+)\)?$`)
	studyOf = regexp.MustCompile(`(?i)^\s*(?:i\s*(?:'m|am)?\s*(?:a\s+)?stud\w+|i\s+go\s+to|j['’]étudie|studying|ich studiere)\s+(?:at\s+|in\s+|à\s+|an der\s+)?(?:l['’]\s*|la\s+|the\s+)?`)
)

// school finds the name in answers such as "I study software engineering at
// ISSAT Sousse in Tunisia, I graduate in 2027".
func school(text string) string {
	s := anyYear.ReplaceAllString(finish.ReplaceAllString(text, ""), "")
	if c := studyAt.ReplaceAllString(s, ""); c != s && c != "" {
		s = c
	} else {
		s = studyOf.ReplaceAllString(s, "")
	}
	s = strings.Trim(s, " ,.;")
	if m := tail.FindStringSubmatch(s); m != nil && len(strings.Fields(m[2])) <= 3 && len(place.FindCountries(m[2])) > 0 {
		s = m[1] // "… in Tunisia"
	}
	return strings.Trim(s, " ,.;(")
}

func (a *study) check() error {
	if a.Country == "" {
		a.Country = a.home
	}
	if c := place.Code(a.Country); c != "" {
		a.Country = c
	} else {
		return errors.New("say in which country your school is")
	}
	a.School = strings.TrimSpace(a.School)
	if a.School == "" {
		return errors.New("say the name of your school")
	}
	if a.Until = year.FindString(a.Until); a.Until == "" {
		return errors.New("say in which year you finish, for example 2027")
	}
	return nil
}

func (a *study) sentence() string {
	return fmt.Sprintf("You study at %s in %s, until %s.", a.School, place.Name(a.Country), a.Until)
}

func (a *study) save(p *profile.Profile) {
	p.Study = &profile.Study{School: a.School, Country: a.Country, Until: a.Until}
}

// timing: when the user can start and how long they can stay.
type timing struct {
	From       when.Month `json:"from"`
	To         when.Month `json:"to"`
	MinMonths  int        `json:"min_months,omitempty"`
	MaxMonths  int        `json:"max_months,omitempty"`
	needLength bool
}

var months = regexp.MustCompile(`(?i)(\d{1,2})\s*(?:(?:-|–|to|or|à|bis|and)\s*(\d{1,2}))?[\s-]*(?:months?|mois|monate?n?|meses)\b`)

func (a *timing) read(text string, now time.Time) error {
	if m := months.FindStringSubmatch(text); m != nil {
		a.MinMonths, _ = strconv.Atoi(m[1])
		a.MaxMonths = a.MinMonths
		if m[2] != "" {
			a.MaxMonths, _ = strconv.Atoi(m[2])
		}
		text = strings.Replace(text, m[0], " ", 1)
	}
	list := when.Months(text, now)
	if len(list) == 0 && regexp.MustCompile(`(?i)\b(now|immediately|right away|asap|anytime)\b`).MatchString(text) {
		list = []when.Month{when.Of(now.Year(), int(now.Month()))}
	}
	if len(list) == 0 {
		return errors.New("I didn't find a month. Try: February to April 2027, for 4 to 6 months")
	}
	a.From, a.To = list[0], list[0]
	for _, m := range list {
		if m.Index() < a.From.Index() {
			a.From = m
		}
		if m.Index() > a.To.Index() {
			a.To = m
		}
	}
	return nil
}

func (a *timing) check() error {
	if a.To == "" {
		a.To = a.From
	}
	if !a.From.Valid() || !a.To.Valid() {
		return errors.New("months must look like 2027-02")
	}
	if a.To.Index() < a.From.Index() {
		return errors.New("the last month is before the first one")
	}
	if a.MaxMonths < a.MinMonths {
		a.MaxMonths = a.MinMonths
	}
	if a.needLength && a.MinMonths == 0 {
		return errors.New("say how long the internship can last, for example 4 to 6 months")
	}
	return nil
}

func (a *timing) sentence() string {
	s := "You can start in " + when.Range(a.From, a.To)
	if a.From != a.To {
		s = "You can start from " + when.Range(a.From, a.To)
	}
	switch {
	case a.MinMonths == 0:
		return s + "."
	case a.MinMonths == a.MaxMonths:
		return fmt.Sprintf("%s, for %d months.", s, a.MinMonths)
	}
	return fmt.Sprintf("%s, for %d to %d months.", s, a.MinMonths, a.MaxMonths)
}

func (a *timing) save(p *profile.Profile) {
	p.Start = profile.Start{From: a.From, To: a.To}
	p.Length = profile.Length{Min: a.MinMonths, Max: a.MaxMonths}
}

// tongues: the languages the user speaks.
type tongues struct {
	Languages []profile.Language `json:"languages"`
}

func (a *tongues) read(text string, _ time.Time) error {
	at := terms.FindLanguages(text)
	if len(at) == 0 {
		return errors.New("I didn't find a language. Try: English B2, French B1")
	}
	// The level of a language stands between it and the next one ("English B2,
	// French B1"), or just before it ("fluent English").
	cut := regexp.MustCompile(`[,;.\n]|\band\b|\bet\b`)
	start := 0
	for i, l := range at {
		end := len(text)
		if i+1 < len(at) {
			end = at[i+1].From
			if c := cut.FindStringIndex(text[l.To:end]); c != nil {
				end = l.To + c[0]
			}
		}
		lv, _ := terms.Level(text[start:end])
		a.Languages = append(a.Languages, profile.Language{Name: l.Name, Level: lv})
		start = end
	}
	return nil
}

func (a *tongues) check() error {
	if len(a.Languages) == 0 {
		return errors.New("name at least one language")
	}
	var missing []string
	for i, l := range a.Languages {
		n := terms.Language(l.Name)
		if n == "" {
			n = strings.TrimSpace(l.Name)
		}
		if n == "" {
			return errors.New("a language has no name")
		}
		a.Languages[i].Name = n
		if terms.Rank(l.Level) == 0 {
			if lv, _ := terms.Level(l.Level); lv != "" {
				a.Languages[i].Level = lv
				continue
			}
			missing = append(missing, n)
			continue
		}
		a.Languages[i].Level = strings.ToUpper(l.Level)
		if a.Languages[i].Level == "NATIVE" {
			a.Languages[i].Level = "native"
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("how well do you speak %s? Use A1 to C2, or words like basic, good, fluent, native", place.Join(missing, "and"))
	}
	return nil
}

func (a *tongues) sentence() string {
	var l []string
	for _, x := range a.Languages {
		l = append(l, x.Name+" ("+x.Level+")")
	}
	return "You speak " + place.Join(l, "and") + "."
}

func (a *tongues) save(p *profile.Profile) { p.Languages = a.Languages }

// places: where the user wants to work.
type places struct {
	Places []string `json:"places"`
}

func (a *places) read(text string, _ time.Time) error {
	a.Places = place.Find(text)
	if regexp.MustCompile(`(?i)\b(remote|remotely|home office|télétravail|from home)\b`).MatchString(text) {
		a.Places = append(a.Places, "remote")
	}
	if regexp.MustCompile(`(?i)\b(anywhere|any country|everywhere|n'importe où|worldwide)\b`).MatchString(text) {
		a.Places = append(a.Places, "anywhere")
	}
	if len(a.Places) == 0 {
		return errors.New("I didn't find a place. Try: Germany, the rest of the EU, or remote")
	}
	return nil
}

func (a *places) check() error {
	var out []string
	for _, x := range a.Places {
		if strings.EqualFold(strings.TrimSpace(x), "anywhere") {
			out = append(out, "anywhere")
			continue
		}
		c, err := codes([]string{x})
		if err != nil {
			return err
		}
		if !place.Has(out, c[0]) {
			out = append(out, c[0])
		}
	}
	if len(out) == 0 {
		return errors.New("name at least one place, or say anywhere")
	}
	a.Places = out
	return nil
}

func (a *places) sentence() string {
	var l []string
	remote := false
	for _, c := range a.Places {
		switch c {
		case "remote":
			remote = true
		case "anywhere":
			l = append(l, "any country")
		default:
			l = append(l, place.Name(c))
		}
	}
	s := "You want to work in " + place.Join(l, "or")
	switch {
	case remote && len(l) == 0:
		return "You want to work remotely."
	case remote:
		return s + ", or remotely."
	}
	return s + "."
}

func (a *places) save(p *profile.Profile) { p.Places = a.Places }

// skills: only what the user can defend in an interview.
type skills struct {
	Skills []string `json:"skills"`
}

func (a *skills) read(text string, _ time.Time) error {
	path := strings.Trim(strings.TrimSpace(text), `"'`)
	if strings.HasPrefix(path, "~/") {
		if h, err := os.UserHomeDir(); err == nil {
			path = filepath.Join(h, path[2:])
		}
	}
	if ext := strings.ToLower(filepath.Ext(path)); !strings.ContainsAny(path, "\n") && (ext == ".pdf" || ext == ".docx" || ext == ".txt" || ext == ".md") {
		if ext == ".pdf" || ext == ".docx" {
			return errors.New("I can't read PDF or Word files here. Paste the skills as text, or do the setup inside your agent, which can read the file")
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("I can't open %s", path)
		}
		if a.Skills = terms.FindSkills(string(b)); len(a.Skills) == 0 {
			return errors.New("I found no known skill in that file. Type them instead")
		}
		return nil
	}
	for _, x := range terms.SplitList(text) {
		if len([]rune(x)) > 40 { // a sentence, not a skill
			a.Skills = append(a.Skills, terms.FindSkills(x)...)
			continue
		}
		a.Skills = append(a.Skills, x)
	}
	if len(a.Skills) == 0 {
		return errors.New("type your skills with commas between them, for example Go, TypeScript, Docker")
	}
	return nil
}

func (a *skills) check() error {
	var out []string
	seen := map[string]bool{}
	for _, s := range a.Skills {
		if s = terms.Skill(s); s != "" && !seen[strings.ToLower(s)] {
			seen[strings.ToLower(s)] = true
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		return errors.New("name at least one skill")
	}
	a.Skills = out
	return nil
}

func (a *skills) sentence() string {
	return fmt.Sprintf("%d skills you can talk about in an interview: %s.", len(a.Skills), strings.Join(a.Skills, ", "))
}

func (a *skills) save(p *profile.Profile) { p.Skills = a.Skills }

// resumes: the versions the user has, and what each is for.
type resumes struct {
	Resumes []profile.Resume `json:"resumes"`
}

func (a *resumes) read(text string, _ time.Time) error {
	if regexp.MustCompile(`(?i)^\s*(no|none|one|just one|only one|1|non|un seul)\b`).MatchString(text) {
		a.Resumes = []profile.Resume{{Name: "My resume", Area: "general"}}
		return nil
	}
	for _, n := range terms.SplitList(text) {
		area := "general"
		if f := terms.AreasIn(n); len(f) > 0 {
			area = f[0]
		} else if strings.EqualFold(terms.Skill(n), "Go") {
			area = "backend"
		}
		if m := regexp.MustCompile(`^(.+?)\s*\(([^)]*)\)$`).FindStringSubmatch(n); m != nil {
			n = m[1] // "Go (backend)"
		}
		a.Resumes = append(a.Resumes, profile.Resume{Name: n, Area: area})
	}
	return nil
}

func (a *resumes) check() error {
	if len(a.Resumes) == 0 {
		return errors.New("name your resumes, or say just one")
	}
	general := false
	for i, r := range a.Resumes {
		if strings.TrimSpace(r.Name) == "" {
			return errors.New("a resume has no name")
		}
		if terms.AreaLabel(r.Area) == r.Area {
			return fmt.Errorf("%q isn't a kind of work I know for the resume %q", r.Area, r.Name)
		}
		general = general || a.Resumes[i].Area == "general"
	}
	if !general {
		return errors.New("which of these is the general one, for titles like Software Engineer?")
	}
	return nil
}

func (a *resumes) sentence() string {
	if len(a.Resumes) == 1 {
		return "You have one resume, used for every job."
	}
	var l []string
	for _, r := range a.Resumes {
		if r.Area == "general" {
			l = append(l, r.Name+" for general titles")
			continue
		}
		l = append(l, r.Name+" for "+terms.AreaLabel(r.Area))
	}
	return "Your resumes: " + strings.Join(l, ", ") + "."
}

func (a *resumes) save(p *profile.Profile) { p.Resumes = a.Resumes }

// never: what the user doesn't want to see.
type never struct {
	Unpaid bool     `json:"unpaid"`
	Words  []string `json:"words"`
}

func (a *never) read(text string, _ time.Time) error {
	if regexp.MustCompile(`(?i)^\s*(no|nothing|none|rien|nichts|nope)\b\.?\s*$`).MatchString(text) {
		return nil
	}
	for _, w := range terms.SplitList(text) {
		if regexp.MustCompile(`(?i)\b(unpaid|not paid|without pay|non rémunéré\w*|unbezahlt\w*)\b`).MatchString(w) {
			a.Unpaid = true
			continue
		}
		w = regexp.MustCompile(`(?i)^(jobs? (?:at|from|in|with)|companies like|the company|anything (?:at|from|in|with|about))\s+`).ReplaceAllString(w, "")
		a.Words = append(a.Words, w)
	}
	return nil
}

func (a *never) check() error {
	var out []string
	for _, w := range a.Words {
		if w = strings.TrimSpace(w); w != "" {
			out = append(out, w)
		}
	}
	a.Words = out
	return nil
}

func (a *never) sentence() string {
	var l []string
	if a.Unpaid {
		l = append(l, "unpaid jobs")
	}
	for _, w := range a.Words {
		l = append(l, "jobs that mention "+strconv.Quote(w))
	}
	if len(l) == 0 {
		return "Nothing is hidden."
	}
	return "I'll warn you about " + place.Join(l, "and") + "."
}

func (a *never) save(p *profile.Profile) { p.Rules.NeverUnpaid, p.Rules.Never = a.Unpaid, a.Words }
