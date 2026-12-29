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

func (r *Reader) ashby(ctx context.Context, p *posting.Posting, org, id string) error {
	p.Source = "Ashby"
	pg, err := r.get(ctx, "https://api.ashbyhq.com/posting-api/job-board/"+url.PathEscape(org)+"?includeCompensation=true", "application/json")
	if err != nil {
		return err
	}
	if gone(p, pg.status, "Ashby") {
		return nil
	}
	var list struct {
		Jobs []struct {
			ID, Title, Location, EmploymentType, PublishedAt, DescriptionPlain, DescriptionHTML string
			WorkplaceType                                                                       string
			IsRemote                                                                            bool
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
	}
	if err := json.Unmarshal(pg.body, &list); err != nil {
		p.StatusProof = "Ashby's list of jobs couldn't be read"
		return nil
	}
	for _, j := range list.Jobs {
		if !strings.EqualFold(j.ID, id) {
			continue
		}
		p.Title, p.Company, p.Location, p.Employment = j.Title, title(org), j.Location, j.EmploymentType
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
		r.seenToday(p, "it is in "+p.Company+"'s own list of open jobs today")
		return nil
	}
	p.Company = title(org)
	p.Status, p.StatusProof = posting.Closed, "it is no longer in "+p.Company+"'s own list of open jobs"
	return nil
}
