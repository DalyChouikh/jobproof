package check

import (
	"fmt"
	"strings"
	"testing"

	"github.com/DalyChouikh/jobproof/internal/facts"
	"github.com/DalyChouikh/jobproof/internal/posting"
	"github.com/DalyChouikh/jobproof/internal/verdict"
)

func TestAdMarksTheProofs(t *testing.T) {
	a := Assessment{
		Posting: &posting.Posting{Text: "Your profile\n- You speak fluent German. You write Go.\n- Good English\n\nWe pay 1,500 € a month and plan\ntogether.\nBerlin"},
		Verdict: verdict.Result{
			Rows:       []verdict.Row{{Quote: "You speak fluent German."}, {Quote: "fluent German"}, {Quote: "not in the ad"}, {}},
			Pay:        &verdict.Pay{Quote: "1,500 € a month"},
			GoodToKnow: []facts.Extra{{Quote: "plan together"}},
		},
	}
	want := `heading Your profile
item <You speak ><<fluent German>><.>| You write Go.
item Good English
text We pay |<1,500 € a month>| and |<plan>
text <together>|.
text Berlin`
	var got []string
	for _, l := range a.Ad() {
		line := ""
		for i, r := range l.Runs {
			if i > 0 && (len(r.Proves) == 0 || len(l.Runs[i-1].Proves) == 0) {
				line += "|"
			}
			line += strings.Repeat("<", len(r.Proves)) + r.Text + strings.Repeat(">", len(r.Proves))
		}
		got = append(got, fmt.Sprintf("%s %s", l.Kind, line))
	}
	if s := strings.Join(got, "\n"); s != want {
		t.Errorf("got\n%s\nwant\n%s", s, want)
	}
	if (Assessment{}).Ad() != nil {
		t.Error("a job without an ad has no lines")
	}
}
