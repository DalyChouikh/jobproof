package source

import (
	"context"
	"encoding/xml"
	"regexp"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/posting"
)

var personioHost = regexp.MustCompile(`^[a-z0-9-]+\.jobs\.personio\.(de|com)$`)

func (r *Reader) personio(ctx context.Context, p *posting.Posting, host, id string) error {
	p.Source, p.Company = "Personio", title(strings.SplitN(host, ".", 2)[0])
	pg, err := r.get(ctx, "https://"+host+"/xml", "application/xml, text/xml")
	if err != nil {
		return err
	}
	if gone(p, pg.status, "Personio") {
		return nil
	}
	var feed struct {
		Position []struct {
			ID             string   `xml:"id"`
			Name           string   `xml:"name"`
			Subcompany     string   `xml:"subcompany"`
			Office         string   `xml:"office"`
			More           []string `xml:"additionalOffices>office"`
			EmploymentType string   `xml:"employmentType"`
			CreatedAt      string   `xml:"createdAt"`
			Parts          []struct {
				Name  string `xml:"name"`
				Value string `xml:"value"`
			} `xml:"jobDescriptions>jobDescription"`
		} `xml:"position"`
	}
	if err := xml.Unmarshal(pg.body, &feed); err != nil {
		p.StatusProof = "Personio's list of jobs couldn't be read"
		return nil
	}
	for _, j := range feed.Position {
		if strings.TrimSpace(j.ID) != id {
			continue
		}
		p.Title, p.Employment = j.Name, j.EmploymentType
		p.Location = strings.Join(append([]string{j.Office}, j.More...), "; ")
		if s := strings.TrimSpace(j.Subcompany); s != "" {
			p.Company = s
		}
		var text []string
		for _, d := range j.Parts {
			text = append(text, d.Name, posting.HTMLText(d.Value))
		}
		p.Text = strings.Join(text, "\n\n")
		if len(j.CreatedAt) >= 10 {
			p.PostedOn = j.CreatedAt[:10]
		}
		r.seenToday(p, "it is in "+p.Company+"'s own list of open jobs today")
		return nil
	}
	p.Status, p.StatusProof = posting.Closed, "it is no longer in "+p.Company+"'s own list of open jobs"
	return nil
}
