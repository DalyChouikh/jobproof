// Package posting is one job ad, however it was found.
package posting

import (
	"regexp"
	"strings"
	"time"

	"github.com/DalyChouikh/jobproof/internal/pay"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

type Status string

const (
	Open    Status = "open"
	Closed  Status = "closed"
	Unknown Status = "unknown"
)

type Workplace string

const (
	Remote Workplace = "remote"
	Hybrid Workplace = "hybrid"
	OnSite Workplace = "onsite"
)

var joints = strings.NewReplacer("-", "", "_", "", " ", "")

// WorkplaceOf understands the labels of job sites, such as "OnSite", "on-site" and "on_site".
func WorkplaceOf(label string) Workplace {
	switch w := Workplace(strings.ToLower(joints.Replace(label))); w {
	case Remote, Hybrid, OnSite:
		return w
	}
	return ""
}

// Posting holds its dates as YYYY-MM-DD.
type Posting struct {
	URL         string      `json:"url"`
	Source      string      `json:"source"`
	Title       string      `json:"title"`
	Company     string      `json:"company"`
	Location    string      `json:"location"`
	Countries   []string    `json:"countries,omitempty"`
	OnlyFrom    bool        `json:"only_from,omitempty"` // the site wants people who are in Countries already
	Remote      bool        `json:"remote,omitempty"`
	Workplace   Workplace   `json:"workplace,omitempty"` // the site's own label
	Pay         []pay.Range `json:"pay,omitempty"`       // the site's own field, not the ad's words
	Employment  string      `json:"employment,omitempty"`
	Text        string      `json:"text"`
	PostedOn    string      `json:"posted_on,omitempty"`
	Deadline    string      `json:"deadline,omitempty"`
	SeenOn      string      `json:"seen_on_employer_site,omitempty"` // last day the employer's own site showed it
	Status      Status      `json:"status"`
	StatusProof string      `json:"status_proof"`
}

// OwnTitle leaves the company's name out: "Contoso Security" can look for a backend intern.
func (p *Posting) OwnTitle() string {
	if p.Company == "" {
		return p.Title
	}
	return strings.ReplaceAll(p.Title, p.Company, " ")
}

// WrittenOn is the day from which a month without a year is meant.
func (p *Posting) WrittenOn(now time.Time) time.Time {
	if d, err := time.Parse(time.DateOnly, p.PostedOn); err == nil && d.Before(now) {
		return d
	}
	return now
}

var spaces = regexp.MustCompile(`[ \t\x{00a0}\x{200b}]+`)
var control = regexp.MustCompile(`[^\P{Cc}\n\t]`)
var blankLines = regexp.MustCompile(`\n{3,}`)

// blob is a picture or a file written as text, which some ads hold.
var blob = regexp.MustCompile(`[!-~]{800,}`)

// Tidy also drops control characters, because a terminal would obey them.
func Tidy(s string) string {
	s = control.ReplaceAllString(strings.ReplaceAll(s, "\r", "\n"), "")
	s = blob.ReplaceAllString(s, " ")
	lines := strings.Split(spaces.ReplaceAllString(s, " "), "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	return strings.TrimSpace(blankLines.ReplaceAllString(strings.Join(lines, "\n"), "\n\n"))
}

var blocks = map[atom.Atom]bool{atom.P: true, atom.Div: true, atom.Br: true, atom.Li: true, atom.Ul: true, atom.Ol: true, atom.H1: true, atom.H2: true, atom.H3: true, atom.H4: true, atom.H5: true, atom.H6: true, atom.Section: true, atom.Article: true, atom.Tr: true, atom.Table: true, atom.Header: true, atom.Dt: true, atom.Dd: true}

var skipped = map[atom.Atom]bool{atom.Script: true, atom.Style: true, atom.Noscript: true, atom.Template: true, atom.Svg: true, atom.Nav: true, atom.Footer: true, atom.Iframe: true, atom.Select: true, atom.Head: true}

// NodeText returns the readable text under n. Text the page hides from people is
// left out, because it can hold instructions meant for an AI.
func NodeText(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		switch n.Type {
		case html.TextNode:
			b.WriteString(strings.ReplaceAll(n.Data, "\n", " "))
			return
		case html.ElementNode:
			if skipped[n.DataAtom] || hidden(n) {
				return
			}
			if blocks[n.DataAtom] {
				b.WriteByte('\n')
			}
			if n.DataAtom == atom.Li {
				b.WriteString("- ")
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
		if n.Type == html.ElementNode && blocks[n.DataAtom] {
			b.WriteByte('\n')
		}
	}
	walk(n)
	return Tidy(b.String())
}

var hiddenStyle = regexp.MustCompile(`(?i)display:\s*none|visibility:\s*hidden|font-size:\s*0|opacity:\s*0(?:[;\s]|$)|left:\s*-\d{4}`)

func hidden(n *html.Node) bool {
	for _, a := range n.Attr {
		if a.Key == "hidden" || (a.Key == "aria-hidden" && a.Val == "true") || (a.Key == "style" && hiddenStyle.MatchString(a.Val)) {
			return true
		}
	}
	return false
}

func HTMLText(s string) string {
	n, err := html.Parse(strings.NewReader(s))
	if err != nil {
		return Tidy(s)
	}
	return NodeText(n)
}

// Sentences cuts a posting into sentences and list items, each exactly as it is
// written, so that it can be quoted.
func Sentences(text string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(strings.TrimLeft(line, "-*• "))
		start := 0
		for _, m := range sentenceEnd.FindAllStringIndex(line, -1) {
			before, after := line[start:m[0]+1], line[m[1]:]
			if abbreviation.MatchString(before) || dateDot.MatchString(before) || degreeDot.MatchString(before) && goesOn.MatchString(after) {
				continue
			}
			out = add(out, line[start:m[1]])
			start = m[1]
		}
		out = add(out, line[start:])
	}
	return out
}

var (
	sentenceEnd  = regexp.MustCompile(`[.!?;]+\s+`)
	abbreviation = regexp.MustCompile(`(?:^|[\s(])\p{Ll}\.$|(?i)\b(e\.g|i\.e|etc|bzw|z\. ?b|d\. ?h|u\. ?a|ca|approx|incl|inkl|min|max|dr|mr|ms|st|no|nr|vs|ex|env|mind|ggf|inkl|sog|usw|evtl|vgl|env|resp|dept|vol|approx)\.$`)
	degreeDot    = regexp.MustCompile(`\b(?:B\.?S|M\.?S|B\.?A|M\.?A|(?:B|M)\.?Sc|(?:B|M)\.?Eng|Ph\.?\s?D)\.$`)
	goesOn       = regexp.MustCompile(`^[^\p{Lu}]`)
	dateDot      = regexp.MustCompile(`\b\d{1,2}\.$`)
)

func add(out []string, s string) []string {
	if s = strings.TrimSpace(s); s != "" {
		return append(out, s)
	}
	return out
}
