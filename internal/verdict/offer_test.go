package verdict

import (
	"strings"
	"testing"

	"github.com/DalyChouikh/jobproof/internal/pay"
	"github.com/DalyChouikh/jobproof/internal/posting"
)

func asks(r Result, about string) string {
	for _, n := range r.Notes {
		if n.Missing == about {
			return n.Question
		}
	}
	return ""
}

func TestOfficeDays(t *testing.T) {
	for _, x := range []struct {
		most  int
		text  string
		label posting.Workplace
		want  Level
		says  string
		asks  string
	}{
		{3, "You work 3 days a week in the office.", "", Can, "3 days a week in the office; you said at most 3", ""},
		{2, "You work 3 days a week in the office.", "", Ask, "3 days a week in the office; you said at most 2", "Would 2 days a week in the office be possible?"},
		{1, "This role is 100% on-site.", "", Ask, "5 days a week", "Would 1 day a week in the office be possible?"},
		{0, "You work 3 days a week in the office.", "", Ask, "you want only remote work", askRemote},
		{0, "This is a fully remote role.", "", Can, "from home", ""},
		{0, "You build pipelines.", "", "", "", askRemote},
		{3, "You build pipelines.", "", "", "", ""},
		{3, "You build pipelines.", posting.Hybrid, "", "", "How many days a week"},
		{3, "You build pipelines.", posting.OnSite, Ask, "It's on site", "Would 3 days"},
		{5, "You build pipelines.", posting.OnSite, Can, "any number of days is fine", ""},
		{0, "You build pipelines.", posting.Hybrid, Ask, "you want only remote work", askRemote},
	} {
		u := student()
		u.Office = &x.most
		r := judge(u, posting.Posting{Title: "Data Engineer Intern", Text: x.text, Workplace: x.label})
		got := row(r, officeCheck)
		question := asks(r, "office days") + asks(r, "remote work")
		if got.Level != x.want || !strings.Contains(got.Why, x.says) || x.asks == "" && question != "" || !strings.Contains(question, x.asks) {
			t.Errorf("at most %d, %q %s: %+v, asks %q", x.most, x.text, x.label, got, question)
		}
		if r.Verdict == Cant {
			t.Errorf("office days must never refuse a job: %q", x.text)
		}
	}
	u := student()
	u.Places = []string{"remote"}
	if got := row(judge(u, posting.Posting{Title: "Intern", Text: "You work 3 days a week in the office."}), officeCheck); got.Level != Ask {
		t.Errorf("someone who picked only remote work: %+v", got)
	}
	if got := row(judge(student(), posting.Posting{Title: "Intern", Text: "You work 3 days a week in the office."}), officeCheck); got.Level != "" {
		t.Errorf("a profile from before this question: %+v", got)
	}
}

func TestPayOnlyWarns(t *testing.T) {
	yes, no := true, false
	least := &pay.Least{Amount: 1500, Currency: "EUR", Per: pay.Month}
	for _, x := range []struct {
		text   string
		least  *pay.Least
		field  []pay.Range
		says   string
		enough *bool
	}{
		{"Salary: €1,000 to €1,200 a month.", least, nil, "€1,000 to €1,200 a month; you want at least €1,500 a month", &no},
		{"Salary: €1,000 to €1,600 a month.", least, nil, "€1,000 to €1,600 a month", &yes},
		{"Salary: €24,000 a year.", least, nil, "€24,000 a year", &yes},
		{"Salary: $1,000 a month.", least, nil, "I can't compare it", nil},
		{"Salary: €1,000 a month.", nil, nil, "€1,000 a month", nil},
		{"You build pipelines.", least, []pay.Range{{Min: 800, Max: 900, Currency: "EUR", Per: pay.Month}}, "€800 to €900 a month", &no},
	} {
		u := student()
		u.Pay = x.least
		with := judge(u, posting.Posting{Title: "Data Engineer Intern", Text: x.text, Pay: x.field})
		u.Pay = nil
		without := judge(u, posting.Posting{Title: "Data Engineer Intern", Text: x.text, Pay: x.field})
		if with.Pay == nil || !strings.Contains(with.Pay.String(), x.says) {
			t.Errorf("%s: %+v", x.text, with.Pay)
			continue
		}
		if e := with.Pay.Enough; (e == nil) != (x.enough == nil) || e != nil && *e != *x.enough {
			t.Errorf("%s: enough is %v", x.text, e)
		}
		if low := x.enough == &no; low != (len(with.Warnings) > len(without.Warnings)) {
			t.Errorf("%s: warnings %v", x.text, with.Warnings)
		}
		if with.Verdict != without.Verdict || len(with.Rows) != len(without.Rows) {
			t.Errorf("%s: pay changed the verdict", x.text)
		}
	}
	u := student()
	u.Pay = least
	if r := judge(u, posting.Posting{Title: "Intern", Text: "You build pipelines."}); asks(r, "pay") == "" {
		t.Error("an ad without pay must leave a question")
	}
	if r := judge(u, posting.Posting{Title: "Intern", Text: "This internship is unpaid."}); asks(r, "pay") != "" {
		t.Error("an unpaid ad has already answered")
	}
}
