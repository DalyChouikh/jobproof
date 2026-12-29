package source

import (
	"context"
	"strings"
	"time"

	"github.com/DalyChouikh/jobproof/internal/posting"
	"github.com/DalyChouikh/jobproof/internal/wish"
)

const (
	arbeitnowFeed  = "https://www.arbeitnow.com/api/job-board-api"
	arbeitnowPages = 10          // of 300 jobs, the newest first
	arbeitnowPause = time.Second // it asks faster readers if they are human
)

// arbeitnowCountries are the ones in its feed. Most of its jobs are in Germany.
var arbeitnowCountries = []string{"DE", "GB", "FR", "NL", "CH"}

func (r *Reader) searchArbeitnow(ctx context.Context, w wish.Wish) Haul {
	var h Haul
	next := arbeitnowFeed
	for number := range arbeitnowPages {
		if number > 0 && !wait(ctx, arbeitnowPause) {
			return h
		}
		var pg struct {
			Data []struct {
				CompanyName                       string `json:"company_name"`
				Title, Description, URL, Location string
				Remote                            bool
				JobTypes                          []string `json:"job_types"`
				CreatedAt                         int64    `json:"created_at"`
			}
			Links struct{ Next string }
		}
		if err := r.loadJSON(ctx, next, &pg); err != nil {
			h.stop(ctx, err)
			return h
		}
		for _, j := range pg.Data {
			kind := strings.Join(j.JobTypes, ", ")
			if !w.Title(j.Title, kind) {
				continue
			}
			h.add(r, w, &posting.Posting{
				URL: j.URL, Source: "Arbeitnow", Title: j.Title, Company: j.CompanyName, Location: j.Location, Remote: j.Remote,
				Employment: kind, Text: posting.HTMLText(j.Description), PostedOn: day(j.CreatedAt),
				Status: posting.Open, StatusProof: "Arbeitnow lists it as open today",
			})
		}
		if next = pg.Links.Next; !strings.HasPrefix(next, arbeitnowFeed) {
			return h
		}
	}
	return h
}

func day(unix int64) string {
	if unix <= 0 {
		return ""
	}
	return time.Unix(unix, 0).UTC().Format(time.DateOnly)
}
