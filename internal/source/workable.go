package source

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/posting"
)

const workableAPI = "https://apply.workable.com/api/"

// workable asks for the company's name too, unless the posting has it.
func (r *Reader) workable(ctx context.Context, p *posting.Posting, account, code string) error {
	p.Source = "Workable"
	nameless := p.Company == ""
	if nameless {
		p.Company = title(account)
	}
	account = url.PathEscape(account)
	pg, err := r.get(ctx, workableAPI+"v2/accounts/"+account+"/jobs/"+url.PathEscape(code), "application/json")
	if err != nil {
		return err
	}
	if gone(p, pg, "Workable") {
		return nil
	}
	type where struct {
		City, Region, Country string
		Hidden                bool
	}
	var j struct {
		Title, State, Published, Workplace, Description, Requirements, Benefits string

		Remote    bool
		Location  where
		Locations []where
	}
	if err := json.Unmarshal(pg.body, &j); err != nil || j.Title == "" {
		p.StatusProof = "Workable's answer couldn't be read"
		return nil
	}
	p.Title, p.PostedOn = j.Title, date(j.Published)
	p.Text = posting.HTMLText(strings.Join([]string{j.Description, j.Requirements, j.Benefits}, "\n"))
	p.Workplace = posting.WorkplaceOf(j.Workplace)
	p.Remote = j.Remote || p.Workplace == posting.Remote
	if len(j.Locations) == 0 {
		j.Locations = []where{j.Location}
	}
	var places []string
	for _, l := range j.Locations {
		if s := joined(l.City, l.Region, l.Country); s != "" && !l.Hidden {
			places = append(places, s)
		}
	}
	p.Location = strings.Join(places, "; ")
	if nameless {
		r.workableName(ctx, p, account)
	}
	if j.State != "published" {
		p.StatusProof = fmt.Sprintf("Workable lists it as %q", j.State)
		return nil
	}
	r.seenToday(p, "it is among "+p.Company+"'s open jobs on Workable today")
	return nil
}

func (r *Reader) workableName(ctx context.Context, p *posting.Posting, account string) {
	var a struct{ Name string }
	if pg, err := r.get(ctx, workableAPI+"v1/accounts/"+account, "application/json"); err == nil && pg.status < 400 && json.Unmarshal(pg.body, &a) == nil && a.Name != "" {
		p.Company = a.Name
	}
}
