package reading

import (
	"strings"
	"testing"
	"time"
)

var now = time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)

const ad = `We're looking for an intern.
Good German and/or English skills.
You’re enrolled at a university in Berlin.
Start: February 2027, for six months.
We can't sponsor visas.`

// A claim survives only if its quote is in the ad and holds the evidence.
func TestCheck(t *testing.T) {
	for _, tt := range []struct{ name, json, dropped string }{
		{"all true", `{"languages":[{"name":"German","need":"one_of","quote":"Good German and/or English skills"}],"enrolment":{"need":"specific_place","places":["Germany"],"quote":"you're enrolled at a university in Berlin"},"start":{"from":"2027-02","quote":"Start: February 2027"},"length":{"min":6,"max":6,"quote":"for six months"},"right_to_work":{"need":"must_have_already","quote":"We can't sponsor visas."}}`, ""},
		{"invented quote", `{"languages":[{"name":"German","need":"required","quote":"Fluent German is a must"}]}`, "isn't in the posting"},
		{"true quote, wrong claim", `{"languages":[{"name":"French","need":"required","quote":"Good German and/or English skills"}]}`, "doesn't mention French"},
		{"wrong number", `{"length":{"min":3,"max":3,"quote":"for six months"}}`, "that number of months"},
		{"wrong month", `{"start":{"from":"2027-05","quote":"Start: February 2027"}}`, "that start"},
		{"place not in the quote", `{"enrolment":{"need":"specific_place","places":["France"],"quote":"You’re enrolled at a university in Berlin"}}`, "doesn't name that place"},
		{"one word", `{"languages":[{"name":"German","need":"required","quote":"German"}]}`, "too short"},
		{"no quote", `{"right_to_work":{"need":"company_helps","quote":""}}`, "no quote"},
		{"unknown word", `{"right_to_work":{"need":"maybe","quote":"We can't sponsor visas."}}`, "unknown need"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r, err := Parse([]byte(tt.json))
			if err != nil {
				t.Fatal(err)
			}
			d := Check(r, ad, now)
			switch {
			case tt.dropped == "" && len(d) > 0:
				t.Errorf("dropped a true claim: %+v", d)
			case tt.dropped != "" && (len(d) != 1 || !strings.Contains(d[0].Why, tt.dropped)):
				t.Errorf("got %+v, want %q", d, tt.dropped)
			case tt.dropped != "" && (len(r.Languages) > 0 || r.Length != nil || r.Start != nil || r.Enrolment != nil || r.RightToWork != nil):
				t.Error("the dropped claim is still there")
			}
		})
	}
}

func TestParse(t *testing.T) {
	if _, err := Parse([]byte("Here it is:\n```json\n{\"area\":\"ai\"}\n```")); err != nil {
		t.Error("a Markdown fence must not matter:", err)
	}
	if _, err := Parse([]byte(`{"verdict":"can_apply"}`)); err == nil {
		t.Error("the AI must not be able to send a verdict")
	}
	if r, err := Parse([]byte(`{"area":"ai","salary":"1,400 EUR"}`)); err != nil || r.Area != "ai" {
		t.Error("something extra must not cost a second try:", err)
	}
}
