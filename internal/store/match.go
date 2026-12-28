package store

import (
	"net/url"
	"regexp"
	"strings"
)

var (
	genders = regexp.MustCompile(`(?i)\((?:[mfwdxhi]|div|gn|all genders)(?:\s*[/|,*:]\s*(?:[mfwdxhi]|div|gn|all))*\)`)
	legal   = regexp.MustCompile(`(?i)\b(gmbh|ag|se|inc|ltd|llc|sas|sarl|sa|group|technologies|labs?)\b`)
	other   = regexp.MustCompile(`[^\pL\pN]+`)
)

func plain(s string) string {
	return strings.TrimSpace(other.ReplaceAllString(strings.ToLower(s), " "))
}

func companyKey(s string) string { return plain(legal.ReplaceAllString(s, " ")) }

// same is the key that finds a job again when another site lists it.
func same(company, title string) string {
	c, t := companyKey(company), plain(genders.ReplaceAllString(title, " "))
	if c == "" || t == "" {
		return ""
	}
	return c + "|" + t
}

func host(link string) string {
	u, err := url.Parse(link)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(u.Hostname(), "www.")
}

var cities = strings.NewReplacer("münchen", "munich", "muenchen", "munich", "köln", "cologne", "koeln", "cologne", "nürnberg", "nuremberg", "wien", "vienna", "milano", "milan", "lisboa", "lisbon", "zürich", "zurich")

func differentCities(a, b string) bool {
	a, b = cities.Replace(strings.ToLower(a)), cities.Replace(strings.ToLower(b))
	first := func(s string) string {
		if p := strings.FieldsFunc(s, func(r rune) bool { return strings.ContainsRune(",;/(", r) }); len(p) > 0 {
			return strings.TrimSpace(p[0])
		}
		return ""
	}
	return first(a) != "" && first(b) != "" && !strings.Contains(a, first(b)) && !strings.Contains(b, first(a))
}
