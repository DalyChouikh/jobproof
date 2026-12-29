package source

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"time"

	"github.com/DalyChouikh/jobproof/internal/pay"
	"github.com/DalyChouikh/jobproof/internal/place"
	"github.com/DalyChouikh/jobproof/internal/posting"
)

type leverJob struct {
	ID, Text, DescriptionPlain, AdditionalPlain, OpeningPlain, SalaryDescriptionPlain string
	Country, WorkplaceType                                                            string
	CreatedAt                                                                         int64
	Categories                                                                        struct {
		Commitment, Location string
		AllLocations         []string
	}
	Lists       []struct{ Text, Content string }
	SalaryRange *struct {
		Min, Max           float64
		Currency, Interval string
	}
}

func leverFeed(host, org string) string {
	api := "https://api.lever.co"
	if strings.Contains(host, ".eu.") {
		api = "https://api.eu.lever.co"
	}
	return api + "/v0/postings/" + url.PathEscape(org)
}

func (r *Reader) lever(ctx context.Context, p *posting.Posting, host, org, id string) error {
	p.Source, p.Company = "Lever", title(org)
	pg, err := r.get(ctx, leverFeed(host, org)+"/"+url.PathEscape(id), "application/json")
	if err != nil {
		return err
	}
	if gone(p, pg, "Lever") {
		return nil
	}
	var j leverJob
	if err := json.Unmarshal(pg.body, &j); err != nil || j.Text == "" {
		p.StatusProof = "Lever's answer couldn't be read"
		return nil
	}
	j.fill(p)
	r.seenToday(p, inOwnFeed(p))
	return nil
}

func inOwnFeed(p *posting.Posting) string { return "it is in " + p.Company + "'s own job feed today" }

func (j leverJob) fill(p *posting.Posting) {
	p.Title, p.Location, p.Employment = j.Text, j.Categories.Location, j.Categories.Commitment
	if len(j.Categories.AllLocations) > 1 {
		p.Location = strings.Join(j.Categories.AllLocations, "; ")
	}
	p.Workplace = posting.WorkplaceOf(j.WorkplaceType)
	p.Remote = p.Workplace == posting.Remote
	if r := j.SalaryRange; r != nil {
		p.Pay = pay.Field(r.Min, r.Max, r.Currency, r.Interval)
	}
	p.Countries = place.Find(p.Location)
	if c := place.Code(j.Country); c != "" && !place.Has(p.Countries, c) {
		p.Countries = append(p.Countries, c)
	}
	text := []string{j.OpeningPlain, j.DescriptionPlain}
	for _, l := range j.Lists {
		text = append(text, l.Text, posting.HTMLText(l.Content))
	}
	p.Text = strings.Join(append(text, j.SalaryDescriptionPlain, j.AdditionalPlain), "\n\n")
	if j.CreatedAt > 0 {
		p.PostedOn = time.UnixMilli(j.CreatedAt).UTC().Format(time.DateOnly)
	}
}
