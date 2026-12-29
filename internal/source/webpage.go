package source

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/document"
	"github.com/DalyChouikh/jobproof/internal/posting"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/net/html/charset"
)

var (
	applyWords   = regexp.MustCompile(`(?i)\b(apply|application form|submit your application|bewerben|bewerbung|postuler|candidater|je postule|solicitar|inscribirme|aplicar|aplikuj|solliciteer|candidatar|candidati|ansök|søg stillingen|søk)\b`)
	robotCheck   = regexp.MustCompile(`(?i)(verify (?:that )?you are (?:a )?human|are you a robot|not a robot|(?:complete|solve|enter) the captcha|just a moment\.\.\.|access denied|unusual traffic|checking your browser|pardon our interruption)`)
	notFound     = regexp.MustCompile(`(?i)(not found|404|no longer|does(?:n['’]t| not) exist|nicht gefunden|nicht mehr|introuvable|n['’]existe (?:pas|plus)|no encontrad[ao]|non trovat[ao]|niet gevonden|nie znaleziono)`)
	signIn       = regexp.MustCompile(`(?i)/(?:log-?in|sign-?in|sso)\b`)
	listPath     = regexp.MustCompile(`(?i)^/?([a-z]{2}(-[a-z]{2})?/?)?(careers?|jobs?|karriere|stellenangebote|open-positions|vacancies|carrieres?|emploi|search|home)?/?$`)
	careersTitle = regexp.MustCompile(`(?i)\b(careers|jobs|karriere|stellenangebote|open positions|vacancies|carrières|emplois|empleo)\b`)
	anySite      = regexp.MustCompile(`(?i)^(?:(?:external|internal|our|the|candidate|careers?|jobs?|karriere|stellenangebote|recruiting|recruitment|website|web|home|site|page|portal|board|center|centre)\s*)+$`)
	otherSystem  = regexp.MustCompile(`(?i)greenhouse|lever\.co|ashby|workable|personio|recruit|teamtailor|bamboohr|job|career|karriere|bewerb|stellen|vacanc|talent|hiring`)
	jobWords     = regexp.MustCompile(`(?i)\b(responsibilities|requirements|qualifications|what you(?:['’]ll| will) (?:do|bring|need)|your (?:role|mission|tasks|profile|skills)|who you are|we offer|benefits|nice to have|(?:about the|job|role) (?:role|job|description|summary)|experience (?:with|in)|` +
		`aufgaben|(?:dein|ihr) profil|anforderungen|wir bieten|was dich erwartet|das bringst du mit|qualifikation(?:en)?|kenntnisse|` +
		`missions?|profil recherché|votre profil|compétences|nous (?:offrons|proposons)|descriptif du poste|avantages|` +
		`requisitos|funciones|responsabilidades|ofrecemos|experiencia|oferecemos|requisiti|responsabilità|offriamo|competenze|` +
		`functie-eisen|wij bieden|jouw profiel|taken|wymagania|obowiązki|oferujemy|kvalifikationer|arbetsuppgifter|vi erbjuder|ansvarsområder|kvalifikasjoner)\b`)
)

const (
	fewestLettersOfAPage = 300
	fewestLettersOfAJob  = 100
)

func looksLikeJob(text string) bool {
	seen := map[string]bool{}
	for _, w := range jobWords.FindAllString(text, -1) {
		seen[strings.ToLower(w)] = true
	}
	return len(seen) >= 2
}

// finding says how far one look at a page got.
type finding int

const (
	settled   finding = iota
	described         // settled by the job data that the page has for search engines
	maybeNoJob
	empty
	seemsGone // a page that needs a browser may say so wrongly
	general
)

func (f finding) sure() bool { return f == settled || f == described }

func (r *Reader) webPage(ctx context.Context, p *posting.Posting, browser Browser) (hopTo, error) {
	u, _ := url.Parse(p.URL)
	pg, err := r.get(ctx, p.URL, "text/html, application/xhtml+xml, application/pdf;q=0.9, */*;q=0.5")
	if err != nil {
		return hopTo{}, err
	}
	found, next := r.readPage(p, u, pg)
	if found == general {
		return hopTo{}, ErrGeneralPage
	}
	if next.link != "" || found.sure() {
		return next, nil
	}
	if browser == nil {
		if found == empty {
			p.StatusProof = "it needs a browser, and I found no Chrome, Edge, Brave or Chromium that I can use"
		}
		return hopTo{}, nil
	}
	address, content, err := browser.Open(ctx, p.URL)
	if err != nil {
		if found == empty {
			p.StatusProof = "it needs a browser, but " + err.Error()
		}
		return hopTo{}, ctx.Err()
	}
	final, err := url.Parse(address)
	if err != nil || final.Host == "" {
		if found == empty {
			p.StatusProof = "it needs a browser, but yours didn't show the page"
		}
		return hopTo{}, nil
	}
	shown := &posting.Posting{URL: p.URL, Company: p.Company, Status: posting.Unknown}
	foundNow, next := r.readPage(shown, u, page{status: 200, final: final, body: []byte(content), contentType: "text/html; charset=utf-8"})
	if next.link != "" {
		return next, nil
	}
	if foundNow.sure() || found == empty || found == maybeNoJob && foundNow != empty {
		*p = *shown
	}
	if found == empty && foundNow == empty {
		p.StatusProof = "it shows almost no text, even in a browser"
	}
	return hopTo{}, nil
}

// readPage reads what one answer of the site shows about the job at link.
func (r *Reader) readPage(p *posting.Posting, link *url.URL, pg page) (finding, hopTo) {
	p.Source = strings.TrimPrefix(link.Host, "www.")
	if moved := pg.final.String(); moved != p.URL && pg.status < 400 {
		if to, err := Clean(moved); err == nil && to != p.URL && feed(pg.final) != nil {
			return settled, hopTo{link: to, moved: true}
		}
	}
	if kind := strings.ToLower(pg.contentType); pg.status < 400 && !strings.Contains(kind, "html") && !strings.HasPrefix(kind, "text/") && kind != "" {
		r.readFile(p, pg)
		return settled, hopTo{}
	}
	doc, err := parse(pg)
	if err != nil {
		p.StatusProof = "the page couldn't be read"
		return settled, hopTo{}
	}
	m, whole := meta(doc), posting.NodeText(doc)
	if gone(p, pg, p.Source) {
		if p.Status == posting.Closed && len([]rune(whole)) < fewestLettersOfAPage && !notFound.MatchString(whole+" "+m["title"]) {
			return seemsGone, hopTo{}
		}
		return settled, hopTo{}
	}
	if to := hosted(link, string(pg.body)); to != "" {
		return settled, hopTo{link: to}
	}
	if pg.final.Path != link.Path && len(link.Path) > 1 && listPath.MatchString(pg.final.Path) && pg.final.RawQuery == "" {
		p.Status, p.StatusProof = posting.Closed, "the link now goes to a general page: "+pg.final.String()
		return seemsGone, hopTo{}
	}
	job := jobPosting(doc, pg.final, m["og:title"]+" "+m["title"])
	if job != nil {
		job.fill(p)
	}
	if p.Title == "" {
		p.Title = titleOf(m, doc)
	}
	if name := m["og:site_name"]; p.Company == "" && !anySite.MatchString(name) {
		p.Company = name
	}
	if body := mainText(doc); len([]rune(p.Text)) < fewestLettersOfAPage && len(body) > len(p.Text) {
		p.Text = body
	}
	if p.Location == "" {
		p.Location = placeIn(p.Text, p.Title)
	}
	enough := len([]rune(p.Text)) >= fewestLettersOfAPage || job != nil && len([]rune(p.Text)) >= fewestLettersOfAJob
	if c := closedPhrase(whole); c != "" {
		p.Status, p.StatusProof = posting.Closed, fmt.Sprintf("the page says %q", c)
		return settled, hopTo{}
	}
	switch {
	case !enough && robotCheck.MatchString(whole+" "+m["title"]):
		p.Text, p.StatusProof = "", humanCheck
		return settled, hopTo{}
	case job == nil && listPath.MatchString(link.Path) && link.RawQuery == "" && link.Fragment == "":
		return general, hopTo{}
	case job == nil && !signIn.MatchString(link.Path) && signIn.MatchString(pg.final.Path):
		p.Text, p.StatusProof = "", "the page asks you to sign in"
		return settled, hopTo{}
	}
	if job == nil && (!enough || !looksLikeJob(p.Text)) {
		if to := framed(doc, pg.final); to != "" {
			return settled, hopTo{link: to}
		}
	}
	switch {
	case !enough:
		p.Text, p.StatusProof = "", "it shows almost no text"
		return empty, hopTo{}
	case job != nil && p.Deadline != "" && p.Deadline < r.today() && applyWords.MatchString(whole):
		// Many sites fill this date in by themselves, so it doesn't outweigh a way to apply.
		p.StatusProof, p.Deadline = "its data says it ended on "+p.Deadline+", but the page still shows a way to apply", ""
		return described, hopTo{}
	case job != nil:
		r.seenToday(p, "the page still shows the job")
		return described, hopTo{}
	case !looksLikeJob(p.Text):
		p.StatusProof = "I'm not sure that this page is a job ad"
		return maybeNoJob, hopTo{}
	case applyWords.MatchString(whole):
		r.seenToday(p, "the page shows the job and a way to apply")
	default:
		p.StatusProof = "the page shows no way to apply"
	}
	return settled, hopTo{}
}

func parse(pg page) (*html.Node, error) {
	text, err := charset.NewReader(bytes.NewReader(pg.body), pg.contentType)
	if err != nil {
		text = bytes.NewReader(pg.body)
	}
	return html.Parse(text)
}

func (r *Reader) readFile(p *posting.Posting, pg page) {
	if !bytes.HasPrefix(pg.body, []byte("%PDF-")) {
		p.StatusProof = "the link leads to a file that I can't read"
		return
	}
	text, _, err := document.PDF(bytes.NewReader(pg.body), int64(len(pg.body)))
	if p.Text = posting.Tidy(text); err != nil || p.Text == "" {
		p.Text, p.StatusProof = "", "the link leads to a PDF file without text that I can read"
		return
	}
	if first, _, _ := strings.Cut(p.Text, "\n"); len([]rune(first)) <= longestTitle {
		p.Title = first
	}
	p.StatusProof = "the job is a PDF file, which doesn't say if it's still open"
}

// hosted returns the link of the job at the job system that the page takes it from.
func hosted(link *url.URL, content string) string {
	q := link.Query()
	if id := q.Get("gh_jid"); id != "" && !greenhouseHost.MatchString(link.Host) {
		return greenhouseLink(id, content)
	}
	if id := q.Get("ashby_jid"); id != "" {
		if m := ashbyBoard.FindStringSubmatch(content); m != nil {
			return "https://jobs.ashbyhq.com/" + m[1] + "/" + url.PathEscape(id)
		}
	}
	return ""
}

var ashbyBoard = regexp.MustCompile(`(?i)jobs\.ashbyhq\.com/([^/"'\s?<>]+)/embed`)

// framed returns the page that shows the job inside this one.
func framed(doc *html.Node, at *url.URL) string {
	var found string
	each(doc, func(n *html.Node) {
		if n.DataAtom != atom.Iframe || found != "" {
			return
		}
		src := attribute(n, "src")
		if src == "" {
			src = attribute(n, "data-src")
		}
		to, err := at.Parse(strings.TrimSpace(src))
		if src == "" || err != nil || !strings.HasPrefix(to.Scheme, "http") || !otherSystem.MatchString(to.Host+to.Path) {
			return
		}
		if clean, err := Clean(to.String()); err == nil && clean != at.String() {
			found = clean
		}
	})
	return found
}

func each(n *html.Node, do func(*html.Node)) {
	if n.Type == html.ElementNode {
		do(n)
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		each(c, do)
	}
}

func attribute(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

const longestTitle = 120

// titleOf prefers the page's one heading when the title of the page repeats it, as in
// "Intern | Acme", and passes over titles such as "Careers at Acme".
func titleOf(m map[string]string, doc *html.Node) string {
	var headings []string
	each(doc, func(n *html.Node) {
		if n.DataAtom == atom.H1 {
			if t := strings.Join(strings.Fields(posting.NodeText(n)), " "); t != "" && len([]rune(t)) <= longestTitle {
				headings = append(headings, t)
			}
		}
	})
	named := []string{m["og:title"], m["title"]}
	if len(headings) == 1 {
		if strings.Contains(strings.ToLower(named[0]+"\n"+named[1]), strings.ToLower(headings[0])) {
			return headings[0]
		}
		named = append(named, headings[0])
	}
	for _, t := range named {
		if t != "" && !careersTitle.MatchString(t) {
			return t
		}
	}
	return cmp.Or(named...)
}

func mainText(doc *html.Node) string {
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
