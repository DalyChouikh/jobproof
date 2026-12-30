package verdict

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/DalyChouikh/jobproof/internal/facts"
	"github.com/DalyChouikh/jobproof/internal/place"
	"github.com/DalyChouikh/jobproof/internal/posting"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/reading"
)

var now = time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)

func student() *profile.Profile {
	return &profile.Profile{Looking: profile.Internship, Country: "TN", WorkIn: []string{"TN"}, Study: &profile.Study{School: "ISSAT Sousse", Country: "TN", Until: "2027"}, Mandatory: "yes",
		Start: profile.Start{From: "2027-02", To: "2027-04"}, Length: profile.Length{Min: 4, Max: 6}, Rules: profile.DefaultRules(),
		Languages: []profile.Language{{Name: "English", Level: "B2"}, {Name: "French", Level: "B1"}}, Places: []string{"DE", "EU"}}
}

func decide(t *testing.T, title, location, text, ai string) Result {
	t.Helper()
	p := &posting.Posting{Title: title, Location: location, Countries: place.Find(location), Text: text, Status: posting.Open, StatusProof: "test"}
	var r *reading.Reading
	var d []reading.Dropped
	if ai != "" {
		var err error
		if r, err = reading.Parse([]byte(ai)); err != nil {
			t.Fatal(err)
		}
		d = reading.Check(r, text, now)
	}
	return Decide(p, facts.Find(p, now), r, d, student(), now)
}

func TestVerdicts(t *testing.T) {
	const berlin = "Berlin, Germany"
	for _, tt := range []struct {
		name, title, location, text, ai string
		want                            Level
		check                           string // the row that decides
	}{
		{"fits", "Intern", berlin, "Good English skills. Duration: 6 months. Start: March 2027.", `{"languages":[{"name":"English","need":"required","quote":"Good English skills"}]}`, Can, ""},
		{"one of two languages", "Intern", berlin, "Good German and/or English skills.", `{"languages":[{"name":"German","need":"one_of","quote":"Good German and/or English skills"},{"name":"English","need":"one_of","quote":"Good German and/or English skills"}]}`, Can, ""},
		{"fluent English is fine with B2", "Intern", berlin, "Fluent English is a must.", `{"languages":[{"name":"English","level":"C1","need":"required","quote":"Fluent English is a must"}]}`, Can, ""},
		{"C1 written out is one level too high", "Intern", berlin, "English at C1 level is required.", `{"languages":[{"name":"English","level":"C1","need":"required","quote":"English at C1 level is required"}]}`, Ask, "Language"},
		{"German required", "Intern", berlin, "Fluent German is a must.", `{"languages":[{"name":"German","need":"required","quote":"Fluent German is a must"}]}`, Cant, "Language"},
		{"German only useful", "Intern", berlin, "German (B1), useful for talking to the team.", `{"languages":[{"name":"German","level":"B1","need":"unclear","quote":"German (B1), useful for"}]}`, Ask, "Language"},
		{"school in another country", "Intern", berlin, "You are enrolled at a university in Berlin or Brandenburg.", `{"enrolment":{"need":"specific_place","places":["Germany"],"quote":"enrolled at a university in Berlin or Brandenburg"}}`, Cant, "Studies"},
		{"working student from abroad", "Working Student Backend", berlin, "You are enrolled in Computer Science.", `{"enrolment":{"need":"any_school","quote":"You are enrolled in Computer Science"}}`, Ask, "Studies"},
		{"no sponsorship", "Intern", berlin, "We can't sponsor visas.", `{"right_to_work":{"need":"must_have_already","quote":"We can't sponsor visas"}}`, Cant, "Right to work"},
		{"starts far outside", "Intern", berlin, "Start date: 1 September 2027.", `{"start":{"from":"2027-09","to":"2027-09","quote":"Start date: 1 September 2027"}}`, Cant, "Start"},
		{"starts one month outside", "Intern", berlin, "Start date: 1 May 2027.", `{"start":{"from":"2027-05","to":"2027-05","quote":"Start date: 1 May 2027"}}`, Ask, "Start"},
		{"too long", "Intern", berlin, "12-month internship.", `{"length":{"min":12,"max":12,"quote":"12-month internship"}}`, Cant, "Length"},
		{"at home", "Intern", "Sousse", "Nous parlons anglais. Good English skills.", `{"languages":[{"name":"English","need":"required","quote":"Good English skills"}]}`, Can, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := decide(t, tt.title, tt.location, tt.text, tt.ai)
			if len(r.Dropped) > 0 {
				t.Fatalf("dropped: %+v", r.Dropped)
			}
			if r.Verdict != tt.want {
				t.Fatalf("got %s, want %s: %+v", r.Verdict, tt.want, r.Rows)
			}
			if tt.check != "" {
				for _, x := range r.Rows {
					if x.Level == tt.want && x.Check != tt.check {
						t.Errorf("decided by %s, want %s", x.Check, tt.check)
					}
				}
			}
		})
	}
}

// A gap in the profile says nothing about the user, so it can't refuse a job.
func TestAnIncompleteProfileNeverMeansCant(t *testing.T) {
	now := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	const text = "English for written work. You are enrolled at a university in Berlin. Start date: 1 March 2027. 6-month internship."
	full := func() *profile.Profile {
		return &profile.Profile{Looking: profile.Internship, Country: "DE", WorkIn: []string{"DE"}, Study: &profile.Study{Country: "DE"},
			Start: profile.Start{From: "2027-02", To: "2027-04"}, Length: profile.Length{Min: 4, Max: 6}, Languages: []profile.Language{{Name: "English", Level: "B2"}}, Rules: profile.DefaultRules()}
	}
	for name, tt := range map[string]struct {
		change func(*profile.Profile)
		want   Level
	}{
		"complete":          {func(*profile.Profile) {}, Can},
		"no languages":      {func(u *profile.Profile) { u.Languages = nil }, Ask},
		"English forgotten": {func(u *profile.Profile) { u.Languages = []profile.Language{{Name: "French", Level: "B1"}} }, Ask},
		"no level":          {func(u *profile.Profile) { u.Languages[0].Level = "" }, Ask},
		"no school":         {func(u *profile.Profile) { u.Study = nil }, Ask},
		"no last start":     {func(u *profile.Profile) { u.Start.To = "" }, Can},
		"no longest stay":   {func(u *profile.Profile) { u.Length.Max = 0 }, Can},
	} {
		u := full()
		tt.change(u)
		p := &posting.Posting{Title: "Intern", Status: posting.Open, Location: "Berlin", Countries: []string{"DE"}, Text: text}
		ai := &reading.Reading{
			Languages: []reading.Language{{Name: "English", Need: facts.Required, Quote: "English for written work."}},
			Enrolment: &reading.Enrolment{Need: "specific_place", Places: []string{"DE"}, Quote: "enrolled at a university in Berlin"},
			Start:     &reading.Start{From: "2027-03", To: "2027-03", Quote: "Start date: 1 March 2027"},
			Length:    &reading.Length{Min: 6, Max: 6, Quote: "6-month internship"},
		}
		if r := Decide(p, facts.Find(p, now), ai, nil, u, now); r.Verdict != tt.want {
			t.Errorf("%s: got %s, want %s: %+v", name, r.Verdict, tt.want, r.Rows)
		}
	}
}

func TestCantAlwaysHasProof(t *testing.T) {
	r := decide(t, "Intern", "Berlin, Germany", "Fluent German is a must. 12-month internship.", `{"languages":[{"name":"German","need":"required","quote":"Fluent German is a must"}]}`)
	for _, x := range r.Rows {
		if x.Level == Cant && x.Quote == "" {
			t.Errorf("no proof for %+v", x)
		}
	}
}

// The quick check may say no only for dates, length and closed jobs.
func TestQuickCheckIsCareful(t *testing.T) {
	for text, want := range map[string]Level{
		"Fluent German is a must.":                             Ask,
		"You are enrolled at a university in Berlin.":          Ask,
		"We can't sponsor visas.":                              Ask,
		"Start date: 1 September 2027.":                        Cant,
		"Good English skills. Duration: 6 months. Start: ASAP": Ask,
	} {
		if r := decide(t, "Intern", "Berlin, Germany", text, ""); r.Verdict != want || !r.Quick {
			t.Errorf("%s: %s, want %s", text, r.Verdict, want)
		}
	}
}

func TestAIOverlooksASentence(t *testing.T) {
	for text, check := range map[string]string{
		"Fluent German is a must.":                    "Language",
		"You are enrolled at a university in Berlin.": "Studies",
		"You need a valid work permit.":               "Right to work",
	} {
		r := decide(t, "Intern", "Berlin, Germany", text, `{"area":"backend"}`)
		found := false
		for _, x := range r.Rows {
			found = found || (x.Check == check && x.Level == Ask && strings.Contains(x.Why, "AI didn't mention"))
		}
		if r.Verdict != Ask || !found {
			t.Errorf("%s: %s %+v", text, r.Verdict, r.Rows)
		}
	}
}

func TestAIAndRulesDisagreeOnNumbers(t *testing.T) {
	text := "Duration: 12 months. The first 6 months are in Berlin."
	r := decide(t, "Intern", "Berlin, Germany", text, `{"length":{"min":6,"max":6,"quote":"The first 6 months"}}`)
	if r.Verdict != Ask {
		t.Errorf("got %s: %+v", r.Verdict, r.Rows)
	}
}

func TestMissingInformationIsANote(t *testing.T) {
	r := decide(t, "Intern", "Berlin, Germany", "Good English skills.", "")
	if r.Verdict != Can || len(r.Notes) < 3 {
		t.Errorf("%s, notes %+v", r.Verdict, r.Notes)
	}
}

func TestGoodToKnowNeverChangesTheVerdict(t *testing.T) {
	const ad = "Good English skills. Duration: 6 months. Start: March 2027."
	const extra = "\nYou join our on-call rotation.\nWillingness to travel up to 80% of the time.\nA driving licence is required.\nPlease send a cover letter."
	plain, full := decide(t, "Intern", "Berlin, Germany", ad, ""), decide(t, "Intern", "Berlin, Germany", ad+extra, "")
	if len(plain.GoodToKnow) != 0 || len(full.GoodToKnow) != 4 {
		t.Errorf("%+v, %+v", plain.GoodToKnow, full.GoodToKnow)
	}
	full.GoodToKnow = nil
	if !reflect.DeepEqual(plain, full) {
		t.Errorf("%+v\n%+v", plain, full)
	}
	if r := decide(t, "Intern", "Berlin, Germany", "12-month internship."+extra, `{"length":{"min":12,"max":12,"quote":"12-month internship"}}`); r.Verdict != Cant || r.GoodToKnow != nil {
		t.Errorf("nobody applies there: %+v", r)
	}
}

func TestClosedEndsTheCheck(t *testing.T) {
	p := &posting.Posting{Text: "Fluent German is a must.", Status: posting.Closed, StatusProof: "gone"}
	r := Decide(p, facts.Find(p, now), nil, nil, student(), now)
	if r.Verdict != Cant || len(r.Rows) != 1 {
		t.Errorf("%+v", r)
	}
}
