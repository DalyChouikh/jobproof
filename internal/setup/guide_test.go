package setup

import (
	"slices"
	"testing"

	"github.com/DalyChouikh/jobproof/internal/profile"
)

func walk(t *testing.T, s *Session, id string, picks ...[]string) *Guide {
	t.Helper()
	g, err := s.Guide(id)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range picks {
		f := g.Field()
		if f == nil {
			t.Fatalf("%s: no field left for %v", id, v)
		}
		if err := f.Check(v); err != nil {
			t.Fatal(id, err)
		}
		g.Take(v)
	}
	if f := g.Field(); f != nil {
		t.Fatalf("%s: %q isn't answered", id, f.Ask)
	}
	return g
}

func TestGuideSaysWhatTheChatSays(t *testing.T) {
	for _, x := range []struct {
		id, words string
		picks     [][]string
	}{
		{"home", "I live in Germany and can work in the EU", [][]string{{"DE"}, {"EU"}}},
		{"study", "ISSAT Sousse in Tunisia, until 2027", [][]string{{"ISSAT Sousse"}, {"TN"}, {"2027"}}},
		{"timing", "February to April 2027, for 4 to 6 months", [][]string{{"2027-02"}, {"2027-04"}, {"4"}, {"6"}}},
		{"languages", "English B2, Arabic native", [][]string{{"English", "Arabic"}, {"B2"}, {"native"}}},
		{"places", "Germany, or remote", [][]string{{"DE", "remote"}}},
		{"pay", "at least 1.500 € par mois", [][]string{{"month"}, {"EUR"}, {"1.500"}}},
		{"pay", "whatever", [][]string{{"any"}}},
		{"skills", "Go, Fortran", [][]string{{"Go", "Fortran"}}},
		{"career", "Backend intern at Northwind Labs, June to August 2026", [][]string{{"Backend intern at Northwind Labs"}, {"job"}, {"2026-06"}, {"2026-08"}, {}}},
		{"links", "github.com/sami-exemple", [][]string{{"github.com/sami-exemple"}}},
		{"files", "none", [][]string{{"none"}}},
		{"files", "../document/testdata/latex.pdf", [][]string{{"give"}, {"../document/testdata/latex.pdf"}}},
		{"never", "unpaid jobs, Acme", [][]string{{"unpaid", "Acme"}}},
		{"never", "security, Acme", [][]string{{"area:security", "Acme"}}},
		{"never", "nothing", [][]string{{}}},
	} {
		s := open(t)
		if _, err := s.AnswerText("looking", "1"); err != nil {
			t.Fatal(err)
		}
		g := walk(t, s, x.id, x.picks...)
		got, err := g.Sentence()
		if err != nil {
			t.Fatal(x.id, err)
		}
		if s.done(x.id) {
			t.Errorf("%s: saved before the yes", x.id)
		}
		if err := s.Save(g); err != nil || !s.done(x.id) {
			t.Error(x.id, err)
		}
		u, err := s.AnswerText(x.id, x.words)
		if err != nil {
			t.Fatal(x.id, err)
		}
		if got != u.Sentence {
			t.Errorf("%s: picked %q, typed %q", x.id, got, u.Sentence)
		}
	}
}

func TestGuideForAJobAsksNoLength(t *testing.T) {
	s := open(t)
	if err := s.Save(walk(t, s, "looking", []string{profile.Job})); err != nil {
		t.Fatal(err)
	}
	walk(t, s, "timing", []string{"2027-02"}, []string{"2027-02"})
}

func TestGuideRemembersWhatWasPicked(t *testing.T) {
	s := open(t)
	if err := s.Save(walk(t, s, "home", []string{"TN"}, []string{"TN", "FR"})); err != nil {
		t.Fatal(err)
	}
	g, err := s.Guide("home")
	if err != nil {
		t.Fatal(err)
	}
	picked := func(want ...string) {
		t.Helper()
		if got := g.Field().Picked; !slices.Equal(got, want) {
			t.Errorf("picked %v, want %v", got, want)
		}
	}
	picked("TN")
	g.Take([]string{"TN"})
	picked("TN", "FR")
	g.Take([]string{"DE"})
	g.Back()
	picked("DE")
	g.Back()
	picked("TN")
	g.Take([]string{"IT"})
	picked("IT")
	if g.Back(); g.Back() {
		t.Error("went back before the first field")
	}
}

func TestFieldFindsOtherNames(t *testing.T) {
	s := open(t)
	first := func(id, query string) string {
		t.Helper()
		g, err := s.Guide(id)
		if err != nil {
			t.Fatal(err)
		}
		found := g.Field().Matching(query)
		if len(found) == 0 {
			t.Fatalf("%s: nothing for %q", id, query)
		}
		return found[0].Value
	}
	for _, x := range [][3]string{{"home", "usa", "US"}, {"home", "Allemagne", "DE"}, {"home", "ger", "DE"}, {"home", "guinea", "GN"}, {"skills", "k8s", "Kubernetes"}, {"languages", "deutsch", "German"}} {
		if got := first(x[0], x[1]); got != x[2] {
			t.Errorf("%s %q: %s, want %s", x[0], x[1], got, x[2])
		}
	}
}
