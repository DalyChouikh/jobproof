package facts

import (
	"testing"

	"github.com/DalyChouikh/jobproof/internal/posting"
)

func TestYears(t *testing.T) {
	if x := Find(&posting.Posting{Title: "Engineer", Text: "A Bachelor's with 8+ years of experience, or a PhD with 3+ years."}, now).Experience; x.Years != 3 || x.Most != 8 {
		t.Errorf("it depends on the degree: %+v", x)
	}
	for text, want := range map[string]int{
		"5+ years of experience within automotive development.":                                 5,
		"At least 3 years' professional experience with Go.":                                    3,
		"3-5 years of experience in software development.":                                      3,
		"Master's degree with 7+ years of experience, or PhD with 3+ years of experience.":      3,
		"You bring two years of hands-on experience.":                                           2,
		"Vous avez au moins 3 ans d'expérience en développement.":                               3,
		"Mindestens 2 Jahre Berufserfahrung.":                                                   2,
		"We have more than 20 years of experience in robotics.":                                 0,
		"Our company looks back on 15 years of experience.":                                     0,
		"You don't need to be a 10-year veteran, no experience required after 2 years.":         0,
		"The contract lasts 2 years.":                                                           0,
		"3 years of experience with Rust is a plus.":                                            0,
		"Nice to have:\n- 4 years of experience with Kafka":                                     0,
		"What you bring\n- 2+ years of experience\nNice to have:\n- 4 years of experience in C": 2,
		"5 years of experience in development, ideally in a bank.":                              5,
		"A seasoned technical leader with 10+ years of experience.":                             10,
		"4+ years building and running production services.":                                    4,
		"Proficient in Go, ideally with 5+ years building production services.":                 0,
		"Idealerweise 3 Jahre Berufserfahrung.":                                                 0,
	} {
		got := 0
		if x := Find(&posting.Posting{Title: "Engineer", Text: text}, now).Experience; x != nil {
			got = x.Years
		}
		if got != want {
			t.Errorf("%q: %d years, want %d", text, got, want)
		}
	}
}

func TestSeveralYears(t *testing.T) {
	for text, want := range map[string]bool{
		"Several years of experience in embedded development.":                                     true,
		"Several years of professional experience (ideally 4+) in Rust.":                           true,
		"Mehrjährige Berufserfahrung in der Softwareentwicklung, idealerweise in einer Bank":       true,
		"Du hast langjährige Erfahrung mit Linux.":                                                 true,
		"Vous avez plusieurs années d'expérience en développement.":                                true,
		"Mehrjährige Erfahrung mit Kafka ist von Vorteil":                                          false,
		"Idealerweise mehrjährige Berufserfahrung":                                                 false,
		"Wir haben langjährige Erfahrung in der Beratung.":                                         false,
		"Die Contoso GmbH ist ein Dienstleister mit langjähriger Erfahrung im Maschinenbau.":       false,
		"Our team has many years of experience in robotics.":                                       false,
		"Several years of experience in embedded development.\nAt least 2 years' experience in C.": false,
	} {
		x := Find(&posting.Posting{Title: "Engineer", Text: text}, now).Experience
		if got := x != nil && x.Several; got != want {
			t.Errorf("%q: %+v", text, x)
		}
	}
}

func TestDegree(t *testing.T) {
	for text, want := range map[string]Degree{
		"Bachelor's or Master's degree in Computer Science.":                     {Lowest: "bachelor"},
		"MS or PhD in Robotics, or equivalent experience.":                       {Lowest: "master", Equal: true},
		"You are pursuing a PhD in machine learning.":                            {Lowest: "phd"},
		"Abgeschlossenes Studium (M.Sc.) der Informatik.":                        {Lowest: "master"},
		"Étudiant en école d'ingénieur, bac +5.":                                 {Lowest: "master"},
		"BS, MS, or PhD degree in computer science.":                             {Lowest: "bachelor"},
		"BS / MS in Computer Science and/or 10+ years of experience.":            {Lowest: "bachelor", Equal: true},
		"MS, PhD or similar.":                                                    {Lowest: "master", Equal: true},
		"BA/BS degree required, MBA preferred.":                                  {Lowest: "bachelor"},
		"PhD preferred.":                                                         {},
		"Our team has three PhDs and a dog.":                                     {},
		"A Master's degree is a plus.":                                           {},
		"You master the art of simple code.":                                     {},
		"Bachelor's degree required, Master's preferred. You like people a lot.": {Lowest: "bachelor"},
	} {
		got := Degree{}
		if d := Find(&posting.Posting{Title: "Engineer", Text: text}, now).Degree; d != nil {
			got = Degree{Lowest: d.Lowest, Equal: d.Equal}
		}
		if got != want {
			t.Errorf("%q: %+v, want %+v", text, got, want)
		}
	}
}

func TestGraduation(t *testing.T) {
	for text, want := range map[string][2]int{
		"Graduating between December 2026 and June 2027.":  {2026, 2027},
		"Expected graduation in 2027 or later.":            {2027, 0},
		"Class of 2027.":                                   {2027, 2027},
		"The internship starts in June 2027.":              {},
		"Graduates since 2020 have joined us, until 2029.": {},
	} {
		got := [2]int{}
		if g := Find(&posting.Posting{Title: "Intern", Text: text}, now).Graduation; g != nil {
			got = [2]int{g.From, g.To}
		}
		if got != want {
			t.Errorf("%q: %v, want %v", text, got, want)
		}
	}
}

func TestKindOfJob(t *testing.T) {
	for _, x := range []struct {
		title, employment, text                   string
		intern, senior, permanent, mentionsIntern bool
	}{
		{"Senior Data Engineer", "Permanent", "You build pipelines.", false, true, true, false},
		{"(Senior) Data Engineer", "Full-time", "You build pipelines.", false, false, false, false},
		{"Junior or Senior Developer", "", "Contrat : CDI", false, false, true, false},
		{"Backend Intern", "Internship", "You build things.", true, false, false, false},
		{"Data Engineer", "", "This internship lasts 6 months.", false, false, false, true},
		{"Tech Lead", "", "An early-stage startup.", false, true, false, true},
	} {
		f := Find(&posting.Posting{Title: x.title, Employment: x.employment, Text: x.text}, now)
		if f.Internship != x.intern || f.Senior != x.senior || (f.Permanent != "") != x.permanent || (f.InternQuote != "") != x.mentionsIntern {
			t.Errorf("%s: %+v", x.title, f)
		}
	}
}
