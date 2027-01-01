package source

import (
	"context"
	"encoding/json"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/pay"
	"github.com/DalyChouikh/jobproof/internal/place"
	"github.com/DalyChouikh/jobproof/internal/posting"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/wish"
)

const jobicyFeed = "https://jobicy.com/api/jobs?count=100"

type jobicyJob struct {
	URL, JobTitle, CompanyName, JobGeo, JobDescription string
	JobType                                            []string
	PubDate, ExpiryDate                                string
	SalaryMin, SalaryMax                               json.Number
	SalaryCurrency, SalaryPeriod                       string
}

var jobicyIndustries = map[string]string{"ai": "data-science", "data": "data-science", "cloud": "admin", "security": "cybersecurity"}

func (r *Reader) searchJobicy(ctx context.Context, w wish.Wish) Haul {
	var h Haul
	for _, f := range jobicyFilters(w) {
		var pg struct{ Jobs []jobicyJob }
		if err := r.loadJSON(ctx, jobicyFeed+"&"+f, &pg); err != nil {
			h.stop(ctx, err)
			return h
		}
		for _, j := range pg.Jobs {
			p := &posting.Posting{URL: j.URL}
			r.fillJobicy(p, j)
			h.add(r, w, p)
		}
	}
	return h
}

func jobicyFilters(w wish.Wish) []string {
	if w.Looking == profile.Internship {
		return []string{"type=internship"}
	}
	var filters []string
	if !w.OnlyOwnAreas() {
		filters = append(filters, "industry=engineering")
	}
	for _, a := range w.Areas {
		if f := "industry=" + jobicyIndustries[a]; jobicyIndustries[a] != "" && !slices.Contains(filters, f) {
			filters = append(filters, f)
		}
	}
	if own := w.OwnAreas(); len(own) > 0 {
		filters = append(filters, "tag="+url.QueryEscape(`"`+strings.Join(own, `","`)+`"`))
	}
	return filters
}

var jobicyID = regexp.MustCompile(`^(\d+)-`)

func jobicyJobID(parts []string) string {
	if len(parts) == 2 && parts[0] == "jobs" {
		if m := jobicyID.FindStringSubmatch(parts[1]); m != nil {
			return m[1]
		}
	}
	return ""
}

func (r *Reader) jobicy(ctx context.Context, p *posting.Posting, id string) error {
	p.Source = "Jobicy"
	pg, err := r.get(ctx, "https://jobicy.com/api/jobs?jobId="+url.QueryEscape(id), "application/json")
	if err != nil {
		return err
	}
	if gone(p, pg, "Jobicy") {
		return nil
	}
	var answer struct{ Jobs []jobicyJob }
	if err := json.Unmarshal(pg.body, &answer); err != nil || len(answer.Jobs) != 1 {
		p.StatusProof = "Jobicy's answer couldn't be read"
		return nil
	}
	r.fillJobicy(p, answer.Jobs[0])
	return nil
}

func (r *Reader) fillJobicy(p *posting.Posting, j jobicyJob) {
	least, _ := j.SalaryMin.Float64()
	most, _ := j.SalaryMax.Float64()
	p.Source, p.Title, p.Company, p.Employment = "Jobicy", j.JobTitle, j.CompanyName, strings.Join(j.JobType, ", ")
	p.Text, p.PostedOn = posting.HTMLText(j.JobDescription), date(j.PubDate)
	p.Pay = pay.Field(least, most, j.SalaryCurrency, salaryPeriods[j.SalaryPeriod])
	p.Remote, p.Workplace = true, posting.Remote
	p.Location, p.Countries = "Remote, "+j.JobGeo, place.Find(j.JobGeo)
	p.OnlyFrom = len(p.Countries) > 0
	p.Status, p.StatusProof = posting.Open, "Jobicy lists it as open today"
	if end := date(j.ExpiryDate); end != "" && end < r.today() {
		p.Status, p.StatusProof = posting.Closed, "Jobicy stopped listing it on "+end
	}
}
