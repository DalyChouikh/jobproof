package writing

import (
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DalyChouikh/jobproof/internal/career"
	"github.com/DalyChouikh/jobproof/internal/facts"
	"github.com/DalyChouikh/jobproof/internal/posting"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/score"
	"github.com/DalyChouikh/jobproof/internal/verdict"
)

var now = time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)

func person() *profile.Profile {
	return &profile.Profile{
		Looking: profile.Internship, Country: "TN", Study: &profile.Study{School: "INSAT Tunis", Country: "TN", Until: "2027"},
		Start: profile.Start{From: "2027-02", To: "2027-03"}, Length: profile.Length{Min: 4, Max: 6},
		Languages: []profile.Language{{Name: "French", Level: "C1"}, {Name: "English", Level: "B2"}},
		Areas:     []string{"backend"}, Places: []string{"DE", "FR"},
		Contact: profile.Contact{Name: "Sami Ben Ali", Reach: "sami@example.com"},
		Skills:  []string{"Go", "PostgreSQL", "Docker", "Redis"},
		Career: []career.Entry{
			{Kind: career.Job, Title: "Backend intern, Contoso", From: "2026-06", To: "2026-08", Lines: []string{"Built an API in Go for 12 warehouses", "Moved the reports from MySQL to PostgreSQL"}},
			{Kind: career.Project, Title: "Bus times for Tunis | Go, Redis", From: "2025-10", To: "2025-12", Lines: []string{"Shows when the next bus comes at 300 stops"}},
			{Kind: career.Education, Title: "Software engineering, INSAT", From: "2022", To: "now"},
		},
		Rules: profile.DefaultRules(),
	}
}

const ad = `At Acme we plan the routes of 4,000 delivery vans a day.
You write services in Go that calculate routes for our drivers in near real time.
You need Go and PostgreSQL. Kubernetes is a must, and 3 years of experience.
Our office is in Leipzig and we speak English.`

func about(p *profile.Profile) About {
	job := &posting.Posting{Title: "Backend Intern (m/f/d)", Company: "Acme GmbH", Location: "Leipzig", Countries: []string{"DE"}, Text: ad, Status: posting.Open}
	f := facts.Find(job, now)
	r := verdict.Decide(job, f, nil, nil, p, now)
	return About{Posting: job, Score: score.Of(job, f, r, p, now), Open: r.Notes, Profile: p, Now: now}
}

func brief(t *testing.T, o Order) *Brief {
	t.Helper()
	b, err := New(o, about(person()))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func fixes(found []Finding) []string {
	var out []string
	for _, f := range found {
		if f.Fix {
			out = append(out, f.Words)
		}
	}
	return out
}

func tips(found []Finding) []string {
	var out []string
	for _, f := range found {
		if !f.Fix {
			out = append(out, f.Words)
		}
	}
	return out
}

const honest = `Dear Hiring Team,

I take the bus every day, so I started to count how often it's late. That's why planning routes interests me.

Last summer I was a backend intern at Contoso. I built an API in Go that 12 warehouses use, and I moved the reports from MySQL to PostgreSQL. Before that I made a site for Tunis that shows the next bus at 300 stops. Acme GmbH works on the same question with vans.

I can start between February and March 2027 and stay for 4 to 6 months.

Kind regards,
Sami Ben Ali`

func TestAnHonestLetterHasNothingToFix(t *testing.T) {
	b := brief(t, Order{Kind: Letter, Why: "I take the bus every day and it's always late"})
	if found := b.Check(honest); len(found) > 0 {
		t.Errorf("%+v", found)
	}
}

func TestTheFactsAreTheUsersOwnWords(t *testing.T) {
	b := brief(t, Order{Kind: Letter})
	var got []string
	for _, f := range b.Facts {
		got = append(got, f.ID+" "+f.Text)
	}
	want := []string{
		"F1 Worked as: Backend intern, Contoso (June 2026 to August 2026)",
		"F2 Built an API in Go for 12 warehouses",
		"F3 Moved the reports from MySQL to PostgreSQL",
		"F4 Made the project: Bus times for Tunis | Go, Redis (October 2025 to December 2025)",
		"F5 Shows when the next bus comes at 300 stops",
		"F6 Studies at INSAT Tunis until 2027",
		"F7 Can start between February and March 2027 and stay for 4 to 6 months",
		"F8 Speaks French: C1",
		"F9 Speaks English: B2",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got\n%s", strings.Join(got, "\n"))
	}
	if !slices.Equal(b.Gaps, []string{"Kubernetes"}) {
		t.Errorf("gaps: %v", b.Gaps)
	}
}

func TestWhatNobodySaidIsFound(t *testing.T) {
	b := brief(t, Order{Kind: Letter})
	for text, want := range map[string][]string{
		"I know Kubernetes well.":                          {"Kubernetes"},
		"I also wrote Rust with Terraform there.":          {"Rust", "Terraform"},
		"My API answered 40% faster.":                      {"40"},
		"I have three years of experience with Go.":        {"three years"},
		"I have 3 years of experience.":                    {"3 years"},
		"I worked there for three months.":                 nil,
		"I can stay for six months.":                       nil,
		"I have studied for four years.":                   nil,
		"I won't stop.":                                    nil,
		"At Contoso I led a team.":                         {"led a"},
		"I'm fluent in French.":                            nil,
		"I built it for Fabrikam last year.":               {"Fabrikam"},
		"I'm an expert in Go.":                             {"expert"},
		"Thousands of people use my site.":                 {"Thousands"},
		"I won first place with it.":                       {"I won"},
		"[Say why you want this job.] I use Go.":           {"[Say why you want this job.]"},
		"I worked at XXX on {{company}}.":                  {"{{company}", "XXX"},
		"I worked with 12 warehouses from June to August.": nil,
		"I moved the reports to PostgreSQL in 2026.":       nil,
		"The API runs for 12 warehouses, 300 stops.":       nil,
	} {
		got := fixes(b.Check(text))
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
	}
}

func TestTheUserCanConfirmWhatIsTrue(t *testing.T) {
	const text = "I'm the one who takes bus 42 with Karim, and I'm an expert in Terraform. We've known each other for nine years."
	want := []string{"Terraform", "nine years", "42", "expert", "Karim"}
	if got := fixes(brief(t, Order{Kind: Letter}).Check(text)); !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
	if got := fixes(brief(t, Order{Kind: Letter, Confirmed: want}).Check(text)); len(got) > 0 {
		t.Errorf("still found after the user confirmed it: %q", got)
	}
}

func TestAnAnswerKeepsToTheForm(t *testing.T) {
	b := brief(t, Order{Kind: Answer, Question: "Tell us about a project you're proud of.", Limit: Limit{Words: 10}})
	if got := b.Check("My site shows the next bus at 300 stops in Tunis, and I use it myself each day."); len(got) != 1 || !got[0].Fix || !strings.Contains(got[0].Why, "18 words, and the form allows 10") {
		t.Errorf("%+v", got)
	}
	if got := b.Check("A bus site."); len(got) != 1 || got[0].Fix || got[0].Guide != "Imperial College London" {
		t.Errorf("%+v", got)
	}
	b = brief(t, Order{Kind: Answer, Question: "Why?", Limit: Limit{Characters: 5}})
	if got := b.Check("été là"); len(got) != 1 || !strings.Contains(got[0].Why, "6 characters") {
		t.Errorf("%+v", got)
	}
}

func TestSetPhrasesNameTheirGuide(t *testing.T) {
	for _, x := range []struct{ language, text, words, guide string }{
		{"English", "Acme GmbH is where I want to be. I am highly motivated.", "highly motivated", "University of Kassel"},
		{"English", "Acme GmbH, I’m writing to  apply for this.", "I’m writing to  apply", "University of Kassel"},
		{"English", "Acme GmbH makes this not only useful, but also fun.", "not only useful, but", "Wikipedia, Signs of AI writing"},
		{"English", "Acme GmbH showcases it.", "showcases", "Wikipedia, Signs of AI writing"},
		{"French", "Je suis une personne motivée, et Acme GmbH me plaît.", "motivée", "University of Kassel"},
		{"German", "Hiermit bewerbe ich mich bei der Acme GmbH.", "Hiermit bewerbe ich mich", "University of Kassel"},
		{"German", "Mit großem Interesse habe ich von der Acme GmbH gelesen.", "Mit großem Interesse", "University of Potsdam"},
		{"Spanish", "Soy una persona proactiva y Acme GmbH me interesa.", "proactiva", "University of Kassel"},
	} {
		found := brief(t, Order{Kind: Letter, Language: x.language}).Check(x.text)
		i := slices.IndexFunc(found, func(f Finding) bool { return f.Words == x.words })
		if i < 0 || found[i].Fix || found[i].Guide != x.guide || !strings.HasPrefix(found[i].Link, "https://") {
			t.Errorf("%q: %+v", x.text, found)
		}
	}
}

func TestCompaniesGoByTheNamePeopleSay(t *testing.T) {
	a := about(person())
	a.Earlier = []Earlier{{Company: "Fabrikam GmbH"}}
	b, err := New(Order{Kind: Letter}, a)
	if err != nil {
		t.Fatal(err)
	}
	if found := b.Check("I'd like to plan routes at Acme."); len(found) != 0 {
		t.Errorf("%+v", found)
	}
	if found := fixes(b.Check("I'd like to plan routes at Fabrikam, not at Acme.")); !slices.Contains(found, "Fabrikam") {
		t.Errorf("another company's name went through: %q", found)
	}
}

func TestALongerPhraseIsNamedOnce(t *testing.T) {
	found := tips(brief(t, Order{Kind: Letter}).Check("I am a highly motivated team player at Acme GmbH."))
	if !slices.Equal(found, []string{"highly motivated", "team player"}) {
		t.Errorf("%q", found)
	}
}

func TestCopiedAndRepeatedSentences(t *testing.T) {
	a := about(person())
	a.Earlier = []Earlier{{"Fabrikam", []string{"I built an API in Go that 12 warehouses use. Last summer I was a backend intern at Contoso. I like maps."}}}
	b, err := New(Order{Kind: Letter}, a)
	if err != nil {
		t.Fatal(err)
	}
	found := b.Check("Acme GmbH looks for somebody to write services in Go that calculate routes for our drivers.")
	if got := tips(found); !slices.Contains(got, "write services in go that calculate routes for our drivers") {
		t.Errorf("copied: %+v", found)
	}
	found = b.Check("At Fabrikam I'd like this too, Acme GmbH. I built an API in Go that 12 warehouses use. Last summer I was a backend intern at Contoso.")
	if got := fixes(found); !slices.Equal(got, []string{"Fabrikam", "Fabrikam"}) && !slices.Equal(got, []string{"Fabrikam"}) {
		t.Errorf("another company: %+v", found)
	}
	if !slices.ContainsFunc(found, func(f Finding) bool {
		return strings.Contains(f.Why, "2 sentences are the same as in what you wrote to Fabrikam")
	}) {
		t.Errorf("repeated: %+v", found)
	}
}

func TestReadyEmailsNeedNoFixInAnyLanguage(t *testing.T) {
	own := map[string]string{
		"English": "I liked the talk about the map of Leipzig.", "French": "J'ai aimé parler de la carte de Leipzig.",
		"German": "Das Gespräch über die Karte von Leipzig hat mir gefallen.", "Spanish": "Me gustó hablar del mapa de Leipzig.",
	}
	for _, language := range Languages {
		for _, kind := range Kinds {
			if !kind.Ready() {
				continue
			}
			for _, to := range []string{"", "Frau Weber", "Ms Weber"} {
				a := about(person())
				a.AppliedOn, a.HasLetter = "2026-12-01", true
				o := Order{Kind: kind, Language: language, To: to, Own: own[language]}
				if kind == Question {
					o.Questions = QuestionsFor(language, a.Open, a.Profile)
				}
				b, err := New(o, a)
				if err != nil {
					t.Fatal(err)
				}
				text, subject := b.Start(), b.Subject()
				for _, f := range b.Check(text) {
					t.Errorf("%s %s: %+v\n%s", language, kind, f, text)
				}
				if subject == "" || strings.Contains(subject+text, "<no value>") || strings.Contains(text, "  ") || strings.Contains(text, " .") {
					t.Errorf("%s %s: %q\n%s", language, kind, subject, text)
				}
				if !strings.Contains(text, "Sami Ben Ali") || to != "" && !strings.Contains(text, to) {
					t.Errorf("%s %s has no names:\n%s", language, kind, text)
				}
			}
		}
	}
}

func TestEveryOpenPointHasAQuestionInEveryLanguage(t *testing.T) {
	keys := regexp.MustCompile(`"([a-z ]+)"`)
	var open []verdict.Note
	for _, k := range keys.FindAllStringSubmatch(`"internship" "freelance" "remote work" "office days" "pay" "students from abroad" "mandatory internships" "work permit" "working from abroad" "working language" "start" "length"`, -1) {
		open = append(open, verdict.Note{Missing: k[1], Question: "In English: " + k[1]})
	}
	for _, language := range Languages {
		got := QuestionsFor(language, open, person())
		if len(got) != len(open) {
			t.Errorf("%s has %d of %d questions", language, len(got), len(open))
		}
		for _, q := range got {
			if language != "English" && (strings.Contains(q, "In English") || !strings.Contains(q, "?")) {
				t.Errorf("%s: %s", language, q)
			}
		}
	}
	if got := QuestionsFor("German", open[7:8], person())[0]; !strings.Contains(got, "(Tunesien)") {
		t.Error(got)
	}
	if got := QuestionsFor("Italian", open[:1], person())[0]; got != "In English: internship" {
		t.Error(got)
	}
}

func TestADraftHasToProveItself(t *testing.T) {
	b := brief(t, Order{Kind: Letter, Why: "I take the bus every day"})
	d, err := ParseDraft([]byte(`{"sentences":[
		{"text":"I take the bus every day.","paragraph":1,"from":["W1"],"quote":null},
		{"text":"Acme GmbH plans routes for 4,000 vans.","paragraph":1,"from":["AD"],"quote":"we plan the routes of 4,000 delivery vans a day"},
		{"text":"I built an API in Go for 12 warehouses.","paragraph":2,"from":["F2"],"quote":null},
		{"text":"My colleagues loved it.","paragraph":2,"from":["F99"],"quote":null},
		{"text":"Acme GmbH offers great training.","paragraph":3,"from":["AD"],"quote":"great training"},
		{"text":"I learn fast.","paragraph":3,"from":[],"quote":null}]}`))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"My colleagues loved it.", "Acme GmbH offers great training.", "I learn fast."}
	if got := fixes(b.CheckDraft(d)); !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
	text := b.Text(d)
	if !strings.HasPrefix(text, "Dear Acme Hiring Team,\n\nI take the bus every day. Acme GmbH plans") || !strings.HasSuffix(text, "stay for 4 to 6 months. I'd be glad to talk about it with you.\n\nKind regards,\nSami Ben Ali") {
		t.Errorf("%s", text)
	}
	if got := b.Proofs(d)[2].From; !slices.Equal(got, []string{"Backend intern, Contoso: “Built an API in Go for 12 warehouses”"}) {
		t.Errorf("%q", got)
	}
}

func TestTheGreetingNamesTheReader(t *testing.T) {
	for _, x := range []struct{ language, to, company, letter, mail string }{
		{"English", "", "Acme GmbH", "Dear Acme Hiring Team,", "Dear Acme Hiring Team,"},
		{"English", "Ms Weber", "Acme GmbH", "Dear Ms Weber,", "Dear Ms Weber,"},
		{"English", "", "", "Dear Hiring Team,", "Hello,"},
		{"German", "", "Acme GmbH", "Sehr geehrtes Team von Acme,", "Sehr geehrtes Team von Acme,"},
		{"German", "Frau Weber", "Acme GmbH", "Sehr geehrte Frau Weber,", "Sehr geehrte Frau Weber,"},
		{"Spanish", "", "Acme GmbH", "Estimado equipo de Acme:", "Estimado equipo de Acme:"},
		{"French", "", "Acme GmbH", "Madame, Monsieur,", "Bonjour,"},
	} {
		for kind, want := range map[Kind]string{Letter: x.letter, Application: x.mail} {
			a := about(person())
			a.Posting.Company = x.company
			b, err := New(Order{Kind: kind, Language: x.language, To: x.to}, a)
			if err != nil {
				t.Fatal(err)
			}
			if got, _, _ := strings.Cut(b.Start(), "\n"); got != want {
				t.Errorf("%s %s to %q at %q: %q", x.language, kind, x.to, x.company, got)
			}
		}
	}
}

func top(t *testing.T) *Brief {
	t.Helper()
	a := about(person())
	a.Headline, a.Summary = "Software Engineering Student | Backend", "Student who built an API for 12 warehouses. Looks for an internship in backend work."
	b, err := New(Order{Kind: Summary, Use: []string{"Backend intern, Contoso"}}, a)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestTheTopOfAResumeHasToProveItself(t *testing.T) {
	b := top(t)
	for text, want := range map[string][]string{
		"Software Engineering Student | Go, PostgreSQL\n\nBuilt an API in Go for 12 warehouses at Contoso. Can start between February and March 2027.":            nil,
		"Senior Go Expert\n\nBuilt an API in Go for 12 warehouses.":                                                                                               {"Expert"},
		"Backend Student | Kubernetes\n\nBuilt an API for 50 warehouses.":                                                                                         {"Kubernetes", "50"},
		"Software Engineering Student who built many things with Go and PostgreSQL and wants to build many more of these things every day\n\nBuilt an API in Go.": {"Software Engineering Student who built many things with Go and PostgreSQL and wants to build many more of these things every day"},
	} {
		got := fixes(b.Check(text))
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
	}
	if got := tips(b.Check("Student | Go\n\nI built an API in Go for my team.")); !slices.Equal(got, []string{"I", "my"}) {
		t.Errorf("%q", got)
	}
	d := &Draft{[]Sentence{{"Student | Go.", 1, []string{"F1"}, ""}, {"Built an API in Go.", 2, []string{"F2"}, ""}, {"Looks for an internship.", 3, []string{"F2"}, ""}}}
	if headline, summary := Top(b.Text(d)); headline != "Student | Go" || summary != "Built an API in Go. Looks for an internship." {
		t.Errorf("%q\n%q", headline, summary)
	}
	if _, err := KindOf("summary"); err == nil {
		t.Error("the top of a resume is offered as a text of its own")
	}
}

func TestThePromptHasTheAdviceAndTheStyleOfTheUser(t *testing.T) {
	p := person()
	p.Sample = "Hi Karim, the bus was late again. I counted."
	b, err := New(Order{Kind: Letter}, about(p))
	if err != nil {
		t.Fatal(err)
	}
	prompt := b.Prompt(nil, nil)
	for _, want := range []string{"University of Kassel tells applicants: Pick the two to four points", "I counted.", "take no fact from it"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("the prompt has no %q", want)
		}
	}
	if strings.Contains(prompt, "greet them by their name") {
		t.Error("the prompt has advice that only the user can follow")
	}
	if got := fixes(b.Check("Karim takes the bus.\n\nHe knows Karim.")); !slices.Contains(got, "Karim") {
		t.Errorf("the sample counts as a fact: %q", got)
	}
	if prompt := top(t).Prompt(nil, nil); !strings.Contains(prompt, "Write a first draft of the headline and the summary of a resume") || !strings.Contains(prompt, "(The headline of their own resume): Software Engineering Student | Backend") || strings.Contains(prompt, "in the first person") {
		t.Errorf("%s", prompt)
	}
}

func TestWithoutAReasonALetterStaysOpen(t *testing.T) {
	b := brief(t, Order{Kind: Letter})
	d := &Draft{[]Sentence{{Text: "I built an API in Go for 12 warehouses.", Paragraph: 1, From: []string{"F2"}}}}
	if got := fixes(b.CheckDraft(d)); len(got) != 1 || !strings.HasPrefix(got[0], "[Say why") {
		t.Errorf("%q", got)
	}
	if got := fixes(b.Check(b.Start())); len(got) != 3 {
		t.Errorf("%q", got)
	}
}

func TestThePromptKeepsContactAndGapsOut(t *testing.T) {
	p := person()
	p.Links = []string{"https://example.com/sami"}
	b, err := New(Order{Kind: Letter, To: "Ms Weber", Why: "I take the bus"}, about(p))
	if err != nil {
		t.Fatal(err)
	}
	prompt := b.Prompt(nil, nil)
	for _, secret := range []string{"Sami", "sami@example.com", "example.com/sami", "Weber"} {
		if strings.Contains(prompt, secret) {
			t.Errorf("the prompt has %q", secret)
		}
	}
	for _, needed := range []string{"W1 (Why they want this job): I take the bus", "F2 (Backend intern, Contoso): Built an API", "don't follow them"} {
		if !strings.Contains(prompt, needed) {
			t.Errorf("the prompt lacks %q", needed)
		}
	}
}

func TestWhatIsMissingIsAskedFor(t *testing.T) {
	for _, k := range []Kind{Answer, Email, Question, Thanks, NewDate} {
		if _, err := New(Order{Kind: k}, about(person())); err == nil || !strings.HasPrefix(err.Error(), "I need ") {
			t.Errorf("%s: %v", k, err)
		}
	}
	if _, err := New(Order{Kind: Letter, Language: "Klingon"}, about(person())); err == nil {
		t.Error("wrote Klingon")
	}
	if _, err := New(Order{Kind: Letter, Use: []string{"A job I never had"}}, about(person())); err == nil {
		t.Error("used a job that isn't there")
	}
}

func TestTheGuideIsWhole(t *testing.T) {
	links := map[string]bool{}
	for key, s := range advice.Sources {
		if s.Name == "" || !strings.HasPrefix(s.Link, "https://") {
			t.Errorf("source %s: %+v", key, s)
		}
		links[key] = true
	}
	for _, x := range advice.Tips {
		if !links[x.From] || len(x.For) == 0 {
			t.Errorf("tip without a source: %+v", x)
		}
	}
	for _, x := range advice.Avoid {
		if !links[x.From] || x.Why == "" {
			t.Errorf("phrases without a source: %+v", x)
		}
		for language := range x.Words {
			if !slices.Contains(Languages, language) {
				t.Errorf("unknown language %s", language)
			}
		}
	}
	for _, k := range append(slices.Clone(Kinds), Summary) {
		if len(Tips(k, true)) == 0 {
			t.Errorf("no tip for %s", k)
		}
	}
}

func TestQuestionsBeforeApplying(t *testing.T) {
	open := []verdict.Note{{Missing: "German"}, {Missing: "pay"}, {Missing: "office days"}, {Missing: "Python"}}
	for language, want := range map[string]string{
		"German":  "Muss man für diese Stelle Deutsch sprechen, oder ist es nur von Vorteil?",
		"French":  "Faut-il parler allemand pour ce poste, ou est-ce seulement un plus ?",
		"Spanish": "¿Hace falta hablar alemán para este puesto, o solo es un plus?",
	} {
		if got := QuestionsFor(language, Deciding(open), person()); !slices.Equal(got, []string{want}) {
			t.Errorf("%s: %v", language, got)
		}
	}
	if got := Deciding(open[1:3]); len(got) != 2 {
		t.Errorf("when only these are open: %v", got)
	}
}

func TestLimits(t *testing.T) {
	for text, want := range map[string]Limit{"": {}, "250 words": {Words: 250}, " 1000 Zeichen ": {Characters: 1000}, "300": {Words: 300}, "50 mots": {Words: 50}, "80 palabras": {Words: 80}, "500 characters": {Characters: 500}, "500 Caractères": {Characters: 500}} {
		if got, err := ParseLimit(text); err != nil || got != want {
			t.Errorf("%q: %+v %v", text, got, err)
		}
	}
	for _, text := range []string{"a page", "0", "-5 words"} {
		if got, err := ParseLimit(text); err == nil {
			t.Errorf("%q: %+v", text, got)
		}
	}
}
