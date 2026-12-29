package source

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"encoding/xml"
	"io"
	"net/url"
	"slices"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/posting"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/net/html/charset"
)

// Way is how a site tells programs which jobs it has.
type Way string

const (
	BySystem  Way = "job system"
	BySitemap Way = "sitemap"
	ByFeed    Way = "feed"
	ByPage    Way = "page"
)

const (
	mostMaps     = 12 // parts of one sitemap
	mostNexts    = 5  // pages of one list
	gentlyAtOnce = 3  // requests at the same time to a site that didn't invite programs
)

// entry is a job as a list names it. Its words help to tell if the job is worth reading.
type entry struct {
	link  *url.URL
	words string
	day   string
}

type listing struct {
	way     Way
	at      string
	entries []entry
}

func (r *Reader) listed(ctx context.Context, way Way, at string, b robots) ([]entry, error) {
	switch way {
	case BySitemap:
		return r.sitemap(ctx, at)
	case ByFeed:
		return r.newsFeed(ctx, at)
	}
	return r.listPages(ctx, at, b)
}

type sitemapXML struct {
	URL     []sitemapPlace `xml:"url"`
	Sitemap []sitemapPlace `xml:"sitemap"`
}

type sitemapPlace struct {
	Loc     string `xml:"loc"`
	LastMod string `xml:"lastmod"`
}

// sitemap reads a sitemap and, when it's only a list of others, the ones that name jobs.
func (r *Reader) sitemap(ctx context.Context, at string) ([]entry, error) {
	top, err := r.oneSitemap(ctx, at)
	if err != nil {
		return nil, err
	}
	parts := []*sitemapXML{top}
	slices.SortStableFunc(top.Sitemap, func(a, b sitemapPlace) int {
		if x, y := aboutJobs(a.Loc), aboutJobs(b.Loc); x != y {
			return cmp.Compare(y, x)
		}
		return strings.Compare(b.LastMod, a.LastMod)
	})
	parts = append(parts, inParallel(top.Sitemap[:min(len(top.Sitemap), mostMaps)], gentlyAtOnce, func(p sitemapPlace) *sitemapXML {
		m, _ := r.oneSitemap(ctx, strings.TrimSpace(p.Loc))
		return m
	})...)
	var out []entry
	for _, m := range parts {
		if m == nil {
			continue
		}
		for _, x := range m.URL {
			if u := cleanURL(strings.TrimSpace(x.Loc)); u != nil {
				out = append(out, entry{link: u, day: date(x.LastMod)})
			}
		}
	}
	return out, ctx.Err()
}

func aboutJobs(link string) int {
	if otherSystem.MatchString(link[strings.LastIndex(link, "/")+1:]) {
		return 1
	}
	return 0
}

func (r *Reader) oneSitemap(ctx context.Context, at string) (*sitemapXML, error) {
	var m sitemapXML
	if !mayOpen(at) {
		return nil, ErrNeverOpened
	}
	return &m, r.load(ctx, at, "application/xml, text/xml", func(b []byte) error { return looseXML(unzipped(b), &m) })
}

func unzipped(b []byte) []byte {
	if !bytes.HasPrefix(b, []byte{0x1f, 0x8b}) {
		return b
	}
	z, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return b
	}
	out, _ := io.ReadAll(io.LimitReader(z, maxBody))
	return out
}

func looseXML(b []byte, v any) error {
	d := xml.NewDecoder(bytes.NewReader(b))
	d.Strict, d.CharsetReader, d.Entity = false, charset.NewReaderLabel, xml.HTMLEntity
	return d.Decode(v)
}

type newsXML struct {
	Channel struct {
		Item []newsItem `xml:"item"`
	} `xml:"channel"`
	Item  []newsItem `xml:"item"`
	Entry []struct {
		Title     string `xml:"title"`
		Published string `xml:"published"`
		Updated   string `xml:"updated"`
		Link      []struct {
			Href string `xml:"href,attr"`
			Rel  string `xml:"rel,attr"`
		} `xml:"link"`
	} `xml:"entry"`
}

type newsItem struct {
	Title   string `xml:"title"`
	Link    string `xml:"link"`
	PubDate string `xml:"pubDate"`
}

// newsFeed reads RSS and Atom.
func (r *Reader) newsFeed(ctx context.Context, at string) ([]entry, error) {
	if !mayOpen(at) {
		return nil, ErrNeverOpened
	}
	var news newsXML
	if err := r.load(ctx, at, "application/rss+xml, application/atom+xml, application/xml, text/xml", func(b []byte) error { return looseXML(b, &news) }); err != nil {
		return nil, err
	}
	var out []entry
	for _, x := range append(news.Channel.Item, news.Item...) {
		if u := cleanURL(strings.TrimSpace(x.Link)); u != nil {
			out = append(out, entry{u, x.Title, date(x.PubDate)})
		}
	}
	for _, x := range news.Entry {
		for _, l := range x.Link {
			if u := cleanURL(l.Href); u != nil && (l.Rel == "" || l.Rel == "alternate") {
				out = append(out, entry{u, x.Title, date(cmp.Or(x.Published, x.Updated))})
				break
			}
		}
	}
	return out, nil
}

// listPages reads a page with links to jobs, and the pages that it calls the next ones.
func (r *Reader) listPages(ctx context.Context, at string, b robots) ([]entry, error) {
	var out []entry
	read := map[string]bool{}
	first, _ := url.Parse(at)
	for next := at; !read[next] && len(read) < mostNexts; {
		if len(read) > 0 && !wait(ctx, b.delay) {
			return out, ctx.Err()
		}
		read[next] = true
		doc, u, err := r.page(ctx, next)
		if err != nil {
			if len(read) > 1 {
				return out, nil
			}
			return nil, err
		}
		out = append(out, linksOn(doc, u)...)
		if u = nextPage(doc, u); u == nil || !b.allows(u) || bare(u.Host) != bare(first.Host) {
			break
		}
		next = u.String()
	}
	return out, nil
}

func (r *Reader) page(ctx context.Context, link string) (*html.Node, *url.URL, error) {
	pg, err := r.get(ctx, link, "text/html, application/xhtml+xml")
	if err != nil {
		return nil, nil, err
	}
	if err := pg.refused(); err != nil {
		return nil, nil, err
	}
	if neverOpened(pg.final.Hostname()) {
		return nil, nil, ErrNeverOpened
	}
	doc, err := parse(pg)
	return doc, pg.final, err
}

func linksOn(doc *html.Node, at *url.URL) []entry {
	var out []entry
	each(doc, func(n *html.Node) {
		if n.DataAtom != atom.A {
			return
		}
		if to, err := at.Parse(strings.TrimSpace(attribute(n, "href"))); err == nil && strings.HasPrefix(to.Scheme, "http") {
			if u := cleanURL(to.String()); u != nil {
				out = append(out, entry{link: u, words: strings.Join(strings.Fields(posting.NodeText(n)), " ")})
			}
		}
	})
	return out
}

func nextPage(doc *html.Node, at *url.URL) *url.URL {
	var next *url.URL
	each(doc, func(n *html.Node) {
		if next == nil && (n.DataAtom == atom.A || n.DataAtom == atom.Link) && strings.EqualFold(attribute(n, "rel"), "next") {
			if u, err := at.Parse(attribute(n, "href")); err == nil {
				next = u
			}
		}
	})
	return next
}

// feedsOn returns the news feeds that a page names.
func feedsOn(doc *html.Node, at *url.URL) []string {
	var out []string
	each(doc, func(n *html.Node) {
		if n.DataAtom != atom.Link || !strings.Contains(strings.ToLower(attribute(n, "rel")), "alternate") {
			return
		}
		if kind := strings.ToLower(attribute(n, "type")); kind != "application/rss+xml" && kind != "application/atom+xml" {
			return
		}
		if u, err := at.Parse(attribute(n, "href")); err == nil && !slices.Contains(out, u.String()) {
			out = append(out, u.String())
		}
	})
	return out
}

func cleanURL(link string) *url.URL {
	if link == "" {
		return nil
	}
	clean, err := Clean(link)
	if err != nil {
		return nil
	}
	u, err := url.Parse(clean)
	if err != nil {
		return nil
	}
	return u
}

// mayOpen is false for a link that a site gives us to a place where we don't go.
func mayOpen(link string) bool {
	u := cleanURL(link)
	return u != nil && !neverOpened(u.Hostname())
}

func bare(host string) string { return strings.TrimPrefix(strings.ToLower(host), "www.") }
