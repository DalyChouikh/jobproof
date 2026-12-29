package source

import (
	"encoding/json"
	"net/url"
	"slices"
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

// jobPosting returns the job that the page is about. A page can also describe similar
// jobs, and a list describes many.
func jobPosting(doc *html.Node, at *url.URL, title string) ldJob {
	var all []ldJob
	var look func(v any)
	look = func(v any) {
		switch x := v.(type) {
		case []any:
			for _, y := range x {
				look(y)
			}
		case map[string]any:
			if slices.Contains(texts(x["@type"]), "JobPosting") {
				all = append(all, x)
			}
			look(x["@graph"])
			look(x["mainEntity"])
		}
	}
	each(doc, func(n *html.Node) {
		if n.DataAtom == atom.Script && n.FirstChild != nil && strings.HasPrefix(strings.ToLower(attribute(n, "type")), "application/ld+json") {
			look(loose(n.FirstChild.Data))
		}
	})
	if len(all) == 0 {
		all = microdata(doc)
	}
	if len(all) == 1 {
		return all[0]
	}
	for _, j := range all {
		if u, err := at.Parse(first(texts(j["url"]))); err == nil && first(texts(j["url"])) != "" && u.Path == at.Path && u.RawQuery == at.RawQuery {
			return j
		}
	}
	for _, j := range all {
		if t := unescaped(first(texts(j["title"]))); t != "" && strings.Contains(title, t) {
			return j
		}
	}
	return nil
}

var brokenJSON = strings.NewReplacer("\r", " ", "\n", " ", "\t", " ", "<![CDATA[", "", "]]>", "", "<!--", "", "-->", "")

// loose also reads JSON with line breaks inside its texts, or with a comment around
// it, which browsers and search engines accept.
func loose(text string) any {
	var v any
	if json.Unmarshal([]byte(text), &v) == nil {
		return v
	}
	text = brokenJSON.Replace(text)
	from, to := strings.IndexAny(text, "{["), strings.LastIndexAny(text, "}]")
	if from < 0 || to < from {
		return nil
	}
	_ = json.Unmarshal([]byte(text[from:to+1]), &v)
	return v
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
	p.Title, p.Company = unescaped(one(j["title"])), unescaped(one(j["hiringOrganization"]))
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
		country := one(a["addressCountry"])
		if len(country) == 2 {
			country = place.Name(strings.ToUpper(country))
		}
		if s := joined(one(a["addressLocality"]), one(a["addressRegion"]), country); s != "" {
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

// unescaped undoes "&amp;#8211;" too, because some sites escape their data twice.
func unescaped(s string) string { return html.UnescapeString(html.UnescapeString(s)) }
