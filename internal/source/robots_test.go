package source

import (
	"net/url"
	"testing"
	"time"
)

func TestRobots(t *testing.T) {
	const everyone = "User-agent: *\n"
	for _, tt := range []struct {
		name, text, address string
		want                bool
	}{
		{"nothing said", "", "/jobs/1", true},
		{"empty rule", everyone + "Disallow:", "/jobs/1", true},
		{"all closed", everyone + "Disallow: /", "/jobs/1", false},
		{"jobs closed", everyone + "Disallow: /jobs/", "/jobs/1", false},
		{"another part closed", everyone + "Disallow: /admin", "/jobs/1", true},
		{"the longest rule wins", everyone + "Disallow: /\nAllow: /jobs/", "/jobs/1", true},
		{"as long, so allowed", everyone + "Disallow: /jobs\nAllow: /jobs", "/jobs", true},
		{"a star", everyone + "Disallow: /*?page=", "/jobs?page=2", false},
		{"a star elsewhere", everyone + "Disallow: /*?page=", "/jobs", true},
		{"the end", everyone + "Disallow: /*.pdf$", "/jobs/1.pdf", false},
		{"not the end", everyone + "Disallow: /*.pdf$", "/jobs/1.pdf.html", true},
		{"our own rules replace the ones for everyone", everyone + "Disallow: /\n\nUser-agent: JobProof/1.0\nDisallow: /admin", "/jobs/1", true},
		{"we are named", "User-agent: jobproof\nDisallow: /\n" + everyone + "Disallow:", "/jobs/1", false},
		{"another program is named", "User-agent: otherbot\nDisallow: /", "/jobs/1", true},
		{"two names share rules", "User-agent: otherbot\nUser-agent: *\nDisallow: /jobs", "/jobs/1", false},
		{"rules for everyone in two places", everyone + "Disallow: /a\n\nUser-agent: b\nDisallow: /b\n\n" + everyone + "Disallow: /jobs", "/jobs/1", false},
		{"comments and odd spaces", "\ufeffUser-Agent :*\r\nDisallow : /jobs # not for programs\r\n", "/jobs/1", false},
		{"no bracket is a pattern", everyone + "Disallow: /jobs(", "/jobs/1", true},
	} {
		u, err := url.Parse("https://example.com" + tt.address)
		if err != nil {
			t.Fatal(err)
		}
		if got := parseRobots(tt.text).allows(u); got != tt.want {
			t.Errorf("%s: %v", tt.name, got)
		}
	}
	got := parseRobots("Sitemap: https://example.com/a.xml\n" + everyone + "Crawl-delay: 2.5\nSitemap: https://example.com/b.xml")
	if len(got.sitemaps) != 2 || got.sitemaps[1] != "https://example.com/b.xml" || got.delay != 2500*time.Millisecond {
		t.Errorf("%+v", got)
	}
}
