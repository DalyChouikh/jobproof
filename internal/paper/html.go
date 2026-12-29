package paper

import (
	"fmt"
	"html"
	"strings"
)

const css = `@page{size:A4;margin:%s}
*{margin:0;padding:0}
body{font:%s Calibri,Carlito,"Segoe UI",Arial,sans-serif;color:#111}
a{color:inherit;text-decoration:none}
h1{font-size:1.8em;font-weight:600}
h2{font-size:1.05em;font-weight:600;margin:1em 0 .35em;border-bottom:1px solid #888;break-after:avoid}
h3{font-size:1em;font-weight:600;display:flex;justify-content:space-between;gap:1.5em;margin-top:.45em;break-after:avoid}
h3 span{font-weight:400;white-space:nowrap}
ul{padding-left:1.2em}
li{break-inside:avoid}
p.contact{margin-bottom:%s}
p.text{margin-bottom:%s;white-space:pre-line}
p.strong{font-weight:600;margin:1.2em 0}`

// HTML is the page for a browser to print.
func (p *Page) HTML() string {
	style := fmt.Sprintf(css, "25mm 24mm", "11pt/1.45", "2.4em", "1em")
	if p.Dense {
		style = fmt.Sprintf(css, "15mm 17mm", "10.5pt/1.32", ".4em", ".2em")
	}
	var b strings.Builder
	fmt.Fprintf(&b, "<!doctype html><html lang=%q><head><meta charset=utf-8><title>%s</title><style>%s</style></head><body>", html.EscapeString(p.Language), html.EscapeString(p.Title), style)
	list := false
	for _, l := range p.Lines {
		if list != (l.Style == Bullet) {
			b.WriteString(map[bool]string{true: "</ul>", false: "<ul>"}[list])
			list = !list
		}
		text := linked(l.Text)
		switch l.Style {
		case Name:
			fmt.Fprintf(&b, "<h1>%s</h1>", text)
		case Contact:
			fmt.Fprintf(&b, "<p class=contact>%s</p>", text)
		case Heading:
			fmt.Fprintf(&b, "<h2>%s</h2>", text)
		case Entry:
			fmt.Fprintf(&b, "<h3>%s <span>%s</span></h3>", text, html.EscapeString(l.Right))
		case Bullet:
			fmt.Fprintf(&b, "<li>%s</li>", text)
		case Strong:
			fmt.Fprintf(&b, "<p class=strong>%s</p>", text)
		default:
			fmt.Fprintf(&b, "<p class=text>%s</p>", text)
		}
	}
	if list {
		b.WriteString("</ul>")
	}
	b.WriteString("</body></html>")
	return b.String()
}

func linked(text string) string {
	var b strings.Builder
	for _, r := range runs(text) {
		if r.link != "" {
			fmt.Fprintf(&b, `<a href="%s">%s</a>`, html.EscapeString(r.link), html.EscapeString(r.text))
		} else {
			b.WriteString(html.EscapeString(r.text))
		}
	}
	return b.String()
}
