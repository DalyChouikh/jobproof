package order_test

import (
	"strings"
	"testing"

	"github.com/DalyChouikh/jobproof/internal/order"
	"github.com/DalyChouikh/jobproof/internal/verdict"
)

type job struct {
	name string
	order.Job
}

func TestSort(t *testing.T) {
	jobs := []job{
		{"cant", order.Job{Verdict: verdict.Cant, Score: 99, PostedOn: "2026-12-30"}},
		{"old", order.Job{Verdict: verdict.Can, Score: 95, PostedOn: "2025-01-10"}},
		{"older", order.Job{Verdict: verdict.Can, Score: 98, PostedOn: "2024-06-01"}},
		{"unchecked", order.Job{PostedOn: "2026-12-28"}},
		{"ask", order.Job{Verdict: verdict.Ask, Score: 90, PostedOn: "2026-12-29"}},
		{"undated", order.Job{Verdict: verdict.Can, Score: 60}},
		{"can", order.Job{Verdict: verdict.Can, Score: 70, PostedOn: "2026-12-01"}},
		{"same", order.Job{Verdict: verdict.Can, Score: 70, PostedOn: "2026-12-15"}},
	}
	for by, want := range map[order.By]string{
		order.Best:   "same can undated ask unchecked older old cant",
		order.Newest: "ask unchecked same can old older undated cant",
		order.Score:  "older old ask same can undated unchecked cant",
	} {
		order.Sort(jobs, by, "2026-10-01", func(j job) order.Job { return j.Job })
		var got []string
		for _, j := range jobs {
			got = append(got, j.name)
		}
		if s := strings.Join(got, " "); s != want {
			t.Errorf("%s: %s, want %s", by, s, want)
		}
	}
}

func TestOf(t *testing.T) {
	for _, by := range order.All {
		if got, err := order.Of(string(by)); got != by || err != nil || by.Label() == "" {
			t.Errorf("%s: %s, %v", by, got, err)
		}
	}
	if got, err := order.Of("loudest"); got != order.Best || err == nil {
		t.Errorf("%s, %v", got, err)
	}
}
