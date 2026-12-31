package verdict

import (
	"strings"
	"testing"

	"github.com/DalyChouikh/jobproof/internal/career"
	"github.com/DalyChouikh/jobproof/internal/facts"
	"github.com/DalyChouikh/jobproof/internal/posting"
	"github.com/DalyChouikh/jobproof/internal/profile"
)

func row(r Result, check string) Row {
	for _, x := range r.Rows {
		if x.Check == check {
			return x
		}
	}
	return Row{}
}

func judge(u *profile.Profile, p posting.Posting) Result {
	p.Status = posting.Open
	return Decide(&p, facts.Find(&p, now), nil, nil, u, now)
}

func TestKindOfJob(t *testing.T) {
	for _, x := range []struct {
		looking, title, employment, text string
		want                             Level
		says                             string
	}{
		{profile.Internship, "Senior Data Engineer", "Permanent", "You build pipelines.", Cant, "a senior role and a permanent job, and nothing in it speaks of an internship"},
		{profile.Internship, "Data Engineer", "", "Contrat : CDI. Vous avez 5 ans d'expérience.", Cant, "a permanent job and a job for people with 5 years"},
		{profile.Internship, "Senior Data Engineer", "", "You build pipelines.", Ask, "It looks like a senior role"},
		{profile.Internship, "Senior Data Engineer", "Permanent", "We also offer an internship in this team.", Ask, "Only this sentence speaks of an internship"},
		{profile.Internship, "Data Engineer", "Full-time", "You build pipelines.", Ask, "Nothing in it says that it's an internship"},
		{profile.Internship, "Data Engineer Intern", "Permanent", "You build pipelines.", "", ""},
		{profile.Internship, "Ingénieur data (PFE)", "", "Vous construisez des pipelines.", "", ""},
		{profile.Job, "Data Engineer Intern", "", "You build pipelines.", Ask, "It's for interns or students"},
		{profile.Job, "Data Engineer", "Permanent", "You build pipelines.", "", ""},
		{profile.Freelance, "Data Engineer", "Freelance", "You build pipelines.", Can, "freelance or contract"},
		{profile.Freelance, "Data Engineer", "Permanent", "You build pipelines.", Ask, "It's a permanent job"},
	} {
		u := student()
		u.Looking = x.looking
		got := row(judge(u, posting.Posting{Title: x.title, Employment: x.employment, Text: x.text}), kindOfJob)
		if got.Level != x.want || !strings.Contains(got.Why, x.says) || got.Level == Cant && got.Quote == "" {
			t.Errorf("%s, looking for %s: %+v, want %s %q", x.title, x.looking, got, x.want, x.says)
		}
	}
}

func TestExperience(t *testing.T) {
	job := func(from, to career.Date) []career.Entry {
		return []career.Entry{{Kind: career.Job, From: from, To: to}}
	}
	for _, x := range []struct {
		career []career.Entry
		want   Level
		says   string
	}{
		{nil, Ask, "your profile has no job with dates"},
		{job("2026-06", "2026-08"), Ask, "add up to 3 months"},
		{job("2023-01", "2026-01"), Can, "It asks for 3 years of experience; the jobs in your profile add up to 3 years and 1 month"},
		{job("2023", "2026"), Ask, "yours is between 2 years"},
	} {
		u := student()
		u.Looking, u.Career = profile.Job, x.career
		r := judge(u, posting.Posting{Title: "Data Engineer", Text: "3+ years of experience with data. Good English skills."})
		if got := row(r, experience); got.Level != x.want || !strings.Contains(got.Why, x.says) || got.Quote == "" {
			t.Errorf("%+v, want %s %q", got, x.want, x.says)
		}
	}
}

func TestDegree(t *testing.T) {
	for _, x := range []struct {
		mine, text string
		want       Level
		says       string
	}{
		{"master", "You have a Bachelor's degree or a Master's degree.", Can, "Bachelor or licence. Yours: Master or engineering degree"},
		{"bachelor", "You are pursuing a PhD.", Ask, "PhD. Yours is lower: Bachelor or licence"},
		{"none", "Bachelor's degree or equivalent experience.", Ask, "You have none. An equivalent is enough, too"},
		{"", "Bachelor's degree required.", Ask, "Your profile doesn't say which one you have"},
		{"master", "You like to learn.", "", ""},
	} {
		u := student()
		u.Degree = x.mine
		got := row(judge(u, posting.Posting{Title: "Data Intern", Text: x.text}), degree)
		if got.Level != x.want || !strings.Contains(got.Why, x.says) {
			t.Errorf("%q with %q: %+v, want %s %q", x.text, x.mine, got, x.want, x.says)
		}
	}
}

func TestGraduation(t *testing.T) {
	for text, want := range map[string]Level{
		"You graduate between December 2026 and June 2027.": Ask, // it may be September
		"You graduate between June 2026 and June 2028.":     Can,
		"You graduate in 2027.":                             Can,
		"Expected graduation in 2028 or later.":             Ask,
		"Expected graduation in 2026 or later.":             Can,
		"Class of 2026.":                                    Ask,
		"You start in 2027.":                                "",
	} {
		if got := row(judge(student(), posting.Posting{Title: "Intern", Text: text}), graduation); got.Level != want {
			t.Errorf("%q: %+v, want %q", text, got, want)
		}
	}
}

func TestWorkThatIsNeverWanted(t *testing.T) {
	u := student()
	u.Rules.NeverAreas = []string{"security"}
	const text = "You follow security best practices."
	if got := judge(u, posting.Posting{Title: "Backend Intern", Company: "Contoso Security", Text: text}).Warnings; len(got) != 0 {
		t.Errorf("%v", got)
	}
	if got := judge(u, posting.Posting{Title: "Cloud Security Intern", Text: text}).Warnings; len(got) != 1 || got[0] != "Its title names Security, which you don't want" {
		t.Errorf("%v", got)
	}
}

func TestNeverMatchesWholeWords(t *testing.T) {
	u := student()
	u.Rules.Never = []string{"Meta", "C++"}
	for text, want := range map[string]int{"You manage metadata.": 0, "You work at Meta, in Paris.": 1, "You write C++.": 1} {
		if got := judge(u, posting.Posting{Title: "Intern", Text: text}).Warnings; len(got) != want {
			t.Errorf("%q: %v", text, got)
		}
	}
}
