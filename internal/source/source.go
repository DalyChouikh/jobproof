// Package source opens a job link. It prefers the employer's official job feed,
// and falls back to reading the page.
package source

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/DalyChouikh/jobproof/internal/place"
	"github.com/DalyChouikh/jobproof/internal/posting"
)

const maxBody = 64 << 20 // one large company's job list on Ashby is 15 MB

type Reader struct {
	Client    *http.Client
	Now       func() time.Time
	UserAgent string
	// Base replaces "https://" hosts in tests: host → server address.
	Base map[string]string
}

func New(version string) *Reader {
	return &Reader{
		Client:    &http.Client{Timeout: 25 * time.Second},
		Now:       time.Now,
		UserAgent: "jobproof/" + version + " (+https://github.com/DalyChouikh/jobproof)",
	}
}

var ErrNeverOpened = errors.New("LinkedIn doesn't allow automatic reading, so jobproof never opens it")

type page struct {
	status int
	final  *url.URL
	body   []byte
}

func (r *Reader) get(ctx context.Context, link, accept string) (page, error) {
	u, err := url.Parse(link)
	if err != nil {
		return page{}, err
	}
	if to, ok := r.Base[u.Host]; ok {
		t, _ := url.Parse(to)
		u.Scheme, u.Host = t.Scheme, t.Host
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return page{}, err
	}
	req.Header.Set("User-Agent", r.UserAgent)
	req.Header.Set("Accept", accept)
	req.Header.Set("Accept-Language", "en;q=0.9, *;q=0.5")
	res, err := r.Client.Do(req)
	if err != nil {
		return page{}, err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, maxBody))
	if err != nil {
		return page{}, err
	}
	return page{res.StatusCode, res.Request.URL, b}, nil
}

var trackers = regexp.MustCompile(`^(utm_.*|ref|refid|source|src|gh_src|lever-source|lever-origin|trk|fbclid|gclid|mc_.*)$`)

// Clean removes tracking from a link, so that the same job has the same address.
func Clean(link string) (string, error) {
	link = strings.TrimSpace(link)
	if !strings.Contains(link, "://") {
		link = "https://" + link
	}
	u, err := url.Parse(link)
	if err != nil || u.Host == "" || !strings.Contains(u.Host, ".") {
		return "", fmt.Errorf("%q isn't a link", link)
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return "", fmt.Errorf("only web links work, not %s", u.Scheme)
	}
	if ip := net.ParseIP(u.Hostname()); ip != nil && (ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()) {
		return "", errors.New("this link points to a private address")
	}
	u.Host, u.Fragment, u.User = strings.ToLower(u.Host), "", nil
	q := u.Query()
	for k := range q {
		if trackers.MatchString(strings.ToLower(k)) {
			q.Del(k)
		}
	}
	u.RawQuery = q.Encode()
	u.Path = strings.TrimSuffix(u.Path, "/")
	u.Path = strings.TrimSuffix(strings.TrimSuffix(u.Path, "/application"), "/apply")
	return u.String(), nil
}

// Read opens a link and returns the job. A page that can't be read is not an
// error: the posting then has the status Unknown and says why.
func (r *Reader) Read(ctx context.Context, link string) (*posting.Posting, error) {
	link, err := Clean(link)
	if err != nil {
		return nil, err
	}
	u, _ := url.Parse(link)
	host := strings.TrimPrefix(u.Host, "www.")
	p := &posting.Posting{URL: link, Status: posting.Unknown}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	switch {
	case host == "linkedin.com" || strings.HasSuffix(host, ".linkedin.com") || host == "lnkd.in":
		return nil, ErrNeverOpened
	case devJobs.MatchString(host) && len(parts) == 2 && parts[0] == "jobs":
		err = r.devJobs(ctx, p, host)
	case host == "jobs.ashbyhq.com" && len(parts) >= 2:
		err = r.ashby(ctx, p, parts[0], parts[1])
	case (host == "jobs.lever.co" || host == "jobs.eu.lever.co") && len(parts) >= 2:
		err = r.lever(ctx, p, host, parts[0], parts[1])
	case personioHost.MatchString(host) && len(parts) >= 2 && parts[0] == "job":
		err = r.personio(ctx, p, host, parts[1])
	default:
		err = r.webPage(ctx, p)
	}
	if err != nil {
		var ne net.Error
		if errors.As(err, &ne) || errors.Is(err, context.DeadlineExceeded) {
			p.Status, p.StatusProof = posting.Unknown, "the page didn't load: "+shortErr(err)
			return p, nil
		}
		return nil, err
	}
	r.finish(p)
	return p, nil
}

func shortErr(err error) string {
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	return err.Error()
}

var remote = regexp.MustCompile(`(?i)\bremote\b`)

func (r *Reader) finish(p *posting.Posting) {
	p.Text, p.Title, p.Company, p.Location = posting.Tidy(p.Text), posting.Tidy(p.Title), posting.Tidy(p.Company), posting.Tidy(p.Location)
	if len(p.Countries) == 0 {
		p.Countries = place.Find(p.Location)
	}
	if remote.MatchString(p.Location) {
		p.Remote = true
	}
	today := r.Now().Format("2006-01-02")
	if p.Status == posting.Open && p.Deadline != "" && p.Deadline < today {
		p.Status, p.StatusProof = posting.Closed, "the deadline was "+p.Deadline
	}
	if p.Status == posting.Open {
		if m := closedPhrase(p.Text); m != "" {
			p.Status, p.StatusProof = posting.Closed, fmt.Sprintf("the page says %q", m)
		}
	}
}

func first(l []string) string {
	if len(l) == 0 {
		return ""
	}
	return l[0]
}

// gone handles the answers that mean "no job here". It returns true when the
// posting is settled.
func gone(p *posting.Posting, status int, who string) bool {
	switch {
	case status == http.StatusNotFound || status == http.StatusGone:
		p.Status, p.StatusProof = posting.Closed, fmt.Sprintf("the page is gone (%d) on %s", status, who)
		return true
	case status == http.StatusUnauthorized || status == http.StatusForbidden || status == http.StatusTooManyRequests:
		p.StatusProof = fmt.Sprintf("%s refused automatic reading (%d)", who, status)
		return true
	case status >= 400:
		p.StatusProof = fmt.Sprintf("%s answered with an error (%d)", who, status)
		return true
	}
	return false
}

func (r *Reader) seenToday(p *posting.Posting, proof string) {
	p.Status, p.StatusProof, p.SeenOn = posting.Open, proof, r.Now().Format("2006-01-02")
}

func title(slug string) string {
	s, err := url.PathUnescape(slug)
	if err != nil {
		s = slug
	}
	w := strings.FieldsFunc(s, func(c rune) bool { return c == '-' || c == '_' || c == ' ' })
	for i := range w {
		w[i] = strings.ToUpper(w[i][:1]) + w[i][1:]
	}
	return strings.Join(w, " ")
}

var closedRE = regexp.MustCompile(`(?i)(no longer (?:accepting applications|available|active|open|exists|posted)|not accepting applications|(?:position|job|role|vacancy|posting) (?:has been|is|was) (?:already )?(?:filled|closed|expired|removed|unavailable)|this (?:job|position|posting) (?:has )?(?:expired|closed)|job (?:posting )?not found|applications (?:are|have) (?:now )?closed|(?:stellenanzeige|stelle|position|job) ist (?:abgelaufen|besetzt|nicht mehr verfügbar)|nicht mehr verfügbar|gibt es nicht mehr|bereits besetzt|n['’]est plus (?:disponible|en ligne|active?)|offre (?:expirée|pourvue|clôturée)|poste (?:pourvu|a été pourvu)|ya no está disponible|oferta (?:cerrada|caducada)|wygasł[ao]?)`)

func closedPhrase(text string) string {
	for _, s := range posting.Sentences(text) {
		if len([]rune(s)) < 200 { // long sentences talk about something else
			if m := closedRE.FindString(s); m != "" {
				return m
			}
		}
	}
	return ""
}
