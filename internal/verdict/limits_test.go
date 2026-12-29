package verdict

import (
	"testing"

	"github.com/DalyChouikh/jobproof/internal/facts"
	"github.com/DalyChouikh/jobproof/internal/posting"
	"github.com/DalyChouikh/jobproof/internal/profile"
)

func TestJobsForPeopleOfOnePlace(t *testing.T) {
	remote := func(text string, countries ...string) *posting.Posting {
		return &posting.Posting{Title: "Intern", Source: "Himalayas", Countries: countries, Remote: true, OnlyFrom: true, Text: text, Status: posting.Open}
	}
	const listed = "Himalayas lists it only for people in Germany"
	for _, tt := range []struct {
		name string
		job  *posting.Posting
		want Level
		why  string
	}{
		{"only listed elsewhere", remote("You write Go.", "DE"), Ask, listed},
		{"listed at home too", remote("You write Go.", "DE", "TN"), Can, "You can already work in Tunisia"},
		{"the ad offers help", remote("We offer visa sponsorship.", "DE"), Can, "The company helps people who come from abroad"},
		{"the ad's own sentence comes first", remote("You need a valid work permit for Germany.", "DE"), Ask, "Read this sentence about permits or living there"},
	} {
		r := Decide(tt.job, facts.Find(tt.job, now), nil, nil, student(), now)
		if x := row(r, "Right to work"); x.Level != tt.want || x.Why != tt.why {
			t.Errorf("%s: %+v", tt.name, x)
		}
	}
}

func TestRemoteJobsForAnotherPartOfTheWorld(t *testing.T) {
	for location, want := range map[string]Level{"Remote, APAC": Ask, "Remote, EMEA": "", "Remote, Global": ""} {
		job := &posting.Posting{Title: "Intern", Location: location, Remote: true, Text: "You write Go.", Status: posting.Open}
		if x := row(Decide(job, facts.Find(job, now), nil, nil, student(), now), "Right to work"); x.Level != want {
			t.Errorf("%s: %+v", location, x)
		}
	}
}

func TestAStartWithoutAYearNeverMeansCantIfOneYearFits(t *testing.T) {
	for _, tt := range []struct {
		posted, text string
		want         Level
	}{
		{"2026-07-01", "Available from October onwards for 6 months.", Can},
		{"", "Available from October onwards for 6 months.", Ask},
		{"", "Available from October 2027 onwards for 6 months.", Cant},
		{"", "The internship starts in October.", Cant},
	} {
		job := &posting.Posting{Title: "Intern", PostedOn: tt.posted, Text: tt.text, Status: posting.Open}
		if x := row(Decide(job, facts.Find(job, now), nil, nil, student(), now), "Start"); x.Level != tt.want {
			t.Errorf("%s, posted on %q: %+v", tt.text, tt.posted, x)
		}
	}
}

func TestSeveralYearsOfExperience(t *testing.T) {
	const text = "Mehrjährige Berufserfahrung in der Softwareentwicklung."
	job := &posting.Posting{Title: "Engineer", Text: text, Status: posting.Open}
	u := student()
	u.Looking = profile.Job
	x := row(Decide(job, facts.Find(job, now), nil, nil, u, now), "Experience")
	if x.Level != Ask || x.Quote != text || x.Why != "It asks for several years of experience; your profile has no job with dates" {
		t.Errorf("%+v", x)
	}
}

func TestJobsForOneSchool(t *testing.T) {
	job := &posting.Posting{Title: "Software Engineer Internship for XYZ Students", Countries: []string{"DE"}, Text: "You write Go.", Status: posting.Open}
	for school, want := range map[string]Level{"ISSAT Sousse": Ask, "XYZ Institute": Can} {
		u := student()
		u.Study = &profile.Study{School: school, Country: "TN", Until: "2027"}
		r := Decide(job, facts.Find(job, now), nil, nil, u, now)
		if x := row(r, "Studies"); (x.Level == Ask) != (want == Ask) {
			t.Errorf("%s: %+v", school, x)
		}
	}
}
