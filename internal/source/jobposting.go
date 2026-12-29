package source

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/pay"
	"github.com/DalyChouikh/jobproof/internal/place"
	"github.com/DalyChouikh/jobproof/internal/posting"
	"github.com/DalyChouikh/jobproof/internal/when"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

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
	p.Pay = j.pay()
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

func (j ldJob) pay() []pay.Range {
	salary, _ := j["baseSalary"].(map[string]any)
	currency := first(texts(salary["currency"]))
	value, ok := salary["value"].(map[string]any)
	if !ok {
		value = salary
	}
	number := func(keys ...string) float64 {
		for _, k := range keys {
			switch n := value[k].(type) {
			case float64:
				return n
			case string:
				if f, err := strconv.ParseFloat(n, 64); err == nil {
					return f
				}
			}
		}
		return 0
	}
	return pay.Field(number("minValue", "value"), number("maxValue", "value"), currency, first(texts(value["unitText"])))
}

func date(s string) string {
	if d := when.Dates(s); len(d) > 0 {
		return d[0]
	}
	return ""
}
