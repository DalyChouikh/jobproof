package writing

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/DalyChouikh/jobproof/internal/career"
	"github.com/DalyChouikh/jobproof/internal/place"
	"github.com/DalyChouikh/jobproof/internal/posting"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/score"
	"github.com/DalyChouikh/jobproof/internal/verdict"
)

const (
	bestProofs  = 2
	mostSkills  = 12
	yourNameGap = "[Your name]"
)

var genders = regexp.MustCompile(`(?i)\s*\((?:[mfwdxh](?:\s*[/|,]\s*[mfwdxh*]+)+|all genders|gn|div)\)|\s+[mfwh](?:/[mfwdxh])+\b`)

// About is what jobproof knows about the job and about the user.
type About struct {
	Posting   *posting.Posting
	Score     score.Score
	Open      []verdict.Note // what the ad leaves open
	AppliedOn string
	Profile   *profile.Profile
	HasLetter bool   // a cover letter exists already
	Headline  string // of the user's closest resume, for a new one
	Summary   string
	Earlier   []Earlier // what the user wrote for other jobs
	Now       time.Time
}

type Earlier struct {
	Company string
	Texts   []string
}

// Fact is one thing the user can say, because they told jobproof so.
type Fact struct {
	ID   string `json:"id"`
	Of   string `json:"of,omitempty"` // the job or project
	Text string `json:"text"`
}

// Brief is everything one text can be made of.
type Brief struct {
	Order   Order
	Title   string
	Company string
	Facts   []Fact
	Gaps    []string // skills the ad names and the user doesn't have
	Tips    []Tip
	Limit   Limit

	about About
	in    *tongue
	known known
}

func New(o Order, a About) (*Brief, error) {
	if o.Language != "" && tongues[o.Language] == nil {
		return nil, fmt.Errorf("I can't write in %s yet; use one of: %s", o.Language, strings.Join(Languages, ", "))
	}
	if missing := o.Missing(); missing != "" {
		return nil, errors.New("I need " + missing)
	}
	o.Language = o.language()
	b := &Brief{Order: o, Title: title(a.Posting), Company: posting.CompanyName(a.Posting.Company), Limit: o.Limit, about: a, in: tongues[o.Language]}
	b.Tips = Tips(o.Kind, a.Profile.Looking == profile.Internship)
	for _, n := range a.Score.Unmet {
		b.Gaps = append(b.Gaps, strings.Join(n.AnyOf, " or "))
	}
	if !o.Kind.Ready() {
		if err := b.collect(); err != nil {
			return nil, err
		}
	}
	b.known = b.remember()
	return b, nil
}

// Suggested are the two jobs or projects that fit best, or else the latest studies.
func Suggested(proofs []score.Proof) []string {
	var out []string
	for _, kinds := range [][]career.Kind{{career.Job, career.Project}, {career.Education}} {
		for _, p := range proofs {
			if slices.Contains(kinds, p.Kind) && len(out) < bestProofs && !slices.Contains(out, p.Name()) {
				out = append(out, p.Name())
			}
		}
		if len(out) > 0 {
			break
		}
	}
	return out
}

func (b *Brief) fact(of, format string, args ...any) {
	b.Facts = append(b.Facts, Fact{fmt.Sprintf("F%d", len(b.Facts)+1), of, fmt.Sprintf(format, args...)})
}

func (b *Brief) collect() error {
	p := b.about.Profile
	proofs := b.about.Score.Proofs(p.Career)
	use := b.Order.Use
	if len(use) == 0 {
		use = Suggested(proofs)
	}
	for _, name := range use {
		i := slices.IndexFunc(proofs, func(x score.Proof) bool { return strings.EqualFold(x.Name(), strings.TrimSpace(name)) })
		if i < 0 {
			return fmt.Errorf("there is no %q in your profile", name)
		}
		e := proofs[i].Entry
		about := map[career.Kind]string{career.Job: "Worked as", career.Project: "Made the project", career.Education: "Studied", career.Certificate: "Has the certificate", career.Other: "Did"}[e.Kind]
		if d := e.Dates(); d != "" {
			b.fact(e.Name(), "%s: %s (%s)", about, e.Title, d)
		} else {
			b.fact(e.Name(), "%s: %s", about, e.Title)
		}
		for _, l := range e.Lines {
			b.fact(e.Name(), "%s", l)
		}
	}
	if b.Order.Kind == Summary {
		if s := b.about.Headline; s != "" {
			b.fact("The headline of their own resume", "%s", s)
		}
		for _, s := range posting.Sentences(b.about.Summary) {
			b.fact("The summary of their own resume", "%s", s)
		}
	}
	if s := p.Study; s != nil && s.School != "" {
		b.fact("", "Studies at %s until %s", s.School, s.Until)
	}
	var listed []string
	for _, m := range b.about.Score.Met {
		if len(m.In) == 0 && len(listed) < mostSkills && !slices.Contains(listed, m.Skill) {
			listed = append(listed, m.Skill)
		}
	}
	if len(listed) > 0 {
		b.fact("", "Knows %s, but no job or project here shows it", place.Join(listed, "and"))
	}
	if start := tongues[English].start(p.Start); start != "" {
		text := "Can start " + start
		if length := tongues[English].length(p.Length); length != "" {
			text += " and stay for " + length
		}
		b.fact("", "%s", text)
	}
	for _, l := range p.Languages {
		b.fact("", "Speaks %s: %s", l.Name, l.Level)
	}
	return nil
}

// Subject is empty for what goes into a form.
func (b *Brief) Subject() string {
	switch b.Order.Kind {
	case Answer, Email, Summary:
		return ""
	case Letter:
		return fill(b.in.Subject, map[string]any{"Title": b.Title})
	}
	return fill(b.in.Emails[b.Order.Kind].Subject, b.values())
}

// Start is the whole text when fixed rules can write it. Otherwise it's a start with a
// gap in brackets for each part that only the user can fill.
func (b *Brief) Start() string {
	switch b.Order.Kind {
	case Letter:
		return b.wrap(b.letterGaps())
	case Answer:
		return strings.Join(b.gaps(), "\n\n")
	case Summary:
		return JoinTop(b.about.Headline, b.about.Summary)
	case Email:
		return b.wrap(b.gaps())
	}
	return b.wrap([]string{fill(b.in.Emails[b.Order.Kind].Body, b.values())})
}

// wrap adds the greeting, the end and the name, which no AI has to write.
func (b *Brief) wrap(paragraphs []string) string {
	switch b.Order.Kind {
	case Answer:
		return strings.Join(paragraphs, "\n\n")
	case Summary:
		if len(paragraphs) < 2 {
			return JoinTop("", strings.Join(paragraphs, " "))
		}
		return JoinTop(strings.TrimRight(paragraphs[0], "."), strings.Join(paragraphs[1:], " "))
	}
	hello, bye := b.in.greet(b.Order, b.Company)
	if len(paragraphs) > 0 {
		paragraphs[0] = b.in.afterGreeting(paragraphs[0])
	}
	name := b.about.Profile.Contact.Name
	if name == "" {
		name = yourNameGap
	}
	return strings.Join(append(append([]string{hello}, paragraphs...), bye+"\n"+name), "\n\n")
}

// Top splits the text of a Summary into its two parts.
func Top(text string) (headline, summary string) {
	headline, summary, _ = strings.Cut(text, "\n\n")
	return strings.TrimSpace(headline), strings.TrimSpace(summary)
}

// JoinTop is the text of a Summary.
func JoinTop(headline, summary string) string { return headline + "\n\n" + summary }

func (b *Brief) letterGaps() []string {
	reason := ended(b.Order.Why)
	if reason == "" {
		reason = "[Say why you want this job. One true reason is enough.]"
	}
	out := append([]string{reason}, b.gaps()...)
	end := b.in.Talk
	if s := b.availability(); s != "" {
		end = s + " " + end
	}
	return append(out, end)
}

func (b *Brief) availability() string {
	p := b.about.Profile
	start := b.in.start(p.Start)
	if start == "" {
		return ""
	}
	return fill(b.in.Start, map[string]any{"Start": start, "Length": b.in.length(p.Length)})
}

// ended closes what the user typed like a sentence.
func ended(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || strings.ContainsAny(s[len(s)-1:], ".!?:;\"”»)") {
		return s
	}
	return s + "."
}

// gaps asks for a paragraph about each job or project, and shows what the resume says.
func (b *Brief) gaps() []string {
	var out []string
	if b.Order.Own != "" {
		out = append(out, ended(b.Order.Own))
	}
	var of string
	var says []string
	flush := func() {
		if of != "" {
			gap := "[" + of + ": say what you did there yourself, and what came of it."
			if len(says) > 0 {
				gap += " Your resume says: " + strings.Join(says, " / ")
			}
			out = append(out, gap+"]")
		}
		of, says = "", nil
	}
	for _, f := range b.Facts {
		switch {
		case f.Of != of:
			flush()
			of = f.Of
		case f.Of != "":
			says = append(says, strings.NewReplacer("[", "(", "]", ")").Replace(f.Text))
		}
	}
	flush()
	if len(out) == 0 {
		out = []string{"[Write your answer here.]"}
	}
	return out
}

func (b *Brief) values() map[string]any {
	p, o := b.about.Profile, b.Order
	questions := o.Questions
	if len(questions) > 1 {
		questions = nil
		for _, q := range o.Questions {
			questions = append(questions, "- "+q)
		}
	}
	return map[string]any{
		"Title": b.Title, "Company": b.Company, "Name": p.Contact.Name, "Own": ended(o.Own),
		"Applied": b.in.day(b.about.AppliedOn), "Letter": b.about.HasLetter,
		"Start": b.in.start(p.Start), "Length": b.in.length(p.Length),
		"Questions": strings.Join(questions, "\n"), "Many": len(o.Questions) > 1,
	}
}

// Deciding leaves out what can wait until the company answers. When nothing else is
// open, all of it stays.
func Deciding(open []verdict.Note) []verdict.Note {
	var out []verdict.Note
	for _, n := range open {
		if n.Missing != "pay" && n.Missing != "office days" {
			out = append(out, n)
		}
	}
	if len(out) == 0 {
		return open
	}
	return out
}

// QuestionsFor puts what the ad leaves open into questions in that language.
func QuestionsFor(language string, open []verdict.Note, p *profile.Profile) []string {
	t := tongues[LanguageFor(language)]
	study := ""
	if p.Study != nil {
		study = t.country(p.Study.Country)
	}
	values := map[string]any{"Home": t.country(p.Country), "Study": study, "Start": t.start(p.Start), "Length": t.length(p.Length)}
	var out []string
	for _, n := range open {
		q := n.Question
		if t.Questions != nil {
			about := n.Missing
			if name := t.speech(about); name != "" {
				about, values["Language"] = "language", name
			}
			if t.Questions[about] == "" {
				continue
			}
			q = fill(t.Questions[about], values)
		}
		if !slices.Contains(out, q) {
			out = append(out, q)
		}
	}
	return out
}
