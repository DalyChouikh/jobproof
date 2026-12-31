package source

import (
	"strings"
	"testing"
)

func TestUnglued(t *testing.T) {
	for in, want := range map[string]string{
		"We build tools.You bring Go.Deutsch B2?Dann los!":                               "We build tools.\nYou bring Go.\nDeutsch B2?\nDann los!",
		"Your tasks:Build APIs;Test them (daily) :Fix bugs":                              "Your tasks:\nBuild APIs;\nTest them (daily) :\nFix bugs",
		"Knowledge of Node.JS, ASP.NET, VB.NET or socket.IO, z.B. Veeam, a Ph.D or o.Ä.": "Knowledge of Node.JS, ASP.NET, VB.NET or socket.IO, z.B. Veeam, a Ph.D or o.Ä.",
		"JobbeschreibungWir bauen Software für JavaScript und GitHub":                    "Jobbeschreibung\nWir bauen Software für JavaScript und GitHub",
		"Gute DeutschkenntnisseDas bieten wirFlexible Zeiten im TeamDeine Reise":         "Gute Deutschkenntnisse\nDas bieten wir\nFlexible Zeiten im Team\nDeine Reise",
		"Das bringst du mit- Studium der Informatik- 2 Jahre Java- Hard- und Software":   "Das bringst du mit\n- Studium der Informatik\n- 2 Jahre Java\n- Hard- und Software",
		"Du bringst mit:- gutes Englisch- eigenständiges Arbeiten- Hard- und Software":   "Du bringst mit:\n- gutes Englisch\n- eigenständiges Arbeiten\n- Hard- und Software",
		"Berlin, GermanyDuration: 6 months Start date: January 2027As an intern":         "Berlin, Germany\nDuration: 6 months Start date: January 2027\nAs an intern",
		"Python 2- 3 Jahre, Deutsch B2- C1":                                              "Python 2- 3 Jahre, Deutsch B2- C1",
		"Benefits: - Lunch • Bike ● Gym * Kolleg*innen":                                  "Benefits:\n- Lunch\n- Bike\n- Gym\n- Kolleg*innen",
		"Mehr dazu.https://example.com/a Wir":                                            "Mehr dazu.\nhttps://example.com/a Wir",
		"<p>One</p><ul><li>Two &amp; three</li></ul>":                                    "One\n- Two & three",
		"First line\nSecond line":                                                        "First line\nSecond line",
		"Mo - Fr, 09:00 - 17:00, Wien - Graz":                                            "Mo - Fr, 09:00 - 17:00, Wien - Graz",
		"Offer - Lunch - Bike - Gym - Home office - Laptop":                              "Offer\n- Lunch\n- Bike\n- Gym\n- Home office\n- Laptop",
	} {
		got := strings.ReplaceAll(unglued(in), "\n\n", "\n")
		if got != want {
			t.Errorf("%q\n got %q\nwant %q", in, got, want)
		}
	}
}
