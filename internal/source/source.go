// Package source opens a job link. It prefers the employer's official job feed,
// and falls back to reading the page.
package source

import (
	"context"
	"encoding/json"
	"encoding/xml"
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
	"github.com/DalyChouikh/jobproof/internal/when"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

const maxBody = 8 << 20

// Reader opens links.
type Reader struct {
	Client    *http.Client
	Now       func() time.Time
	UserAgent string
	// Base replaces "https://" hosts in tests: host → server address.
	Base map[string]string
}

// New returns a Reader that tells websites who it is.
func New(version string) *Reader {
	return &Reader{
		Client:    &http.Client{Timeout: 25 * time.Second},
		Now:       time.Now,
		UserAgent: "jobproof/" + version + " (+https://github.com/DalyChouikh/jobproof)",
	}
}

// ErrNeverOpened is returned for sites jobproof leaves to the user.
var ErrNeverOpened = errors.New("LinkedIn doesn't allow automatic reading, so jobproof never opens it. Copy the text of the job and use --text")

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

// finish applies what is true for every source: a passed deadline closes a job,
// and the countries come from the location.
func (r *Reader) finish(p *posting.Posting) {
	p.Text, p.Title, p.Company, p.Location = posting.Tidy(p.Text), posting.Tidy(p.Title), posting.Tidy(p.Company), posting.Tidy(p.Location)
	if len(p.Countries) == 0 {
		p.Countries = place.Find(p.Location)
	}
	if regexp.MustCompile(`(?i)\bremote\b`).MatchString(p.Location) {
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

/* ---------- Dev Jobs boards ---------- */

var devJobs = regexp.MustCompile(`^(germanydevjobs|francedevjobs|spain-devjobs|poland-devjobs)\.com$`)

var devNames = map[string]string{"germanydevjobs.com": "Germany Dev Jobs", "francedevjobs.com": "France Dev Jobs", "spain-devjobs.com": "Spain Dev Jobs", "poland-devjobs.com": "Poland Dev Jobs"}

// devJobs reads the plain-text copy the boards offer for every job (".md").
func (r *Reader) devJobs(ctx context.Context, p *posting.Posting, host string) error {
	p.Source = devNames[host]
	pg, err := r.get(ctx, strings.TrimSuffix(p.URL, ".md")+".md", "text/markdown, text/plain")
	if err != nil {
		return err
	}
	p.URL = strings.TrimSuffix(p.URL, ".md")
	if gone(p, pg.status, p.Source) {
		return nil
	}
	md := string(pg.body)
	head, rest, _ := strings.Cut(md, "## ")
	if m := regexp.MustCompile(`(?m)^#\s+(.+?)\s+at\s+([^\n]+)$`).FindStringSubmatch(head); m != nil {
		p.Title, p.Company = m[1], m[2]
	}
	if m := regexp.MustCompile(`Posted (\d{1,2} \pL+ 20\d\d)`).FindStringSubmatch(head); m != nil {
		p.PostedOn = first(when.Dates(m[1]))
	}
	if m := regexp.MustCompile(`(?i)Last checked on the employer.s career site:\s*(\d{1,2} \pL+ 20\d\d)`).FindStringSubmatch(head); m != nil {
		p.SeenOn = first(when.Dates(m[1]))
	}
	var board, text string
	for _, sec := range strings.Split("## "+rest, "\n## ") {
		name, body, _ := strings.Cut(strings.TrimPrefix(sec, "## "), "\n")
		switch strings.ToLower(strings.TrimSpace(name)) {
		case "facts":
			for _, l := range strings.Split(body, "\n") {
				l = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(l), "- "))
				k, v, ok := strings.Cut(l, ": ")
				v = markdown(v)
				if !ok {
					continue
				}
				switch strings.ToLower(k) {
				case "company":
					p.Company = v
				case "location":
					p.Location = v
				case "workplace":
					p.Remote = strings.EqualFold(v, "remote")
				case "employment type":
					p.Employment = v
				case "not mentioned in the job post", "skills":
				default:
					board += "- " + k + ": " + v + "\n"
				}
			}
		case "job description":
			text = markdown(body)
		}
	}
	if board != "" {
		text = "Facts listed by the job board:\n" + board + "\n" + text
	}
	p.Text = text
	if p.Title == "" || !regexp.MustCompile(`(?i)\bopen job\b`).MatchString(head) {
		p.StatusProof = p.Source + " doesn't say that the job is open"
		return nil
	}
	limit := r.Now().AddDate(0, 0, -7).Format("2006-01-02")
	switch {
	case p.SeenOn == "":
		p.StatusProof = p.Source + " lists it, but doesn't say when it last checked the employer's site"
	case p.SeenOn < limit:
		p.StatusProof = p.Source + " last saw it on the employer's site on " + p.SeenOn
	default:
		p.Status, p.StatusProof = posting.Open, p.Source+" saw it on the employer's site on "+p.SeenOn
	}
	return nil
}

var mdLink = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)

func markdown(s string) string {
	s = mdLink.ReplaceAllString(s, "$1")
	return strings.ReplaceAll(strings.ReplaceAll(s, "**", ""), "__", "")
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

/* ---------- Ashby ---------- */

func (r *Reader) ashby(ctx context.Context, p *posting.Posting, org, id string) error {
	p.Source = "Ashby"
	pg, err := r.get(ctx, "https://api.ashbyhq.com/posting-api/job-board/"+url.PathEscape(org), "application/json")
	if err != nil {
		return err
	}
	if gone(p, pg.status, "Ashby") {
		return nil
	}
	var list struct {
		Jobs []struct {
			ID, Title, Location, EmploymentType, PublishedAt, DescriptionPlain, DescriptionHTML string
			WorkplaceType                                                                       string
			IsRemote                                                                            bool
			SecondaryLocations                                                                  []struct{ Location string }
			Address                                                                             struct {
				PostalAddress struct{ AddressCountry string }
			}
		}
	}
	if err := json.Unmarshal(pg.body, &list); err != nil {
		p.StatusProof = "Ashby's list of jobs couldn't be read"
		return nil
	}
	for _, j := range list.Jobs {
		if !strings.EqualFold(j.ID, id) {
			continue
		}
		p.Title, p.Company, p.Location, p.Employment = j.Title, title(org), j.Location, j.EmploymentType
		for _, l := range j.SecondaryLocations {
			p.Location += "; " + l.Location
		}
		p.Countries = place.Find(p.Location + "; " + j.Address.PostalAddress.AddressCountry)
		p.Remote = strings.EqualFold(j.WorkplaceType, "remote")
		if p.Text = j.DescriptionPlain; p.Text == "" {
			p.Text = posting.HTMLText(j.DescriptionHTML)
		}
		if len(j.PublishedAt) >= 10 {
			p.PostedOn = j.PublishedAt[:10]
		}
		r.seenToday(p, "it is in "+p.Company+"'s own list of open jobs today")
		return nil
	}
	p.Company = title(org)
	p.Status, p.StatusProof = posting.Closed, "it is no longer in "+p.Company+"'s own list of open jobs"
	return nil
}

func (r *Reader) seenToday(p *posting.Posting, proof string) {
	p.Status, p.StatusProof, p.SeenOn = posting.Open, proof, r.Now().Format("2006-01-02")
}

// title makes a readable company name from an address: "avelios-medical".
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

/* ---------- Lever ---------- */

func (r *Reader) lever(ctx context.Context, p *posting.Posting, host, org, id string) error {
	p.Source, p.Company = "Lever", title(org)
	api := "https://api.lever.co"
	if strings.Contains(host, ".eu.") {
		api = "https://api.eu.lever.co"
	}
	pg, err := r.get(ctx, api+"/v0/postings/"+url.PathEscape(org)+"/"+url.PathEscape(id), "application/json")
	if err != nil {
		return err
	}
	if gone(p, pg.status, "Lever") {
		return nil
	}
	var j struct {
		Text, DescriptionPlain, AdditionalPlain, OpeningPlain, Country, WorkplaceType string
		CreatedAt                                                                     int64
		Categories                                                                    struct {
			Commitment, Location string
			AllLocations         []string
		}
		Lists []struct{ Text, Content string }
	}
	if err := json.Unmarshal(pg.body, &j); err != nil || j.Text == "" {
		p.StatusProof = "Lever's answer couldn't be read"
		return nil
	}
	p.Title, p.Location, p.Employment = j.Text, j.Categories.Location, j.Categories.Commitment
	if len(j.Categories.AllLocations) > 1 {
		p.Location = strings.Join(j.Categories.AllLocations, "; ")
	}
	p.Remote = strings.EqualFold(j.WorkplaceType, "remote")
	p.Countries = place.Find(p.Location)
	if c := place.Code(j.Country); c != "" && !place.Has(p.Countries, c) {
		p.Countries = append(p.Countries, c)
	}
	text := []string{j.OpeningPlain, j.DescriptionPlain}
	for _, l := range j.Lists {
		text = append(text, l.Text, posting.HTMLText(l.Content))
	}
	p.Text = strings.Join(append(text, j.AdditionalPlain), "\n\n")
	if j.CreatedAt > 0 {
		p.PostedOn = time.UnixMilli(j.CreatedAt).UTC().Format("2006-01-02")
	}
	r.seenToday(p, "it is in "+p.Company+"'s own job feed today")
	return nil
}

/* ---------- Personio ---------- */

var personioHost = regexp.MustCompile(`^[a-z0-9-]+\.jobs\.personio\.(de|com)$`)

func (r *Reader) personio(ctx context.Context, p *posting.Posting, host, id string) error {
	p.Source, p.Company = "Personio", title(strings.SplitN(host, ".", 2)[0])
	pg, err := r.get(ctx, "https://"+host+"/xml", "application/xml, text/xml")
	if err != nil {
		return err
	}
	if gone(p, pg.status, "Personio") {
		return nil
	}
	var feed struct {
		Position []struct {
			ID             string   `xml:"id"`
			Name           string   `xml:"name"`
			Subcompany     string   `xml:"subcompany"`
			Office         string   `xml:"office"`
			More           []string `xml:"additionalOffices>office"`
			EmploymentType string   `xml:"employmentType"`
			CreatedAt      string   `xml:"createdAt"`
			Parts          []struct {
				Name  string `xml:"name"`
				Value string `xml:"value"`
			} `xml:"jobDescriptions>jobDescription"`
		} `xml:"position"`
	}
	if err := xml.Unmarshal(pg.body, &feed); err != nil {
		p.StatusProof = "Personio's list of jobs couldn't be read"
		return nil
	}
	for _, j := range feed.Position {
		if strings.TrimSpace(j.ID) != id {
			continue
		}
		p.Title, p.Employment = j.Name, j.EmploymentType
		p.Location = strings.Join(append([]string{j.Office}, j.More...), "; ")
		if s := strings.TrimSpace(j.Subcompany); s != "" {
			p.Company = s
		}
		var text []string
		for _, d := range j.Parts {
			text = append(text, d.Name, posting.HTMLText(d.Value))
		}
		p.Text = strings.Join(text, "\n\n")
		if len(j.CreatedAt) >= 10 {
			p.PostedOn = j.CreatedAt[:10]
		}
		r.seenToday(p, "it is in "+p.Company+"'s own list of open jobs today")
		return nil
	}
	p.Status, p.StatusProof = posting.Closed, "it is no longer in "+p.Company+"'s own list of open jobs"
	return nil
}

/* ---------- any other page ---------- */

var (
	applyWords = regexp.MustCompile(`(?i)\b(apply|application form|submit your application|bewerben|bewerbung|postuler|candidater|je postule|solicitar|inscribirme|aplicar|aplikuj|solliciteer|candidatar)\b`)
	robotCheck = regexp.MustCompile(`(?i)(verify (?:that )?you are (?:a )?human|are you a robot|captcha|just a moment\.\.\.|access denied|enable javascript|unusual traffic|checking your browser|pardon our interruption)`)
	listPath   = regexp.MustCompile(`(?i)^/?([a-z]{2}(-[a-z]{2})?/?)?(careers?|jobs?|karriere|stellenangebote|open-positions|vacancies|carrieres?|emploi|search|home)?/?$`)
)

func (r *Reader) webPage(ctx context.Context, p *posting.Posting) error {
	u, _ := url.Parse(p.URL)
	p.Source = strings.TrimPrefix(u.Host, "www.")
	pg, err := r.get(ctx, p.URL, "text/html, application/xhtml+xml")
	if err != nil {
		return err
	}
	if gone(p, pg.status, p.Source) {
		return nil
	}
	doc, err := html.Parse(strings.NewReader(string(pg.body)))
	if err != nil {
		p.StatusProof = "the page couldn't be read"
		return nil
	}
	if pg.final != nil && pg.final.Path != u.Path && len(u.Path) > 1 && listPath.MatchString(pg.final.Path) && pg.final.RawQuery == "" {
		p.Status, p.StatusProof = posting.Closed, "the link now goes to a general page: "+pg.final.String()
		return nil
	}
	m := meta(doc)
	job := jobPosting(doc)
	if job != nil {
		job.fill(p)
	}
	if p.Title == "" {
		if p.Title = m["og:title"]; p.Title == "" {
			p.Title = m["title"]
		}
	}
	if p.Company == "" {
		p.Company = m["og:site_name"]
	}
	if body := NodeMain(doc); len([]rune(p.Text)) < 300 && len(body) > len(p.Text) {
		p.Text = body
	}
	whole := posting.NodeText(doc)
	if c := closedPhrase(whole); c != "" {
		p.Status, p.StatusProof = posting.Closed, fmt.Sprintf("the page says %q", c)
		return nil
	}
	short := len([]rune(p.Text)) < 300 && job == nil
	switch {
	case short && robotCheck.MatchString(whole+" "+m["title"]):
		p.Text, p.StatusProof = "", "the page asks for a human check, so I didn't go further"
	case short:
		p.Text, p.StatusProof = "", "the page is almost empty without a browser"
	case job != nil:
		r.seenToday(p, "the page still shows the job")
	case applyWords.MatchString(whole):
		r.seenToday(p, "the page shows the job and a way to apply")
	default:
		p.StatusProof = "the page shows no way to apply"
	}
	return nil
}

// NodeMain returns the text of the main part of a page.
func NodeMain(doc *html.Node) string {
	var best string
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && (n.DataAtom == atom.Main || n.DataAtom == atom.Article) {
			if t := posting.NodeText(n); len(t) > len(best) {
				best = t
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	if len([]rune(best)) < 300 {
		return posting.NodeText(doc)
	}
	return best
}

func meta(doc *html.Node) map[string]string {
	out := map[string]string{}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch n.DataAtom {
			case atom.Title:
				if n.FirstChild != nil && out["title"] == "" {
					out["title"] = strings.TrimSpace(n.FirstChild.Data)
				}
			case atom.Meta:
				var k, v string
				for _, a := range n.Attr {
					switch a.Key {
					case "property", "name":
						k = strings.ToLower(a.Val)
					case "content":
						v = a.Val
					}
				}
				if k != "" && out[k] == "" {
					out[k] = v
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return out
}

// ldJob is the schema.org JobPosting that many career pages carry for search
// engines. Its fields can be a value or a list, so they are read loosely.
type ldJob map[string]any

func jobPosting(doc *html.Node) ldJob {
	var found ldJob
	var look func(v any)
	look = func(v any) {
		switch x := v.(type) {
		case []any:
			for _, y := range x {
				look(y)
			}
		case map[string]any:
			for _, t := range texts(x["@type"]) {
				if t == "JobPosting" && found == nil {
					found = x
				}
			}
			look(x["@graph"])
		}
	}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.DataAtom == atom.Script && n.FirstChild != nil {
			for _, a := range n.Attr {
				if a.Key == "type" && strings.EqualFold(a.Val, "application/ld+json") {
					var v any
					if json.Unmarshal([]byte(n.FirstChild.Data), &v) == nil {
						look(v)
					}
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return found
}

// texts returns the strings in a value, a list, or an object with a name.
func texts(v any) []string {
	switch x := v.(type) {
	case string:
		return []string{x}
	case []any:
		var out []string
		for _, y := range x {
			out = append(out, texts(y)...)
		}
		return out
	case map[string]any:
		return texts(x["name"])
	}
	return nil
}

func (j ldJob) fill(p *posting.Posting) {
	one := func(v any) string { return first(texts(v)) }
	p.Title, p.Company = html.UnescapeString(one(j["title"])), html.UnescapeString(one(j["hiringOrganization"]))
	p.Employment = strings.Join(texts(j["employmentType"]), ", ")
	p.Text = posting.HTMLText(html.UnescapeString(one(j["description"])))
	p.PostedOn, p.Deadline = date(one(j["datePosted"])), date(one(j["validThrough"]))
	p.Remote = strings.EqualFold(one(j["jobLocationType"]), "TELECOMMUTE")
	var locs []string
	list, ok := j["jobLocation"].([]any)
	if !ok {
		list = []any{j["jobLocation"]}
	}
	for _, l := range list {
		m, _ := l.(map[string]any)
		a, ok := m["address"].(map[string]any)
		if !ok {
			if s := one(m["address"]); s != "" {
				locs = append(locs, s)
			}
			continue
		}
		var parts []string
		for _, k := range []string{"addressLocality", "addressRegion", "addressCountry"} {
			s := one(a[k])
			if k == "addressCountry" && len(s) == 2 {
				s = place.Name(strings.ToUpper(s))
			}
			if s != "" && !(len(parts) > 0 && parts[len(parts)-1] == s) {
				parts = append(parts, s)
			}
		}
		if s := strings.Join(parts, ", "); s != "" {
			locs = append(locs, s)
		}
	}
	p.Location = strings.Join(locs, "; ")
}

func date(s string) string {
	if d := when.Dates(s); len(d) > 0 {
		return d[0]
	}
	return ""
}

var closedRE = regexp.MustCompile(`(?i)(no longer (?:accepting applications|available|active|open|exists|posted)|not accepting applications|(?:position|job|role|vacancy|posting) (?:has been|is|was) (?:already )?(?:filled|closed|expired|removed|unavailable)|this (?:job|position|posting) (?:has )?(?:expired|closed)|job (?:posting )?not found|applications (?:are|have) (?:now )?closed|(?:stellenanzeige|stelle|position|job) ist (?:abgelaufen|besetzt|nicht mehr verfügbar)|nicht mehr verfügbar|gibt es nicht mehr|bereits besetzt|n['’]est plus (?:disponible|en ligne|active?)|offre (?:expirée|pourvue|clôturée)|poste (?:pourvu|a été pourvu)|ya no está disponible|oferta (?:cerrada|caducada)|wygasł[ao]?)`)

// closedPhrase returns the words that say a job is closed, in several languages.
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
