package source

import (
	"strings"

	"github.com/DalyChouikh/jobproof/internal/posting"
	"golang.org/x/net/html"
)

// microdata returns the jobs that a page describes in its own markup instead of a
// separate block of JSON. They have no description, because the page shows that text.
func microdata(doc *html.Node) []ldJob {
	var jobs []ldJob
	each(doc, func(n *html.Node) {
		if strings.HasSuffix(strings.TrimSpace(attribute(n, "itemtype")), "schema.org/JobPosting") {
			job := item(n)
			delete(job, "description")
			jobs = append(jobs, job)
		}
	})
	return jobs
}

func item(n *html.Node) ldJob {
	out := ldJob{}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type != html.ElementNode {
				continue
			}
			value, nested := any(nil), has(c, "itemscope")
			if nested {
				value = map[string]any(item(c))
			} else {
				value = itemText(c)
			}
			for _, name := range strings.Fields(attribute(c, "itemprop")) {
				switch before := out[name].(type) {
				case nil:
					out[name] = value
				case []any:
					out[name] = append(before, value)
				default:
					out[name] = []any{before, value}
				}
			}
			if !nested {
				walk(c)
			}
		}
	}
	walk(n)
	return out
}

func itemText(n *html.Node) string {
	for _, key := range []string{"content", "datetime"} {
		if has(n, key) {
			return strings.TrimSpace(attribute(n, key))
		}
	}
	if attribute(n, "itemprop") == "url" {
		return attribute(n, "href")
	}
	return strings.TrimPrefix(strings.Join(strings.Fields(posting.NodeText(n)), " "), "- ")
}

func has(n *html.Node, key string) bool {
	for _, a := range n.Attr {
		if a.Key == key {
			return true
		}
	}
	return false
}
