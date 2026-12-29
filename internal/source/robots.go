package source

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	ourName   = "jobproof"
	everybody = "*"
)

// robots is what a site asks of programs in its robots.txt, read as RFC 9309 says.
type robots struct {
	rules    []robotsRule
	delay    time.Duration
	sitemaps []string
}

type robotsRule struct {
	allow  bool
	length int
	path   *regexp.Regexp
}

func newRule(allow bool, path string) robotsRule {
	start, toTheEnd := strings.CutSuffix(path, "$")
	pattern := "^" + strings.ReplaceAll(regexp.QuoteMeta(start), `\*`, ".*")
	if toTheEnd {
		pattern += "$"
	}
	return robotsRule{allow, len(path), regexp.MustCompile(pattern)}
}

// robotsOf fails when the site can't tell right now, which means "stay away".
func (r *Reader) robotsOf(ctx context.Context, u *url.URL) (robots, error) {
	pg, err := r.get(ctx, u.Scheme+"://"+u.Host+"/robots.txt", "text/plain")
	switch {
	case err != nil:
		return robots{}, errors.New(why(err))
	case pg.asksForPerson || pg.status >= http.StatusInternalServerError || pg.status == http.StatusTooManyRequests:
		return robots{}, errNoAnswer
	case pg.status != http.StatusOK:
		return robots{}, nil
	}
	return parseRobots(string(pg.body)), nil
}

func parseRobots(text string) robots {
	groups := map[string]*robots{}
	group := func(name string) *robots {
		if groups[name] == nil {
			groups[name] = &robots{}
		}
		return groups[name]
	}
	var out robots
	var names []string
	rulesBegan := false
	for _, line := range strings.Split(strings.TrimPrefix(text, "\ufeff"), "\n") {
		line, _, _ = strings.Cut(line, "#")
		field, value, ok := strings.Cut(line, ":")
		if value = strings.TrimSpace(value); !ok {
			continue
		}
		switch field = strings.ToLower(strings.TrimSpace(field)); field {
		case "user-agent":
			if rulesBegan {
				names, rulesBegan = nil, false
			}
			name, _, _ := strings.Cut(strings.ToLower(value), "/")
			names = append(names, name)
			group(name)
		case "allow", "disallow":
			rulesBegan = true
			for _, n := range names {
				if value != "" {
					group(n).rules = append(group(n).rules, newRule(field == "allow", value))
				}
			}
		case "crawl-delay":
			rulesBegan = true
			if seconds, err := strconv.ParseFloat(value, 64); err == nil && seconds > 0 {
				for _, n := range names {
					group(n).delay = time.Duration(seconds * float64(time.Second))
				}
			}
		case "sitemap":
			out.sitemaps = append(out.sitemaps, value)
		}
	}
	ours := groups[ourName]
	if ours == nil {
		ours = group(everybody)
	}
	out.rules, out.delay = ours.rules, ours.delay
	return out
}

// allows follows the longest rule that fits. Of two that are as long, "allow" wins.
func (b robots) allows(u *url.URL) bool {
	address := u.EscapedPath()
	if address == "" {
		address = "/"
	}
	if u.RawQuery != "" {
		address += "?" + u.RawQuery
	}
	allowed, longest := true, -1
	for _, rule := range b.rules {
		if (rule.length > longest || rule.length == longest && rule.allow) && rule.path.MatchString(address) {
			allowed, longest = rule.allow, rule.length
		}
	}
	return allowed
}
