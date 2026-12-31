package source

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strings"
)

var (
	trackers   = regexp.MustCompile(`^(utm_.*|ref|refid|source|src|gh_src|lever-source|lever-origin|trk|fbclid|gclid|mc_.*)$`)
	linkInText = regexp.MustCompile(`(?i)https?://[^\s<>"“”«»]+`)
	route      = regexp.MustCompile(`^!?/|^!`) // a part after # that chooses the page, as in #/jobs/12
	applyForm  = regexp.MustCompile(`^(/[^/]+/.+)/(?:apply|application)$`)
)

// Clean finds the link in what was pasted, and removes tracking from it, so that the
// same job has the same address.
func Clean(pasted string) (string, error) {
	link := strings.TrimSpace(pasted)
	if in := linkInText.FindString(link); in != "" {
		link = in
	}
	link = strings.TrimRight(strings.Trim(link, `<>"'`), ".,;:!?*'")
	if !strings.Contains(link, "(") {
		link = strings.TrimRight(link, ")].,;")
	}
	if !strings.Contains(link, "://") {
		link = "https://" + link
	}
	u, err := url.Parse(link)
	if err != nil || u.Host == "" || !strings.Contains(u.Host, ".") {
		return "", fmt.Errorf("%q isn't a link", strings.TrimSpace(pasted))
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return "", fmt.Errorf("only web links work, not %s", u.Scheme)
	}
	if ip := net.ParseIP(u.Hostname()); ip != nil && (ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()) {
		return "", errors.New("this link points to a private address")
	}
	if inner := wrapped(u); inner != "" {
		return Clean(inner)
	}
	u.Host, u.User = strings.ToLower(u.Host), nil
	if !route.MatchString(u.Fragment) {
		u.Fragment, u.RawFragment = "", ""
	}
	q := u.Query()
	for k := range q {
		if trackers.MatchString(strings.ToLower(k)) {
			q.Del(k)
		}
	}
	if u.Host == himalayasHost && himalayasPath(strings.Split(strings.Trim(u.Path, "/"), "/")) != "" {
		q.Set("utm_source", "api") // its terms want this on the links that its API gives
	}
	if euresID(u) != "" {
		q = url.Values{"lang": {"en"}}
	}
	u.RawQuery = q.Encode()
	u.Path = strings.TrimSuffix(u.Path, "/")
	u.Path = applyForm.ReplaceAllString(u.Path, "$1")
	u.RawPath = ""
	return u.String(), nil
}

// wrapped returns the link inside a link that mail programs, search engines and
// social sites put around it.
func wrapped(u *url.URL) string {
	host, q := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www."), u.Query()
	var inner string
	switch {
	case strings.HasPrefix(host, "google.") && u.Path == "/url":
		if inner = q.Get("q"); inner == "" {
			inner = q.Get("url")
		}
	case strings.HasSuffix(host, ".safelinks.protection.outlook.com"), neverOpened(host):
		inner = q.Get("url")
	case host == "l.facebook.com" || host == "l.instagram.com":
		inner = q.Get("u")
	}
	if linkInText.MatchString(inner) {
		return inner
	}
	return ""
}
