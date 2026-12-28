package score

import (
	"testing"
	"time"

	"github.com/DalyChouikh/jobproof/internal/facts"
	"github.com/DalyChouikh/jobproof/internal/posting"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/verdict"
)

var now = time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)

func user() *profile.Profile {
	return &profile.Profile{Country: "TN", WorkIn: []string{"TN"}, Languages: []profile.Language{{Name: "English", Level: "B2"}}, Areas: []string{"backend", "ai"}, Places: []string{"DE"}, Skills: []string{"Go", "Docker", "PostgreSQL"},
		Resumes: []profile.Resume{{Name: "Master", Area: "general"}, {Name: "AI", Area: "ai"}, {Name: "Go", Area: "backend"}}, Rules: profile.DefaultRules()}
}

func score(p *posting.Posting) Score {
	p.Status = posting.Open
	u, f := user(), facts.Find(p, now)
	return Of(p, f, nil, verdict.Decide(p, f, nil, nil, u, now), u, now)
}

func TestOldPostingsLosePoints(t *testing.T) {
	text := "You write Go services with Docker and PostgreSQL. Good English skills."
	fresh := score(&posting.Posting{Title: "Backend Intern", Text: text, Countries: []string{"DE"}, PostedOn: "2026-12-20"})
	old := score(&posting.Posting{Title: "Backend Intern", Text: text, Countries: []string{"DE"}, PostedOn: "2026-03-01"})
	seen := score(&posting.Posting{Title: "Backend Intern", Text: text, Countries: []string{"DE"}, PostedOn: "2026-03-01", SeenOn: "2026-12-27"})
	if fresh.AgeLoss != 0 || old.AgeLoss <= seen.AgeLoss || seen.AgeLoss > 5 {
		t.Errorf("losses %d, %d, %d", fresh.AgeLoss, old.AgeLoss, seen.AgeLoss)
	}
	if fresh.Total <= old.Total || fresh.Total > 100 {
		t.Errorf("totals %d, %d", fresh.Total, old.Total)
	}
}

func TestPartsAddUp(t *testing.T) {
	s := score(&posting.Posting{Title: "Backend Intern", Text: "Go, Kubernetes. Good English skills.", Countries: []string{"DE"}})
	sum, of := 0, 0
	for _, p := range s.Parts {
		sum += p.Got
		of += p.Of
	}
	if of != 100 || sum-s.AgeLoss != s.Total && s.Cap == "" {
		t.Errorf("%+v", s)
	}
	if len(s.Missing) != 1 || s.Missing[0] != "Kubernetes" {
		t.Errorf("missing: %v", s.Missing)
	}
}

func TestResume(t *testing.T) {
	for title, want := range map[string]string{"AI Engineer Intern": "AI", "Backend Engineer Intern": "Go", "Software Engineer Intern": "Master", "Intern": "Master"} {
		p := &posting.Posting{Title: title, Text: "You use React, Python and LLMs all day."}
		if got, why := Resume(p, facts.Find(p, now), nil, user()); got != want || why == "" {
			t.Errorf("%s: %s (%s), want %s", title, got, why, want)
		}
	}
}
