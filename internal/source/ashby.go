package source

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/pay"
	"github.com/DalyChouikh/jobproof/internal/place"
	"github.com/DalyChouikh/jobproof/internal/posting"
)

type ashbyList struct {
	Jobs []ashbyJob
}

type ashbyJob struct {
	ID, Title, Location, EmploymentType, PublishedAt, DescriptionPlain, DescriptionHTML string
	WorkplaceType                                                                       string
	IsRemote                                                                            bool
	IsListed                                                                            *bool
	SecondaryLocations                                                                  []struct{ Location string }
	Address                                                                             struct {
		PostalAddress struct{ AddressCountry string }
	}
	Compensation struct {
		SummaryComponents []struct {
			CompensationType, Interval, CurrencyCode string
			MinValue, MaxValue                       float64
		}
	}
}

func ashbyFeed(org string) string {
	return "https://api.ashbyhq.com/posting-api/job-board/" + url.PathEscape(org) + "?includeCompensation=true"
}

func (r *Reader) ashby(ctx context.Context, p *posting.Posting, org, id string) error {
	p.Source, p.Company = "Ashby", title(org)
	pg, err := r.get(ctx, ashbyFeed(org), "application/json")
	if err != nil {
		return err
	}
	if gone(p, pg, "Ashby") {
		return nil
	}
	var list ashbyList
	if err := json.Unmarshal(pg.body, &list); err != nil {
		p.StatusProof = "Ashby's list of jobs couldn't be read"
		return nil
	}
	for _, j := range list.Jobs {
		if strings.EqualFold(j.ID, id) {
			j.fill(p)
			r.seenToday(p, inOwnList(p))
			return nil
		}
	}
	p.Status, p.StatusProof = posting.Closed, "it is no longer in "+p.Company+"'s own list of open jobs"
	return nil
}

func inOwnList(p *posting.Posting) string {
	return "it is in " + p.Company + "'s own list of open jobs today"
}

func (j ashbyJob) fill(p *posting.Posting) {
	p.Title, p.Location, p.Employment = j.Title, j.Location, j.EmploymentType
	for _, l := range j.SecondaryLocations {
		p.Location += "; " + l.Location
	}
	p.Countries = place.Find(p.Location + "; " + j.Address.PostalAddress.AddressCountry)
	p.Workplace = posting.WorkplaceOf(j.WorkplaceType)
	p.Remote = p.Workplace == posting.Remote
	for _, c := range j.Compensation.SummaryComponents {
		if c.CompensationType == "Salary" {
			p.Pay = append(p.Pay, pay.Field(c.MinValue, c.MaxValue, c.CurrencyCode, c.Interval)...)
		}
	}
	if p.Text = j.DescriptionPlain; p.Text == "" {
		p.Text = posting.HTMLText(j.DescriptionHTML)
	}
	if len(j.PublishedAt) >= 10 {
		p.PostedOn = j.PublishedAt[:10]
	}
}
