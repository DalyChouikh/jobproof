package source

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/posting"
)

var bambooHost = regexp.MustCompile(`^([a-z0-9-]+)\.bamboohr\.com$`)

func bambooJob(parts []string, q url.Values) string {
	id := ""
	switch {
	case len(parts) >= 2 && parts[0] == "careers":
		id = parts[1]
	case len(parts) == 2 && parts[0] == "jobs" && parts[1] == "view.php":
		id = q.Get("id")
	}
	if !numbers.MatchString(id) {
		return ""
	}
	return id
}

// BambooHR's numbers for where the work is done.
var bambooWorkplace = map[string]posting.Workplace{"0": posting.OnSite, "1": posting.Remote, "2": posting.Hybrid}

func (r *Reader) bamboo(ctx context.Context, p *posting.Posting, company, id string) error {
	p.Source, p.Company = "BambooHR", title(company)
	pg, err := r.get(ctx, "https://"+company+".bamboohr.com/careers/"+id+"/detail", "application/json")
	if err != nil {
		return err
	}
	if gone(p, pg, "BambooHR") {
		return nil
	}
	var answer struct {
		Result struct {
			JobOpening struct {
				JobOpeningName, JobOpeningStatus, EmploymentStatusLabel string
				Description, Compensation, DatePosted, LocationType     string
				Location                                                struct{ City, State, AddressCountry string }
				AtsLocation                                             struct{ City, State, Country string }
			}
		}
	}
	err = json.Unmarshal(pg.body, &answer)
	j := answer.Result.JobOpening
	if err != nil || j.JobOpeningName == "" {
		p.StatusProof = "BambooHR's answer couldn't be read"
		return nil
	}
	p.Title, p.Employment, p.PostedOn = j.JobOpeningName, j.EmploymentStatusLabel, date(j.DatePosted)
	p.Text = posting.HTMLText(j.Description)
	if j.Compensation != "" {
		p.Text += "\n\nCompensation: " + j.Compensation
	}
	if p.Location = joined(j.Location.City, j.Location.State, j.Location.AddressCountry); p.Location == "" {
		p.Location = joined(j.AtsLocation.City, j.AtsLocation.State, j.AtsLocation.Country)
	}
	p.Workplace = bambooWorkplace[j.LocationType]
	p.Remote = p.Workplace == posting.Remote
	if !strings.EqualFold(j.JobOpeningStatus, "open") {
		p.StatusProof = fmt.Sprintf("BambooHR lists it as %q", j.JobOpeningStatus)
		return nil
	}
	r.seenToday(p, "it is among "+p.Company+"'s open jobs on BambooHR today")
	return nil
}
