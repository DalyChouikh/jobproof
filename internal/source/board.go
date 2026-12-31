package source

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"

	"github.com/DalyChouikh/jobproof/internal/posting"
	"github.com/DalyChouikh/jobproof/internal/wish"
)

const (
	atOnce   = 6   // requests to one site at the same time
	mostRead = 200 // job pages of one site in one search
)

// Board is a place to search for jobs.
type Board struct {
	Name string
	Home string // most of them ask for a link in return
	Asks string // what it asks for beside the wish
	Slow string // why its answer takes long
	Find func(context.Context) Haul
}

// Haul is what one board had. It can hold jobs and a problem.
type Haul struct {
	Jobs    []*posting.Posting `json:"jobs"`
	Unread  int                `json:"unread,omitempty"` // jobs left out because there were too many to read
	Problem string             `json:"problem,omitempty"`
}

// KnownCompanies is the board of the companies behind the jobs that the user has already.
const KnownCompanies = "Companies in your list"

// Known are the boards that jobproof knows without the user's help.
var Known = []struct{ Name, Home, About string }{
	{KnownCompanies, "", "companies whose jobs you checked"},
	{"Germany Dev Jobs", "https://germanydevjobs.com", "tech jobs in Germany and Austria"},
	{"France Dev Jobs", "https://francedevjobs.com", "tech jobs in France"},
	{"Spain Dev Jobs", "https://spain-devjobs.com", "tech jobs in Spain"},
	{"Poland Dev Jobs", "https://poland-devjobs.com", "tech jobs in Poland"},
	{"Arbeitnow", "https://www.arbeitnow.com", "jobs of the last days, mostly in Germany"},
	{"EURES", "https://eures.europa.eu", "IT jobs of Europe's public job agencies"},
	{"Himalayas", "https://" + himalayasHost, "remote jobs"},
	{"Jobicy", "https://jobicy.com", "remote jobs"},
}

// KnownAs names the board that already covers a link, or returns "".
func KnownAs(link string) string {
	u, err := url.Parse(link)
	if err != nil {
		return ""
	}
	if careersOf(link) != (careers{}) {
		return KnownCompanies
	}
	if bare(u.Host) == euresHost && strings.HasPrefix(u.Path, "/eures") {
		return "EURES"
	}
	for _, b := range Known {
		if b.Home != "" && bare(strings.TrimPrefix(b.Home, "https://")) == bare(u.Host) {
			return b.Name
		}
	}
	return ""
}

// Boards returns where to look for a wish. The links are jobs that the user already
// knows: the companies behind them are asked for their other jobs.
func (r *Reader) Boards(w wish.Wish, links []string, sites []Site) []Board {
	var out []Board
	added := map[string]bool{}
	for _, s := range sites {
		added[s.At] = true
		out = append(out, Board{Name: s.Name, Home: s.Link, Asks: s.At, Find: func(ctx context.Context) Haul { return r.searchSite(ctx, w, s, links) }})
	}
	companies := slices.DeleteFunc(careersIn(links), func(c careers) bool { return added[c.home()] })
	if len(companies) > 0 {
		out = append(out, Board{Name: KnownCompanies, Asks: fmt.Sprint(companies), Find: func(ctx context.Context) Haul { return r.searchCompanies(ctx, w, companies) }})
	}
	for _, b := range devBoards {
		if slices.ContainsFunc(b.countries, func(c string) bool { return w.Place([]string{c}, true) }) {
			out = append(out, Board{Name: devNames[b.host], Home: "https://" + b.host, Find: func(ctx context.Context) Haul { return r.searchDevJobs(ctx, w, b.host, links) }})
		}
	}
	if slices.ContainsFunc(arbeitnowCountries, func(c string) bool { return w.Place([]string{c}, true) }) {
		out = append(out, Board{Name: "Arbeitnow", Home: "https://www.arbeitnow.com", Find: func(ctx context.Context) Haul { return r.searchArbeitnow(ctx, w) }})
	}
	if slices.ContainsFunc(euresCountries, func(c string) bool { return w.Place([]string{c}, false) }) {
		out = append(out, Board{Name: "EURES", Home: "https://eures.europa.eu", Slow: "asks for slow visitors, so give it a minute", Find: func(ctx context.Context) Haul { return r.searchEures(ctx, w) }})
	}
	return append(out,
		Board{Name: "Himalayas", Home: "https://" + himalayasHost, Find: func(ctx context.Context) Haul { return r.searchHimalayas(ctx, w) }},
		Board{Name: "Jobicy", Home: "https://jobicy.com", Find: func(ctx context.Context) Haul { return r.searchJobicy(ctx, w) }})
}

func (h *Haul) add(r *Reader, w wish.Wish, p *posting.Posting) {
	r.finish(p)
	if p.Text != "" && p.Status != posting.Closed && w.Fits(p) && !w.Outdated(p) {
		h.Jobs = append(h.Jobs, p)
	}
}

func (h *Haul) stop(ctx context.Context, err error) {
	if err == nil || errors.Is(ctx.Err(), context.Canceled) {
		return
	}
	var refused refusal
	if errors.As(err, &refused) {
		h.Problem = refused.Error()
	} else {
		h.Problem = why(err)
	}
}

// refusal is an answer without jobs in it.
type refusal string

func (r refusal) Error() string { return string(r) }

func (pg page) refused() error {
	switch {
	case pg.asksForPerson:
		return refusal("it asks for a human check, so I didn't go further")
	case pg.status == http.StatusTooManyRequests:
		return refusal("it was asked too often; try again later")
	case pg.status != http.StatusOK:
		return refusal(fmt.Sprintf("it answered with an error (%d)", pg.status))
	}
	return nil
}

func (r *Reader) load(ctx context.Context, link, accept string, into func([]byte) error) error {
	pg, err := r.get(ctx, link, accept)
	if err != nil {
		return err
	}
	if err := pg.refused(); err != nil {
		return err
	}
	return unreadable(into(pg.body))
}

func unreadable(err error) error {
	if err != nil {
		return refusal("its answer couldn't be read")
	}
	return nil
}

func (r *Reader) loadJSON(ctx context.Context, link string, v any) error {
	return r.load(ctx, link, "application/json", func(b []byte) error { return json.Unmarshal(b, v) })
}

// inParallel keeps the order of the items.
func inParallel[T, R any](items []T, most int, do func(T) R) []R {
	out := make([]R, len(items))
	free := make(chan struct{}, most)
	var all sync.WaitGroup
	for i, x := range items {
		free <- struct{}{}
		all.Go(func() {
			defer func() { <-free }()
			out[i] = do(x)
		})
	}
	all.Wait()
	return out
}
