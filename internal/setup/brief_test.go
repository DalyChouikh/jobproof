package setup

import (
	"testing"

	"github.com/DalyChouikh/jobproof/internal/profile"
)

func TestBriefAnswers(t *testing.T) {
	s := open(t)
	s.p.Looking = profile.Internship
	s.p.Resumes = []profile.Resume{{Name: "Master.pdf", Area: "general"}, {Name: "AI.pdf", Area: "general"}}
	for _, x := range [][3]string{
		{"looking", "1", "An internship"},
		{"areas", "1, 2, 3, 4, 5", "Backend, Frontend, Full-stack and 2 more"},
		{"areas", "1, 2, 3, 4", "Backend, Frontend, Full-stack, AI and machine learning"},
		{"home", "tunisia", "Tunisia"},
		{"home", "I live in Tunisia, French citizen so I can work in the EU", "Tunisia, can work in the EU"},
		{"study", "ISSAT Sousse in Tunisia, until 2027", "ISSAT Sousse, until 2027"},
		{"timing", "February to April 2027, for 4 to 6 months", "February to April 2027, 4 to 6 months"},
		{"timing", "February 2027, 6 months", "February 2027, 6 months"},
		{"languages", "English B2, French B1", "English B2, French B1"},
		{"places", "Germany, or remote", "Germany, Remote"},
		{"pay", "1500 euros a month", "€1,500 a month"},
		{"pay", "any", "Any pay"},
		{"skills", "Go, TypeScript, React, Docker, SQL", "Go, TypeScript, React and 2 more"},
		{"career", "Backend intern at Northwind Labs, 2026; Sales intern at Contoso, 2025; Chat app project, 2025; BSc at Invented University, 2023 - 2026", "2 jobs, 1 project, 1 school"},
		{"links", "github.com/sami-exemple, https://www.sami.example.org/", "github.com/sami-exemple, sami.example.org"},
		{"resumes", "general, AI", "Any job, AI and machine learning"},
		{"never", "unpaid jobs, security, Acme", "Unpaid jobs, Security, Acme"},
		{"files", "../document/testdata/latex.pdf", "latex.pdf"},
	} {
		q, err := s.question(x[0])
		if err != nil {
			t.Fatal(err)
		}
		a := q.start(s.p)
		if err := a.read(x[1], now); err != nil {
			t.Fatal(x, err)
		}
		if err := a.check(); err != nil {
			t.Fatal(x, err)
		}
		if got := a.brief(); got != x[2] {
			t.Errorf("%s: %q, want %q", x[0], got, x[2])
		}
	}
}
