package source

import (
	"cmp"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// pattern is what the addresses of a site's jobs look like, such as "/jobs/*" or
// "/job?id=*". A part written "*#" has a number in it.
type pattern string

const (
	anyPart     = "*"
	numbered    = "*#"
	mostGuesses = 3
)

var (
	jobPart = regexp.MustCompile(`(?i)^(?:jobs?(?:-?(?:ads?|offers?|openings?|postings?|details?|views?|listings?|descriptions?))?|positions?|open-?positions?|openings?|vacanc(?:y|ies)|careers?|internships?|roles?|` +
		`stellen?|stellenangebote?|stellenanzeigen?|stellenausschreibung(?:en)?|karriere|praktik(?:um|a)|offres?(?:-(?:d-)?emplois?)?|emplois?|postes?|stages?|recrutement|` +
		`ofertas?(?:-de-(?:empleo|trabajo|emprego))?|empleos?|trabajos?|vagas?|oferty?(?:-pracy)?|praca|vacatures?|lavoro|offerte?(?:-di)?(?:-lavoro)?|annunci?o?|jobb|stillinger|ledige-stillinger|apply|o)$`)
	languagePart = regexp.MustCompile(`^[a-z]{2}(?:[-_][a-zA-Z]{2,3})?$`)
	english      = regexp.MustCompile(`^en(?:[-_][a-zA-Z]{2,3})?$`)
	idKey        = regexp.MustCompile(`(?i)job|id$|^(?:pid|nr|ref|offer|offre|stelle|vacancy|position)`)
	realWords    = regexp.MustCompile(`\b\pL{3,}\b.*\b\pL{3,}\b`)
)

func fixedPart(s string) bool { return jobPart.MatchString(s) || languagePart.MatchString(s) }

func hasNumber(s string) bool { return strings.ContainsFunc(s, unicode.IsDigit) }

func partsOf(u *url.URL) []string { return strings.Split(strings.Trim(u.Path, "/"), "/") }

// patternOf learns from one job which parts of an address change from job to job. The
// others are the addresses that the site lists.
func patternOf(example *url.URL, others []*url.URL) pattern {
	parts := partsOf(example)
	last := len(parts) - 1
	if key := jobKey(example.Query()); key != "" && !hasNumber(parts[last]) {
		return pattern("/" + strings.Join(parts, "/") + "?" + key + "=" + anyPart)
	}
	var alike [][]string
	for _, u := range others {
		if p := partsOf(u); u.Path != example.Path && sameShape(parts, p) {
			alike = append(alike, p)
		}
	}
	out := slices.Clone(parts)
	named, free := false, false
	for i, part := range parts {
		named = named || jobPart.MatchString(part)
		changes := i == last || hasNumber(part)
		if len(alike) > 0 {
			changes = slices.ContainsFunc(alike, func(p []string) bool { return p[i] != part })
		}
		if changes && !fixedPart(part) {
			out[i], free = anyPart, true
		}
	}
	if !free {
		out[last] = anyPart
	}
	if out[last] == anyPart && !named && hasNumber(parts[last]) {
		out[last] = numbered
	}
	return pattern("/" + strings.Join(out, "/"))
}

func sameShape(parts, other []string) bool {
	if len(parts) != len(other) {
		return false
	}
	for i, p := range parts {
		if fixedPart(p) && other[i] != p {
			return false
		}
	}
	return true
}

func jobKey(q url.Values) string {
	var keys []string
	for k := range q {
		if idKey.MatchString(k) && q.Get(k) != "" {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	return first(keys)
}

// guesses finds the addresses that could be jobs when no job is known: the ones with a
// part such as "jobs" before their end. The most common comes first, and of a site in
// many languages the English part.
func guesses(all []*url.URL) []pattern {
	groups := map[string][]*url.URL{}
	weight := map[string]int{}
	for _, u := range all {
		parts := partsOf(u)
		at := slices.IndexFunc(parts, jobPart.MatchString)
		if at < 0 || at == len(parts)-1 && jobKey(u.Query()) == "" {
			continue
		}
		for i, p := range parts {
			if !fixedPart(p) {
				parts[i] = anyPart
			}
		}
		key := strings.Join(parts, "/")
		groups[key] = append(groups[key], u)
		if weight[key]++; slices.ContainsFunc(parts, english.MatchString) {
			weight[key]++
		}
	}
	var keys []string
	for k, list := range groups {
		if len(list) >= 2 {
			keys = append(keys, k)
		}
	}
	slices.SortFunc(keys, func(a, b string) int {
		return cmp.Or(weight[b]-weight[a], strings.Compare(a, b))
	})
	var out []pattern
	for _, k := range keys[:min(len(keys), mostGuesses)] {
		out = append(out, patternOf(slices.MaxFunc(groups[k], byDetail), all))
	}
	return out
}

// under returns the addresses below a page, such as the part of a site in one language.
func under(page *url.URL, all []*url.URL) []*url.URL {
	start := strings.TrimSuffix(page.Path, "/") + "/"
	return slices.DeleteFunc(slices.Clone(all), func(u *url.URL) bool { return !strings.HasPrefix(u.Path, start) })
}

// byDetail puts "/jobs/backend-intern-123" over "/jobs/berlin".
func byDetail(a, b *url.URL) int { return detail(a) - detail(b) }

func detail(u *url.URL) int {
	parts := partsOf(u)
	last := parts[len(parts)-1]
	n := min(strings.Count(last, "-")+strings.Count(last, "_"), 5)
	if hasNumber(last + u.RawQuery) {
		n += 3
	}
	return n
}

func (p pattern) fits(u *url.URL) bool {
	path, query, asks := strings.Cut(string(p), "?")
	if asks {
		key, _, _ := strings.Cut(query, "=")
		return "/"+strings.Trim(u.Path, "/") == path && u.Query().Get(key) != ""
	}
	want, got := strings.Split(strings.Trim(path, "/"), "/"), partsOf(u)
	if len(want) != len(got) {
		return false
	}
	for i, w := range want {
		switch {
		case w == numbered && !hasNumber(got[i]), w != numbered && w != anyPart && w != got[i], got[i] == "":
			return false
		}
	}
	return true
}

// words are the parts of an address that change, which often hold the title of the job.
func (p pattern) words(u *url.URL) string {
	path, _, asks := strings.Cut(string(p), "?")
	if asks {
		return ""
	}
	want, got := strings.Split(strings.Trim(path, "/"), "/"), partsOf(u)
	var out []string
	for i, w := range want {
		if i < len(got) && (w == anyPart || w == numbered) {
			out = append(out, got[i])
		}
	}
	return strings.NewReplacer("-", " ", "_", " ", "+", " ", ".", " ").Replace(strings.Join(out, " "))
}
