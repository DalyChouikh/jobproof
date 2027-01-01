package source

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/pay"
	"github.com/DalyChouikh/jobproof/internal/place"
	"github.com/DalyChouikh/jobproof/internal/posting"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/wish"
)

const (
	himalayasHost     = "himalayas.app"
	himalayasFeed     = "https://" + himalayasHost + "/jobs/api"
	himalayasRequests = 24
	himalayasPages    = 3
	mostNamed         = 4 // countries that fit in a line
	centralEurope     = "1"
)

type himalayasJob struct {
	Title, CompanyName, EmploymentType, Description string
	ApplicationLink, Currency, SalaryPeriod         string
	MinSalary, MaxSalary                            float64
	LocationRestrictions                            []string
	PubDate, ExpiryDate                             int64
}

var himalayasTypes = map[string]string{profile.Internship: "Intern", profile.Freelance: "Contractor"}

var himalayasWords = map[string]string{
	"backend": "backend", "frontend": "frontend", "fullstack": "full stack", "ai": "machine learning", "data": "data",
	"cloud": "devops", "mobile": "mobile", "security": "security",
}

func (r *Reader) searchHimalayas(ctx context.Context, w wish.Wish) Haul {
	var h Haul
	questions := himalayasQuestions(w)
	seen := map[string]bool{}
	asked := 0
	for number := 1; number <= himalayasPages; number++ {
		var more []url.Values
		for _, q := range questions {
			if asked++; asked > himalayasRequests {
				return h
			}
			q.Set("page", fmt.Sprint(number))
			var pg struct{ Jobs []himalayasJob }
			if err := r.loadJSON(ctx, himalayasFeed+"/search?"+q.Encode(), &pg); err != nil {
				h.stop(ctx, err)
				return h
			}
			if len(pg.Jobs) > 0 {
				more = append(more, q)
			}
			for _, j := range pg.Jobs {
				if seen[j.ApplicationLink] || !w.Title(j.Title, j.EmploymentType) {
					continue
				}
				seen[j.ApplicationLink] = true
				p := &posting.Posting{URL: j.ApplicationLink}
				r.fillHimalayas(p, j)
				h.add(r, w, p)
			}
		}
		questions = more
	}
	return h
}

// himalayasQuestions asks for every kind of work in every place, because the site
// takes one of each at a time.
func himalayasQuestions(w wish.Wish) []url.Values {
	words := w.OwnAreas()
	if !w.OnlyOwnAreas() {
		words = append(words, "software")
	}
	for _, a := range w.Areas {
		if x := himalayasWords[a]; x != "" {
			words = append(words, x)
		}
	}
	places := []url.Values{{}}
	if !w.Anywhere() {
		places = nil
		for _, c := range w.Countries() {
			if c == place.EU {
				places = append(places, url.Values{"timezone": {centralEurope}})
			} else {
				places = append(places, url.Values{"country": {c}})
			}
		}
	}
	var out []url.Values
	for _, x := range words {
		for _, at := range places {
			q := maps.Clone(at)
			q.Set("q", x)
			q.Set("sort", "recent")
			if kind := himalayasTypes[w.Looking]; kind != "" {
				q.Set("employment_type", kind)
			}
			out = append(out, q)
		}
	}
	return out
}

func himalayasPath(parts []string) string {
	if len(parts) == 4 && parts[0] == "companies" && parts[2] == "jobs" {
		return strings.Join(parts, "/")
	}
	return ""
}

func (r *Reader) himalayas(ctx context.Context, p *posting.Posting, path string) error {
	p.Source = "Himalayas"
	pg, err := r.get(ctx, himalayasFeed+"/"+path, "application/json")
	if err != nil {
		return err
	}
	if gone(p, pg, "Himalayas") {
		return nil
	}
	var answer struct{ Job himalayasJob }
	if err := json.Unmarshal(pg.body, &answer); err != nil || answer.Job.Title == "" {
		p.StatusProof = "the answer of Himalayas couldn't be read"
		return nil
	}
	r.fillHimalayas(p, answer.Job)
	return nil
}

func (r *Reader) fillHimalayas(p *posting.Posting, j himalayasJob) {
	p.Source, p.Title, p.Company, p.Employment = "Himalayas", j.Title, j.CompanyName, j.EmploymentType
	p.Text, p.PostedOn = posting.HTMLText(j.Description), day(j.PubDate)
	p.Pay = pay.Field(j.MinSalary, j.MaxSalary, j.Currency, salaryPeriods[j.SalaryPeriod])
	p.Remote, p.Workplace, p.OnlyFrom = true, posting.Remote, len(j.LocationRestrictions) > 0
	for _, name := range j.LocationRestrictions {
		if c := place.Code(name); c != "" && !place.Has(p.Countries, c) {
			p.Countries = append(p.Countries, c)
		}
	}
	switch n := len(j.LocationRestrictions); {
	case n == 0:
		p.Location = "Remote, worldwide"
	case n > mostNamed:
		p.Location = fmt.Sprintf("Remote, in %d countries", n)
	default:
		p.Location = "Remote, " + strings.Join(j.LocationRestrictions, ", ")
	}
	p.Status, p.StatusProof = posting.Open, "Himalayas lists it as open today"
	if j.ExpiryDate > 0 && day(j.ExpiryDate) < r.today() {
		p.Status, p.StatusProof = posting.Closed, "Himalayas stopped listing it on "+day(j.ExpiryDate)
	}
}

var salaryPeriods = map[string]string{"hourly": "hour", "weekly": "week", "monthly": "month", "annual": "year", "yearly": "year"}
