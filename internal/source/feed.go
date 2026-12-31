package source

import (
	"context"
	"net/url"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/posting"
)

type reading func(*Reader, context.Context, *posting.Posting) error

// feed returns how to read a job from the official feed of its job system, or nil.
func feed(u *url.URL) reading {
	host := strings.TrimPrefix(strings.ToLower(u.Host), "www.")
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	switch {
	case devJobs.MatchString(host) && len(parts) == 2 && parts[0] == "jobs":
		return func(r *Reader, ctx context.Context, p *posting.Posting) error { return r.devJobs(ctx, p, host) }
	case host == "jobs.ashbyhq.com" && len(parts) >= 2:
		return func(r *Reader, ctx context.Context, p *posting.Posting) error {
			return r.ashby(ctx, p, parts[0], parts[1])
		}
	case (host == "jobs.lever.co" || host == "jobs.eu.lever.co") && len(parts) >= 2:
		return func(r *Reader, ctx context.Context, p *posting.Posting) error {
			return r.lever(ctx, p, host, parts[0], parts[1])
		}
	case personioHost.MatchString(host) && len(parts) >= 2 && parts[0] == "job":
		return func(r *Reader, ctx context.Context, p *posting.Posting) error {
			return r.personio(ctx, p, host, parts[1])
		}
	case bambooHost.MatchString(host):
		if id := bambooJob(parts, u.Query()); id != "" {
			company := bambooHost.FindStringSubmatch(host)[1]
			return func(r *Reader, ctx context.Context, p *posting.Posting) error { return r.bamboo(ctx, p, company, id) }
		}
	case host == "apply.workable.com" && len(parts) >= 3 && parts[1] == "j":
		return func(r *Reader, ctx context.Context, p *posting.Posting) error {
			return r.workable(ctx, p, parts[0], parts[2])
		}
	case host == himalayasHost:
		if path := himalayasPath(parts); path != "" {
			return func(r *Reader, ctx context.Context, p *posting.Posting) error { return r.himalayas(ctx, p, path) }
		}
	case euresID(u) != "":
		return func(r *Reader, ctx context.Context, p *posting.Posting) error { return r.eures(ctx, p, euresID(u)) }
	case host == "jobicy.com":
		if id := jobicyJobID(parts); id != "" {
			return func(r *Reader, ctx context.Context, p *posting.Posting) error { return r.jobicy(ctx, p, id) }
		}
	case greenhouseHost.MatchString(host):
		if board, id := greenhouseJob(parts, u.Query()); id != "" {
			return func(r *Reader, ctx context.Context, p *posting.Posting) error { return r.greenhouse(ctx, p, board, id) }
		}
	}
	return nil
}
