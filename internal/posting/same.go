package posting

import (
	"regexp"
	"strings"
)

var (
	genders  = regexp.MustCompile(`(?i)\((?:[mfwdxhi]|div|gn|all genders)(?:\s*[/|,*:]\s*(?:[mfwdxhi]|div|gn|all))*\)`)
	legal    = regexp.MustCompile(`(?i)\b(gmbh|ag|se|inc|ltd|llc|sas|sarl|sa|group|technologies|labs?)\b`)
	legalEnd = regexp.MustCompile(`(?i)[\s,]+(?:(?:gmbh|ug|ag|se)(?:\s*&\s*co\.?(?:\s*kg\w*)?)?|kg|ohg|e\.\s?v\.|inc\.?|ltd\.?|llc|plc|corp\.?|s\.?a\.?s?\.?|s\.?a\.?r\.?l\.?|s\.?l\.?u?\.?|b\.?v\.?|oy|ab|aps|a/s)$`)
	other    = regexp.MustCompile(`[^\pL\pN]+`)
)

func plain(s string) string {
	return strings.TrimSpace(other.ReplaceAllString(strings.ToLower(s), " "))
}

// CompanyName is the name as people say it, without "GmbH" or "Ltd".
func CompanyName(s string) string {
	return strings.TrimSpace(legalEnd.ReplaceAllString(strings.TrimSpace(s), ""))
}

// CompanyKey is the same for every way to write one company's name.
func CompanyKey(s string) string { return plain(legal.ReplaceAllString(s, " ")) }

// JobKey finds a job again when another site lists it. It is empty when too little is known.
func JobKey(company, title string) string {
	c, t := CompanyKey(company), plain(genders.ReplaceAllString(title, " "))
	if c == "" || t == "" {
		return ""
	}
	return c + "|" + t
}

var cities = strings.NewReplacer("münchen", "munich", "muenchen", "munich", "köln", "cologne", "koeln", "cologne", "nürnberg", "nuremberg", "wien", "vienna", "milano", "milan", "lisboa", "lisbon", "zürich", "zurich")

func DifferentCities(a, b string) bool {
	a, b = cities.Replace(strings.ToLower(a)), cities.Replace(strings.ToLower(b))
	first := func(s string) string {
		if p := strings.FieldsFunc(s, func(r rune) bool { return strings.ContainsRune(",;/(", r) }); len(p) > 0 {
			return strings.TrimSpace(p[0])
		}
		return ""
	}
	return first(a) != "" && first(b) != "" && !strings.Contains(a, first(b)) && !strings.Contains(b, first(a))
}
