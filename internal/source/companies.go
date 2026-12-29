package source

import (
	"cmp"
	"context"
	"encoding/xml"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/posting"
	"github.com/DalyChouikh/jobproof/internal/wish"
)

// careers is one company's own list of open jobs.
type careers struct{ system, host, org string }

const (
	onAshby      = "ashby"
	onLever      = "lever"
	onGreenhouse = "greenhouse"
	onPersonio   = "personio"
	onBambooHR   = "bamboohr"
	onWorkable   = "workable"
)

func careersIn(links []string) []careers {
	var out []careers
	for _, l := range links {
		if c := careersOf(l); c != (careers{}) && !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	return out
}

func careersOf(link string) careers {
	u, err := url.Parse(link)
	if err != nil {
		return careers{}
	}
	host := strings.TrimPrefix(strings.ToLower(u.Host), "www.")
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	switch {
	case parts[0] == "" && u.RawQuery == "" && !personioHost.MatchString(host) && !bambooHost.MatchString(host):
	case host == "jobs.ashbyhq.com":
		return careers{onAshby, host, strings.ToLower(parts[0])}
	case host == "jobs.lever.co" || host == "jobs.eu.lever.co":
		return careers{onLever, host, strings.ToLower(parts[0])}
	case greenhouseHost.MatchString(host):
		if board := cmp.Or(u.Query().Get("for"), parts[0]); board != "embed" {
			return careers{onGreenhouse, "job-boards.greenhouse.io", strings.ToLower(board)}
		}
	case personioHost.MatchString(host):
		return careers{onPersonio, host, ""}
	case bambooHost.MatchString(host):
		return careers{onBambooHR, host, bambooHost.FindStringSubmatch(host)[1]}
	case host == "apply.workable.com" && parts[0] != "api" && parts[0] != "j":
		return careers{onWorkable, host, strings.ToLower(parts[0])}
	}
	return careers{}
}

func (c careers) home() string {
	switch c.system {
	case onPersonio:
		return "https://" + c.host
	case onBambooHR:
		return "https://" + c.host + "/careers"
	}
	return "https://" + c.host + "/" + c.org
}

func (c careers) name() string {
	if c.system == onPersonio {
		return personioCompany(c.host)
	}
	return title(c.org)
}

func (r *Reader) searchCompanies(ctx context.Context, w wish.Wish, companies []careers) Haul {
	type answer struct {
		jobs []*posting.Posting
		err  error
	}
	answers := inParallel(companies, atOnce, func(c careers) answer {
		jobs, err := r.openJobs(ctx, c, w.Title)
		return answer{jobs, err}
	})
	var h Haul
	failed := 0
	for _, a := range answers {
		if a.err != nil {
			failed++
		}
		for _, p := range a.jobs {
			h.add(r, w, p)
		}
	}
	if failed > 0 && ctx.Err() == nil {
		h.Problem = fmt.Sprintf("%d of %d companies didn't show me their list", failed, len(companies))
	}
	return h
}

// openJobs leaves out the jobs that don't fit by their title and the site's label for
// them, before their long texts are read.
func (r *Reader) openJobs(ctx context.Context, c careers, fits func(title, label string) bool) ([]*posting.Posting, error) {
	var out []*posting.Posting
	switch c.system {
	case onAshby:
		var list ashbyList
		if err := r.loadJSON(ctx, ashbyFeed(c.org), &list); err != nil {
			return nil, err
		}
		for _, j := range list.Jobs {
			if fits(j.Title, j.EmploymentType) && (j.IsListed == nil || *j.IsListed) {
				p := &posting.Posting{URL: "https://jobs.ashbyhq.com/" + c.org + "/" + j.ID, Source: "Ashby", Company: title(c.org)}
				j.fill(p)
				out = append(out, p)
			}
		}
	case onLever:
		var list []leverJob
		if err := r.loadJSON(ctx, leverFeed(c.host, c.org)+"?mode=json", &list); err != nil {
			return nil, err
		}
		for _, j := range list {
			if fits(j.Text, j.Categories.Commitment) {
				p := &posting.Posting{URL: "https://" + c.host + "/" + c.org + "/" + j.ID, Source: "Lever", Company: title(c.org)}
				j.fill(p)
				out = append(out, p)
			}
		}
	case onGreenhouse:
		var list struct{ Jobs []greenhouseAd }
		if err := r.loadJSON(ctx, greenhouseFeed(c.org)+"?content=true", &list); err != nil {
			return nil, err
		}
		for _, j := range list.Jobs {
			if fits(j.Title, "") {
				p := &posting.Posting{URL: "https://job-boards.greenhouse.io/" + c.org + "/jobs/" + strconv.FormatInt(j.ID, 10), Source: "Greenhouse", Company: title(c.org)}
				j.fill(p)
				out = append(out, p)
			}
		}
	case onPersonio:
		var list personioList
		err := r.load(ctx, "https://"+c.host+"/xml", "application/xml, text/xml", func(b []byte) error { return xml.Unmarshal(b, &list) })
		if err != nil {
			return nil, err
		}
		for _, j := range list.Position {
			if fits(j.Name, j.EmploymentType) {
				p := &posting.Posting{URL: "https://" + c.host + "/job/" + strings.TrimSpace(j.ID), Source: "Personio", Company: personioCompany(c.host)}
				j.fill(p)
				out = append(out, p)
			}
		}
	case onBambooHR:
		var list struct {
			Result []struct{ ID, JobOpeningName, EmploymentStatusLabel string }
		}
		if err := r.loadJSON(ctx, "https://"+c.host+"/careers/list", &list); err != nil {
			return nil, err
		}
		var ids []string
		for _, j := range list.Result {
			if fits(j.JobOpeningName, j.EmploymentStatusLabel) {
				ids = append(ids, j.ID)
			}
		}
		return r.oneByOne(ctx, ids, func(p *posting.Posting, id string) error {
			p.URL = "https://" + c.host + "/careers/" + id
			return r.bamboo(ctx, p, c.org, id)
		})
	case onWorkable:
		var list struct {
			Name string
			Jobs []struct {
				Title, Shortcode string
				EmploymentType   string `json:"employment_type"`
			}
		}
		if err := r.loadJSON(ctx, workableAPI+"v1/widget/accounts/"+url.PathEscape(c.org), &list); err != nil {
			return nil, err
		}
		var codes []string
		label := map[string]string{} // the job itself doesn't have it in words
		for _, j := range list.Jobs {
			if fits(j.Title, j.EmploymentType) {
				codes, label[j.Shortcode] = append(codes, j.Shortcode), j.EmploymentType
			}
		}
		return r.oneByOne(ctx, codes, func(p *posting.Posting, code string) error {
			p.URL, p.Company, p.Employment = "https://"+c.host+"/"+c.org+"/j/"+code, list.Name, label[code]
			return r.workable(ctx, p, c.org, code)
		})
	}
	for _, p := range out {
		r.seenToday(p, inOwnList(p))
	}
	return out, nil
}

// oneByOne reads the jobs of a system whose list has no texts.
func (r *Reader) oneByOne(ctx context.Context, ids []string, read func(*posting.Posting, string) error) ([]*posting.Posting, error) {
	jobs := inParallel(ids[:min(len(ids), mostRead)], gentlyAtOnce, func(id string) *posting.Posting {
		p := &posting.Posting{Status: posting.Unknown}
		if read(p, id) != nil {
			return nil
		}
		return p
	})
	return slices.DeleteFunc(jobs, func(p *posting.Posting) bool { return p == nil || p.Text == "" }), ctx.Err()
}
