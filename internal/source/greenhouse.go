package source

import (
	"context"
	"encoding/json"
	"net/url"
	"regexp"

	"github.com/DalyChouikh/jobproof/internal/pay"
	"github.com/DalyChouikh/jobproof/internal/posting"
	"golang.org/x/net/html"
)

var (
	greenhouseHost  = regexp.MustCompile(`^(?:job-)?boards(?:\.eu)?\.greenhouse\.io$`)
	greenhouseBoard = regexp.MustCompile(`(?i)greenhouse\.io/(?:v1/boards/|embed/job_(?:board|app)(?:/js)?/?\?(?:[^"'\s<>]*&(?:amp;)?)?for=)?([a-z0-9_-]+)`)
	numbers         = regexp.MustCompile(`^\d+$`)
)

func greenhouseJob(parts []string, q url.Values) (board, id string) {
	switch {
	case len(parts) >= 3 && parts[1] == "jobs":
		board, id = parts[0], parts[2]
	case parts[0] == "embed":
		if board, id = q.Get("for"), q.Get("token"); id == "" {
			id = q.Get("gh_jid")
		}
	}
	if board == "" || !numbers.MatchString(id) {
		return "", ""
	}
	return board, id
}

// greenhouseLink finds the job of a company page that shows it from Greenhouse.
func greenhouseLink(id, content string) string {
	if !numbers.MatchString(id) {
		return ""
	}
	for _, m := range greenhouseBoard.FindAllStringSubmatch(content, -1) {
		if board := m[1]; board != "embed" && board != "v1" {
			return "https://job-boards.greenhouse.io/" + board + "/jobs/" + id
		}
	}
	return ""
}

type greenhouseAd struct {
	ID                  int64
	Title, Content      string
	Location            struct{ Name string }
	CompanyName         string `json:"company_name"`
	FirstPublished      string `json:"first_published"`
	ApplicationDeadline string `json:"application_deadline"`
	PayRanges           []struct {
		Least    float64 `json:"min_cents"`
		Most     float64 `json:"max_cents"`
		Currency string  `json:"currency_type"`
	} `json:"pay_input_ranges"`
}

func greenhouseFeed(board string) string {
	return "https://boards-api.greenhouse.io/v1/boards/" + url.PathEscape(board) + "/jobs"
}

func (r *Reader) greenhouse(ctx context.Context, p *posting.Posting, board, id string) error {
	p.Source, p.Company = "Greenhouse", title(board)
	pg, err := r.get(ctx, greenhouseFeed(board)+"/"+id+"?pay_transparency=true", "application/json")
	if err != nil {
		return err
	}
	if gone(p, pg, "Greenhouse") {
		return nil
	}
	var j greenhouseAd
	if err := json.Unmarshal(pg.body, &j); err != nil || j.Title == "" {
		p.StatusProof = "Greenhouse's answer couldn't be read"
		return nil
	}
	j.fill(p)
	r.seenToday(p, inOwnFeed(p))
	return nil
}

func (j greenhouseAd) fill(p *posting.Posting) {
	p.Title, p.Location, p.Text = j.Title, j.Location.Name, posting.HTMLText(html.UnescapeString(j.Content))
	if j.CompanyName != "" {
		p.Company = j.CompanyName
	}
	p.PostedOn, p.Deadline = date(j.FirstPublished), date(j.ApplicationDeadline)
	for _, x := range j.PayRanges {
		p.Pay = append(p.Pay, pay.Field(x.Least/100, x.Most/100, x.Currency, "")...)
	}
}
