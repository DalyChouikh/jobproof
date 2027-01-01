package sift

import (
	"fmt"
	"slices"
	"testing"
	"time"
)

var now = time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)

var (
	berlin   = Job{Countries: []string{"DE"}, Workplace: "onsite", PostedOn: "2026-12-21", Source: "Arbeitnow", Checked: true, Score: 84}
	lyon     = Job{Countries: []string{"FR"}, Workplace: "hybrid", PostedOn: "2026-12-20", Source: "EURES", Checked: true, Score: 55, Catch: true}
	both     = Job{Countries: []string{"DE", "FR"}, PostedOn: "2026-09-01", Source: "EURES", Checked: true, Score: 12}
	anywhere = Job{Countries: []string{"AL", "AD", "DE", "FR"}, Workplace: "remote", Source: "Himalayas", Checked: true, Score: 70}
	imported = Job{Status: "Applied"}
	jobs     = []Job{berlin, lyon, both, anywhere, imported}
)

func TestFits(t *testing.T) {
	for _, x := range []struct {
		picked []Tag
		want   []Job
	}{
		{nil, jobs},
		{[]Tag{"country:DE"}, []Job{berlin, both}},
		{[]Tag{"country:DE", "country:FR"}, []Job{berlin, lyon, both}},
		{[]Tag{"country:DE", "country:FR", "site:EURES"}, []Job{lyon, both}},
		{[]Tag{"country:many"}, []Job{anywhere}},
		{[]Tag{"country:unsaid"}, []Job{imported}},
		{[]Tag{"posted:7"}, []Job{berlin}},
		{[]Tag{"posted:30"}, []Job{berlin, lyon}},
		{[]Tag{"score:70"}, []Job{berlin, anywhere}},
		{[]Tag{"wanted:yes", "work:onsite"}, []Job{berlin}},
		{[]Tag{"status:Applied"}, []Job{imported}},
		{[]Tag{"status:Applied", "country:DE"}, nil},
	} {
		var got []Job
		for _, j := range jobs {
			if Fits(j.Tags(now), x.picked) {
				got = append(got, j)
			}
		}
		if !slices.EqualFunc(got, x.want, func(a, b Job) bool { return fmt.Sprint(a) == fmt.Sprint(b) }) {
			t.Errorf("%v: %v", x.picked, got)
		}
	}
}

func TestFacets(t *testing.T) {
	var tags [][]Tag
	for _, j := range jobs {
		tags = append(tags, j.Tags(now))
	}
	var got []string
	for _, f := range Facets(tags) {
		got = append(got, f.String())
	}
	want := []string{
		"Status: Applied (1)",
		"Country: France (2)", "Country: Germany (2)", "Country: Many countries (1)", "Country: Not named (1)",
		"Work: Hybrid (1)", "Work: On site (1)", "Work: Remote (1)", "Work: Not said (2)",
		"Posted: Last 7 days (1)", "Posted: Last 30 days (2)", "Posted: Last 90 days (2)",
		"Score: 80 or more (1)", "Score: 70 or more (2)", "Score: 60 or more (2)", "Score: 50 or more (3)",
		"Job site: EURES (2)", "Job site: Arbeitnow (1)", "Job site: Himalayas (1)",
		"Wishes: Meets all your wishes (3)",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}
