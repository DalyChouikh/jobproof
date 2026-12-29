package source

import (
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
	case parts[0] == "" && u.RawQuery == "":
	case host == "jobs.ashbyhq.com":
		return careers{onAshby, host, strings.ToLower(parts[0])}
	case host == "jobs.lever.co" || host == "jobs.eu.lever.co":
		return careers{onLever, host, strings.ToLower(parts[0])}
	case greenhouseHost.MatchString(host):
		if board, _ := greenhouseJob(parts, u.Query()); board != "" {
			return careers{onGreenhouse, "", strings.ToLower(board)}
		}
	case personioHost.MatchString(host):
		return careers{onPersonio, host, ""}
	}
	return careers{}
}

func (r *Reader) searchCompanies(ctx context.Context, w wish.Wish, companies []careers) Haul {
	type answer struct {
		jobs []*posting.Posting
		err  error
	}
	answers := inParallel(companies, func(c careers) answer {
		jobs, err := r.openJobs(ctx, c, w)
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

// openJobs leaves out the jobs that don't fit by their title, before their long texts
// are read.
func (r *Reader) openJobs(ctx context.Context, c careers, w wish.Wish) ([]*posting.Posting, error) {
	var out []*posting.Posting
	switch c.system {
	case onAshby:
		var list ashbyList
		if err := r.loadJSON(ctx, ashbyFeed(c.org), &list); err != nil {
			return nil, err
		}
		for _, j := range list.Jobs {
			if w.Title(j.Title, j.EmploymentType) && (j.IsListed == nil || *j.IsListed) {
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
			if w.Title(j.Text, j.Categories.Commitment) {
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
			if w.Title(j.Title, "") {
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
			if w.Title(j.Name, j.EmploymentType) {
				p := &posting.Posting{URL: "https://" + c.host + "/job/" + strings.TrimSpace(j.ID), Source: "Personio", Company: personioCompany(c.host)}
				j.fill(p)
				out = append(out, p)
			}
		}
	}
	for _, p := range out {
		r.seenToday(p, inOwnList(p))
	}
	return out, nil
}
