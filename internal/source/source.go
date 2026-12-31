// Package source opens a job link. It prefers the employer's official job feed, then
// reads the page, and last looks at the page through the user's own browser.
package source

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/DalyChouikh/jobproof/internal/place"
	"github.com/DalyChouikh/jobproof/internal/posting"
)

const (
	maxBody  = 64 << 20 // one large company's job list on Ashby is 15 MB
	mostHops = 5
)

// Browser shows a page the way a person sees it, for pages that stay empty without one.
type Browser interface {
	Open(ctx context.Context, link string) (address, content string, err error)
}

type Reader struct {
	Client    *http.Client
	Now       func() time.Time
	UserAgent string
	Browser   Browser // nil on a computer without a usable one
	seen      *sync.Map
	pause     time.Duration // before each job page of a site that didn't invite programs
	longPause time.Duration // before each question to a site that asks for slow visitors
}

// remembering is for looking around on a site without asking twice for the same page.
func (r *Reader) remembering() *Reader {
	c := *r
	c.Browser, c.seen = nil, &sync.Map{}
	return &c
}

func New(version string) *Reader {
	return &Reader{
		Client:    &http.Client{Timeout: 25 * time.Second, CheckRedirect: checkRedirect},
		Now:       time.Now,
		UserAgent: "jobproof/" + version + " (+https://github.com/DalyChouikh/jobproof)",
		pause:     300 * time.Millisecond,
		longPause: euresPause,
	}
}

var ErrNeverOpened = errors.New("LinkedIn doesn't allow automatic reading, so jobproof never opens it")

var ErrGeneralPage = errors.New("this is a general page, not one job. Open the job and copy its own link")

func NeverOpened(link string) bool {
	u, err := url.Parse(link)
	return err == nil && neverOpened(u.Hostname())
}

func neverOpened(host string) bool {
	host = strings.ToLower(host)
	return host == "linkedin.com" || strings.HasSuffix(host, ".linkedin.com") || host == "lnkd.in"
}

func checkRedirect(next *http.Request, before []*http.Request) error {
	if neverOpened(next.URL.Hostname()) {
		return ErrNeverOpened
	}
	if len(before) >= 10 {
		return errors.New("it sends me in circles")
	}
	return nil
}

type page struct {
	status        int
	final         *url.URL
	body          []byte
	contentType   string
	asksForPerson bool
}

const secondTry = 700 * time.Millisecond

// get asks once more after a hiccup of the site or the connection.
func (r *Reader) get(ctx context.Context, link, accept string) (page, error) {
	if r.seen != nil {
		if pg, ok := r.seen.Load(link); ok {
			return pg.(page), nil
		}
	}
	pg, err := r.getOnce(ctx, link, accept)
	if hiccup(pg, err) {
		if !wait(ctx, secondTry) {
			return page{}, ctx.Err()
		}
		pg, err = r.getOnce(ctx, link, accept)
	}
	if r.seen != nil && err == nil {
		r.seen.Store(link, pg)
	}
	return pg, err
}

// wait returns false when there is nothing to wait for any more.
func wait(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

func hiccup(pg page, err error) bool {
	if err == nil {
		return pg.status == http.StatusBadGateway || pg.status == http.StatusServiceUnavailable || pg.status == http.StatusGatewayTimeout
	}
	var broken *net.OpError
	return !slow(err) && (errors.As(err, &broken) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF))
}

func slow(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout() || errors.Is(err, context.DeadlineExceeded)
}

func (r *Reader) getOnce(ctx context.Context, link, accept string) (page, error) {
	return r.once(ctx, http.MethodGet, link, accept, nil)
}

func (r *Reader) once(ctx context.Context, method, link, accept string, body io.Reader) (page, error) {
	req, err := http.NewRequestWithContext(ctx, method, link, body)
	if err != nil {
		return page{}, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("User-Agent", r.UserAgent)
	req.Header.Set("Accept", accept)
	req.Header.Set("Accept-Language", "en;q=0.9, *;q=0.5")
	client := *r.Client
	client.Jar, _ = cookiejar.New(nil) // some sites go in circles until their cookie comes back
	res, err := client.Do(req)
	if err != nil {
		return page{}, err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, maxBody))
	if err != nil {
		return page{}, err
	}
	return page{res.StatusCode, res.Request.URL, b, res.Header.Get("Content-Type"), res.Header.Get("Cf-Mitigated") == "challenge"}, nil
}

// Read opens a link and returns the job. A page that can't be read is not an
// error: the posting then has the status Unknown and says why.
func (r *Reader) Read(ctx context.Context, link string) (*posting.Posting, error) {
	link, err := Clean(link)
	if err != nil {
		return nil, err
	}
	p, _, err := r.follow(ctx, link)
	switch {
	case errors.Is(err, ErrNeverOpened):
		return nil, err
	case err != nil:
		return r.failed(ctx, p.URL, err)
	}
	r.finish(p)
	return p, nil
}

// follow also returns the link where the job was found in the end. After an error the
// posting has only its address.
func (r *Reader) follow(ctx context.Context, link string) (*posting.Posting, string, error) {
	address := link
	for hop := 0; ; hop++ {
		u, _ := url.Parse(link)
		if neverOpened(u.Hostname()) {
			return &posting.Posting{URL: address}, link, ErrNeverOpened
		}
		p, next, err := r.look(ctx, u)
		if err != nil {
			return &posting.Posting{URL: address}, link, err
		}
		if next.link == "" || next.link == link || hop == mostHops {
			p.URL = address
			return p, link, nil
		}
		if link = next.link; next.moved {
			address = link
		}
	}
}

// hopTo is where a link leads: the page moved, or it shows the job from elsewhere.
type hopTo struct {
	link  string
	moved bool
}

// look tries the official feed first. A feed can miss a job that has a page all the
// same, so the page has the last word when a feed doesn't know the job.
func (r *Reader) look(ctx context.Context, u *url.URL) (*posting.Posting, hopTo, error) {
	p := &posting.Posting{URL: u.String(), Status: posting.Unknown}
	read := feed(u)
	if read == nil {
		next, err := r.webPage(ctx, p, r.Browser)
		return p, next, err
	}
	feedErr := read(r, ctx, p)
	if feedErr == nil && p.Text != "" || ctx.Err() != nil {
		return p, hopTo{}, feedErr
	}
	open := r.Browser
	if p.Status == posting.Closed {
		open = nil
	}
	seen := &posting.Posting{URL: p.URL, Company: p.Company, Status: posting.Unknown}
	next, err := r.webPage(ctx, seen, open)
	switch {
	case p.Status == posting.Closed && (err != nil || seen.Status != posting.Open || !looksLikeJob(seen.Text)):
		return p, hopTo{}, nil
	case err != nil && feedErr == nil:
		return p, hopTo{}, nil
	}
	return seen, next, err
}

func (r *Reader) failed(ctx context.Context, address string, err error) (*posting.Posting, error) {
	switch {
	case errors.Is(err, ErrNeverOpened):
		return nil, ErrNeverOpened
	case errors.Is(err, ErrGeneralPage):
		return nil, ErrGeneralPage
	case errors.Is(ctx.Err(), context.Canceled):
		return nil, ctx.Err()
	}
	return &posting.Posting{URL: address, Status: posting.Unknown, StatusProof: why(err)}, nil
}

func why(err error) string {
	var name *net.DNSError
	var certificate *tls.CertificateVerificationError
	var request *url.Error
	switch {
	case errors.As(err, &name) && name.IsNotFound:
		return "I can't find this site; check the link and your internet connection"
	case slow(err):
		return "the site took too long to answer"
	case errors.As(err, &certificate):
		return "the site's security certificate isn't valid"
	case errors.As(err, &request):
		err = request.Err
	}
	return "the page didn't load: " + err.Error()
}

var remote = regexp.MustCompile(`(?i)\bremote\b`)

// htmlLeft finds an ad that its board escaped twice.
var htmlLeft = regexp.MustCompile(`</(?:p|li|ul|div|strong|h\d)>`)

func (r *Reader) finish(p *posting.Posting) {
	if htmlLeft.MatchString(p.Text) {
		p.Text = posting.HTMLText(strings.ReplaceAll(p.Text, "\n", "<br>"))
	}
	p.Text, p.Title, p.Company, p.Location = posting.Tidy(p.Text), posting.Tidy(p.Title), posting.Tidy(p.Company), posting.Tidy(p.Location)
	if len(p.Countries) == 0 {
		p.Countries = place.Find(p.Location)
	}
	if remote.MatchString(p.Location) {
		p.Remote = true
	}
	if p.Status == posting.Open && p.Deadline != "" && p.Deadline < r.today() {
		p.Status, p.StatusProof = posting.Closed, "the deadline was "+p.Deadline
	}
	if p.Status == posting.Open {
		if m := closedPhrase(p.Text); m != "" {
			p.Status, p.StatusProof = posting.Closed, fmt.Sprintf("the page says %q", m)
		}
	}
}

func joined(parts ...string) string {
	var out []string
	for _, s := range parts {
		if s = strings.TrimSpace(s); s != "" && !(len(out) > 0 && out[len(out)-1] == s) {
			out = append(out, s)
		}
	}
	return strings.Join(out, ", ")
}

func first(l []string) string {
	if len(l) == 0 {
		return ""
	}
	return l[0]
}

const humanCheck = "the page asks for a human check, so I didn't go further"

// gone handles the answers that mean "no job here". It returns true when the
// posting is settled.
func gone(p *posting.Posting, pg page, who string) bool {
	status := pg.status
	switch {
	case pg.asksForPerson:
		p.StatusProof = humanCheck
		return true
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

func (r *Reader) today() string { return r.Now().Format(time.DateOnly) }

func (r *Reader) seenToday(p *posting.Posting, proof string) {
	p.Status, p.StatusProof, p.SeenOn = posting.Open, proof, r.today()
}

func title(slug string) string {
	s, err := url.PathUnescape(slug)
	if err != nil {
		s = slug
	}
	w := strings.FieldsFunc(s, func(c rune) bool { return c == '-' || c == '_' || c == ' ' })
	for i := range w {
		letters := []rune(w[i])
		w[i] = strings.ToUpper(string(letters[:1])) + string(letters[1:])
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
