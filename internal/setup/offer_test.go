package setup

import (
	"strings"
	"testing"

	"github.com/DalyChouikh/jobproof/internal/profile"
)

func TestOfficeWords(t *testing.T) {
	for words, want := range map[string]int{
		"3": 3, "3 days": 3, "two is my max, so 2": 2, "0": 0, "none": 0, "only remote": 0, "any": 5, "I don't mind": 5, "all of them": 5,
	} {
		s := open(t)
		if _, err := s.AnswerText("office", words); err != nil {
			t.Errorf("%q: %v", words, err)
			continue
		}
		p, err := profile.Load(s.dir)
		if err != nil {
			t.Fatal(err)
		}
		if days, known := p.OfficeDays(); !known || days != want {
			t.Errorf("%q: %d %v, want %d", words, days, known, want)
		}
	}
	if _, err := open(t).AnswerText("office", "it depends"); err == nil {
		t.Error("an unclear answer must be asked again")
	}
}

func TestOfficeIsNotAskedForRemoteWork(t *testing.T) {
	s := open(t)
	s.p.Places = []string{"remote"}
	for _, q := range s.Questions() {
		if q.ID == "office" {
			t.Error("someone who only wants remote work has already answered")
		}
	}
}

func TestLeastPay(t *testing.T) {
	for words, want := range map[string]string{
		"1500 euros a month":   "You want at least €1,500 a month, before tax.",
		"45k EUR per year":     "You want at least €45,000 a year, before tax.",
		"2 000 TND par mois":   "You want at least 2,000 TND a month, before tax.",
		"$20 an hour":          "You want at least $20 an hour, before tax.",
		"any":                  "Any pay is fine.",
		"I don't mind":         "Any pay is fine.",
		"1500":                 "say the currency",
		"1500 euros":           "per month, per year",
		"something reasonable": "didn't find an amount",
	} {
		u, err := open(t).AnswerText("pay", words)
		got := u.Sentence
		if err != nil {
			got = err.Error()
		}
		if !strings.Contains(got, want) {
			t.Errorf("%q: %q, want %q", words, got, want)
		}
	}
}

func TestAnyPayShowsInTheProfile(t *testing.T) {
	s := open(t)
	shown := func() string {
		for _, line := range s.Summary() {
			if line.ID == "pay" {
				return line.Sentence
			}
		}
		return ""
	}
	if got := shown(); got != "" {
		t.Errorf("%q before the question", got)
	}
	if _, err := s.AnswerText("pay", "any"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Confirm("pay"); err != nil || shown() != "Any pay is fine." {
		t.Errorf("%q %v", shown(), err)
	}
}

func TestOwnCurrencyComesFirst(t *testing.T) {
	list := currencies(&profile.Profile{Country: "TN", Places: []string{"DE", "CH", "remote"}})
	var codes []string
	for _, o := range list[:3] {
		codes = append(codes, o.Value)
	}
	for _, want := range []string{"EUR", "CHF", "TND"} {
		if !strings.Contains(strings.Join(codes, " "), want) {
			t.Errorf("%v has no %s", codes, want)
		}
	}
}
