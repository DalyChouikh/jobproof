package reading

import (
	"strings"
	"testing"
	"time"

	"github.com/DalyChouikh/jobproof/internal/facts"
)

var now = time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)

const ad = `We're looking for an intern.
Good German and/or English skills.
You’re enrolled at a university in Berlin.
Start: February 2027, for six months.
You get 1,200 euros gross monthly, and two days at home each week.
We can't sponsor visas.`

func TestCheck(t *testing.T) {
	for _, tt := range []struct{ name, json, dropped string }{
		{"all true", `{"languages":[{"name":"German","need":"one_of","quote":"Good German and/or English skills"}],"enrolment":{"need":"specific_place","places":["Germany"],"quote":"you're enrolled at a university in Berlin"},"start":{"from":"2027-02","quote":"Start: February 2027"},"length":{"min":6,"max":6,"quote":"for six months"},"right_to_work":{"need":"must_have_already","quote":"We can't sponsor visas."}}`, ""},
		{"invented quote", `{"languages":[{"name":"German","need":"required","quote":"Fluent German is a must"}]}`, "isn't in the posting"},
		{"true quote, wrong claim", `{"languages":[{"name":"French","need":"required","quote":"Good German and/or English skills"}]}`, "doesn't mention French"},
		{"wrong number", `{"length":{"min":3,"max":3,"quote":"for six months"}}`, "that number of months"},
		{"wrong month", `{"start":{"from":"2027-05","quote":"Start: February 2027"}}`, "that start"},
		{"place not in the quote", `{"enrolment":{"need":"specific_place","places":["France"],"quote":"You’re enrolled at a university in Berlin"}}`, "doesn't name that place"},
		{"one word", `{"languages":[{"name":"German","need":"required","quote":"German"}]}`, "too short"},
		{"no quote", `{"right_to_work":{"need":"company_helps","quote":""}}`, "no quote"},
		{"pay", `{"pay":{"quote":"You get 1,200 euros gross monthly"}}`, ""},
		{"pay without an amount", `{"pay":{"quote":"Good German and/or English skills"}}`, "an amount of pay"},
		{"office", `{"office":{"place":"hybrid","days":3,"quote":"two days at home each week"}}`, ""},
		{"office, wrong number", `{"office":{"place":"hybrid","days":4,"quote":"two days at home each week"}}`, "that many days"},
		{"office, remote with days", `{"office":{"place":"remote","days":3,"quote":"two days at home each week"}}`, "days that don't fit"},
		{"office, other subject", `{"office":{"place":"onsite","days":0,"quote":"We can't sponsor visas."}}`, "where the work is done"},
		{"office, unknown place", `{"office":{"place":"moon","days":0,"quote":"two days at home each week"}}`, "unknown place"},
		{"unknown word", `{"right_to_work":{"need":"maybe","quote":"We can't sponsor visas."}}`, "unknown need"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r, err := Parse([]byte(tt.json))
			if err != nil {
				t.Fatal(err)
			}
			d := Check(r, ad, now)
			switch {
			case tt.dropped == "" && len(d) > 0:
				t.Errorf("dropped a true claim: %+v", d)
			case tt.dropped != "" && (len(d) != 1 || !strings.Contains(d[0].Why, tt.dropped)):
				t.Errorf("got %+v, want %q", d, tt.dropped)
			case tt.dropped != "" && (len(r.Languages) > 0 || r.Length != nil || r.Start != nil || r.Enrolment != nil || r.RightToWork != nil || r.Pay != nil || r.Office != nil):
				t.Error("the dropped claim is still there")
			}
		})
	}
}

func TestParse(t *testing.T) {
	if _, err := Parse([]byte("Here it is:\n```json\n{\"area\":null}\n```")); err != nil {
		t.Error("a Markdown fence must not matter:", err)
	}
	if _, err := Parse([]byte(`{"verdict":"can_apply"}`)); err == nil {
		t.Error("the AI must not be able to send a verdict")
	}
	if r, err := Parse([]byte(`{"area":"ai","salary":"1,400 EUR"}`)); err != nil || r.Area == nil || len(Check(r, ad, now)) != 1 {
		t.Error("something extra must not cost a second try:", err)
	}
}

func TestSkillsLevelAndKindNeedProof(t *testing.T) {
	const ad = `Data Engineer
This 6-month internship is in our data team.
- K8s
You know Python or Java. We also use Scala in another team.
At least 2 years of experience with C++.
A Bachelor's degree or equivalent experience.
You will work on backend services.`
	for claim, dropped := range map[string]string{
		`{"skills":[{"any_of":["Kubernetes"],"need":"required","quote":"K8s"}]}`:                            "",
		`{"skills":[{"any_of":["Python","Java"],"need":"required","quote":"You know Python or Java"}]}`:     "",
		`{"skills":[{"any_of":["Python","Go"],"need":"required","quote":"You know Python or Java"}]}`:       "doesn't mention every skill",
		`{"skills":[{"any_of":["C"],"need":"required","quote":"experience with C++"}]}`:                     "doesn't mention every skill",
		`{"skills":[{"any_of":["Rust"],"need":"required","quote":"You know Rust"}]}`:                        "isn't in the posting",
		`{"skills":[{"any_of":[],"need":"required","quote":"You know Python"}]}`:                            "doesn't mention every skill",
		`{"skills":[{"any_of":["Java"],"need":"maybe","quote":"You know Python or Java"}]}`:                 "unknown need",
		`{"experience":{"years":2,"quote":"At least 2 years of experience"}}`:                               "",
		`{"experience":{"years":5,"quote":"At least 2 years of experience"}}`:                               "that number of years",
		`{"experience":{"years":6,"quote":"This 6-month internship"}}`:                                      "that number of years",
		`{"degree":{"lowest":"bachelor","or_experience":true,"quote":"A Bachelor's degree or equivalent"}}`: "",
		`{"degree":{"lowest":"master","or_experience":false,"quote":"A Bachelor's degree"}}`:                "that degree",
		`{"kind":{"is":"internship","quote":"This 6-month internship"}}`:                                    "",
		`{"kind":{"is":"permanent","quote":"This 6-month internship"}}`:                                     "permanent",
		`{"area":{"is":"backend","quote":"backend services"}}`:                                              "",
		`{"area":{"is":"mobile","quote":"backend services"}}`:                                               "that kind of work",
		`{"area":"backend"}`: "no quote",
	} {
		r, err := Parse([]byte(claim))
		if err != nil {
			t.Fatal(err)
		}
		d := Check(r, ad, now)
		if dropped == "" && len(d) > 0 || dropped != "" && (len(d) != 1 || !strings.Contains(d[0].Why, dropped)) {
			t.Errorf("%s: %+v, want %q", claim, d, dropped)
		}
	}
}

func TestIntoKeepsWhatTheAIOverlooked(t *testing.T) {
	f := facts.Facts{Senior: true, SkillNeeds: []facts.SkillNeed{{AnyOf: []string{"Go"}}, {AnyOf: []string{"Scala"}}}, Experience: &facts.Experience{Years: 3, Quote: "3 years of experience"}}
	r := &Reading{Kind: &Kind{Is: facts.Intern, Quote: "with our interns"}, Skills: []Skill{{[]string{"Scala"}, notAsked, "Scala in another team"}, {[]string{"Python"}, "plus", "Python is a plus"}}}
	got := r.Into(f)
	if len(got.SkillNeeds) != 2 || got.SkillNeeds[0].AnyOf[0] != "Python" || !got.SkillNeeds[0].Plus || got.SkillNeeds[1].AnyOf[0] != "Go" {
		t.Errorf("%+v", got.SkillNeeds)
	}
	if got.Internship || got.Experience.Years != 3 {
		t.Errorf("an AI can't turn a senior job into an internship: %+v", got)
	}
	if got := (*Reading)(nil).Into(f); len(got.SkillNeeds) != 2 {
		t.Error("a quick check has no reading")
	}
}

func TestPayAndOfficeReachTheFacts(t *testing.T) {
	r, err := Parse([]byte(`{"pay":{"quote":"You get 1,200 euros gross monthly"},"office":{"place":"hybrid","days":2,"quote":"two days at home each week"}}`))
	if err != nil || len(Check(r, ad, now)) != 0 {
		t.Fatal(err)
	}
	f := r.Into(facts.Facts{})
	if len(f.Pay) != 1 || f.Pay[0].String() != "€1,200 a month" || f.Office == nil || f.Office.Days != 3 {
		t.Errorf("the numbers must come from the ad's words, not from the AI: %+v %+v", f.Pay, f.Office)
	}
}
