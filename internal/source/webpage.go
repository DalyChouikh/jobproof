package source

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/posting"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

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
	if body := mainText(doc); len([]rune(p.Text)) < 300 && len(body) > len(p.Text) {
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
