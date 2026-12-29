package source

import (
	"context"
	"regexp"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/posting"
	"github.com/DalyChouikh/jobproof/internal/when"
)

var devJobs = regexp.MustCompile(`^(germanydevjobs|francedevjobs|spain-devjobs|poland-devjobs)\.com$`)

var devNames = map[string]string{"germanydevjobs.com": "Germany Dev Jobs", "francedevjobs.com": "France Dev Jobs", "spain-devjobs.com": "Spain Dev Jobs", "poland-devjobs.com": "Poland Dev Jobs"}

// devJobs reads the plain-text copy (".md") that these boards offer for every job.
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
					p.Workplace = posting.WorkplaceOf(v)
					p.Remote = p.Workplace == posting.Remote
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
