package source

import (
	"net/url"
	"strings"
	"testing"
)

func addresses(t *testing.T, list string) []*url.URL {
	t.Helper()
	var out []*url.URL
	for _, a := range strings.Fields(list) {
		u, err := url.Parse("https://example.com" + a)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, u)
	}
	return out
}

func TestPattern(t *testing.T) {
	for _, tt := range []struct {
		example, others string
		want            pattern
		words           string
	}{
		{"/jobs/backend-intern-12", "", "/jobs/*", "backend intern 12"},
		{"/jobs/backend-intern-12", "/jobs/data-intern-13 /about/team /jobs/qa-14", "/jobs/*", "backend intern 12"},
		{"/en/companies/acme/jobs/backend-intern", "/en/companies/contoso/jobs/qa /en/companies/fabrikam/jobs/ops /de/companies/acme/jobs/qa", "/en/companies/*/jobs/*", "acme backend intern"},
		{"/global/en/job/123/Backend-Intern", "/global/en/job/124/QA /global/en/job/125/Ops /global/en/blog/1/x", "/global/en/job/*/*", "123 Backend Intern"},
		{"/stellenangebote/9/details", "/stellenangebote/7/details /stellenangebote/8/details", "/stellenangebote/*/details", "9"},
		{"/job?id=12", "/job?id=13", "/job?id=*", ""},
		{"/view.php?lang=en&jobId=12", "", "/view.php?jobId=*", ""},
		{"/acme/backend-intern-12345", "/contoso/qa-lead-22222 /blog/our-story /fabrikam/ops-33333", "/*/*#", "acme backend intern 12345"},
		{"/backend-intern-berlin-12345.html", "/imprint /about", "/*#", "backend intern berlin 12345 html"},
	} {
		example := addresses(t, tt.example)[0]
		got := patternOf(example, addresses(t, tt.others))
		if got != tt.want || !got.fits(example) || strings.TrimSpace(got.words(example)) != tt.words {
			t.Errorf("%s: %s with %q", tt.example, got, got.words(example))
		}
	}
	for address, want := range map[string]bool{"/jobs/1": true, "/jobs/1/": true, "/jobs": false, "/jobs/": false, "/jobs/1/apply": false, "/blog/1": false} {
		if got := pattern("/jobs/*").fits(addresses(t, address)[0]); got != want {
			t.Errorf("%s: %v", address, got)
		}
	}
}

func TestGuesses(t *testing.T) {
	all := addresses(t, "/ /about /blog/jobs-are-hard /jobs /jobs/backend-intern-1 /jobs/qa-2 /jobs/ops-3 /careers/benefits /careers/teams /offers?job=1")
	got := guesses(all)
	if len(got) != 2 || got[0] != "/jobs/*" || got[1] != "/careers/*" {
		t.Errorf("%v", got)
	}
	languages := addresses(t, "/ca/fr/job/1/a /ca/fr/job/2/b /ca/fr/job/3/c /global/en/job/1/a /global/en/job/2/b /de/job/3/c /de/job/4/d")
	if got := guesses(languages); got[0] != "/global/en/job/*/*" {
		t.Errorf("%v", got)
	}
	if got := guesses(under(addresses(t, "/de/")[0], languages)); len(got) != 1 || got[0] != "/de/job/*/*" {
		t.Errorf("%v", got)
	}
	if got := guesses(addresses(t, "/ /about /blog/a /blog/b")); got != nil {
		t.Errorf("%v", got)
	}
}
