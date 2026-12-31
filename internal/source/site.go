package source

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/DalyChouikh/jobproof/internal/posting"
	"github.com/DalyChouikh/jobproof/internal/wish"
	"golang.org/x/net/html"
	"golang.org/x/net/publicsuffix"
)

const (
	mostOfASite = 60 // job pages in one search
	siteTime    = 80 * time.Second
	samples     = 3

	longestTrial = 2 * time.Minute
	mostAlike    = 2 // more links with the same words say "Read more", not a title
)

// Site is a job site that the user added, with what jobproof found out about it.
type Site struct {
	Name    string `yaml:"name" json:"name"`
	Link    string `yaml:"link" json:"link"`
	Kind    Kind   `yaml:"kind" json:"kind"`
	Way     Way    `yaml:"way" json:"way"`
	At      string `yaml:"at" json:"at"`                                 // where its list is
	Jobs    string `yaml:"jobs,omitempty" json:"jobs,omitempty"`         // what the addresses of its jobs look like
	JobData bool   `yaml:"job_data,omitempty" json:"job_data,omitempty"` // its job pages carry data for search engines
}

type Kind string

const (
	JobBoard   Kind = "board"
	OneCompany Kind = "company"
)

// As is the site as the user says it is. A board doesn't get the name of the one company
// whose jobs were read there.
func (s Site) As(k Kind) Site {
	if u := cleanURL(s.Link); u != nil && k == JobBoard && s.Kind == OneCompany {
		s.Name = bare(u.Host)
	}
	s.Kind = k
	return s
}

// Trial is what jobproof saw when it tried to search a site.
type Trial struct {
	Site Site
	Jobs int                // that its list names
	Read []*posting.Posting // the ones that were opened to be sure
}

// Caution is what the user has to look up, because only a person can read the terms of a site.
func (t *Trial) Caution() string {
	if t.Site.Way == BySystem {
		return ""
	}
	return "Its robots.txt doesn't keep programs out, but its terms of use can. Look there before you add it."
}

func (t *Trial) String() string {
	where := t.Site.Name
	if u := cleanURL(t.Site.Link); u != nil && t.Site.Way != BySystem {
		where = bare(u.Host)
	}
	switch t.Jobs {
	case 0:
		return "It works, but " + where + " has no open job right now."
	case 1:
		return "It works. 1 job is on " + where + " now:"
	}
	return fmt.Sprintf("It works. %d jobs are on %s now. I opened these to be sure:", t.Jobs, where)
}

var (
	ErrShowAJob    = errors.New("I can't tell its jobs from its other pages. If that wasn't the link of one job, try with one")
	ErrKeepsAway   = errors.New("the site asks programs not to read its jobs, in its robots.txt, so I leave it alone")
	errNoAnswer    = errors.New("the site doesn't say right now what programs may read there. Try again later")
	errTurnsAway   = errors.New("its job pages turn programs away, so I leave it alone")
	errTooSlow     = errors.New("the site is too slow, so I stopped after two minutes")
	errNoList      = errors.New("I found no list of its jobs that a program can read")
	errOnlyNumbers = errors.New("it lists its jobs by number, without their titles, so I can't tell which are for you. Open a page there that shows the jobs you look for, and give me that link")
	errEmptyPages  = errors.New("its pages show nothing without a browser, and a search would have to open too many of them that way")
)

// Try finds out how to search a site, from the link of one of its jobs or of its list
// of jobs. It reads a few jobs to be sure that it works.
func (r *Reader) Try(ctx context.Context, link string) (*Trial, error) {
	limited, cancel := context.WithTimeout(ctx, longestTrial)
	defer cancel()
	t, err := r.try(limited, link)
	if err != nil && ctx.Err() == nil && limited.Err() != nil {
		return nil, errTooSlow
	}
	return t, err
}

func (r *Reader) try(ctx context.Context, link string) (*Trial, error) {
	link, err := Clean(link)
	if err != nil {
		return nil, err
	}
	u, _ := url.Parse(link)
	if neverOpened(u.Hostname()) {
		return nil, ErrNeverOpened
	}
	if c := careersOf(link); c != (careers{}) {
		return r.tryCareers(ctx, c)
	}
	if name := KnownAs(link); name != "" {
		return nil, fmt.Errorf("I look for jobs on %s already", name)
	}
	rules, err := r.robotsOf(ctx, u)
	if err != nil {
		return nil, err
	}
	if !rules.allows(u) {
		return nil, ErrKeepsAway
	}
	s := &scout{Reader: r.remembering(), at: u, rules: rules}
	return s.try(ctx)
}

func (r *Reader) tryCareers(ctx context.Context, c careers) (*Trial, error) {
	t := &Trial{Site: Site{Name: c.name(), Link: c.home(), Kind: OneCompany, Way: BySystem, At: c.home()}}
	jobs, err := r.openJobs(ctx, c, func(string, string) bool {
		t.Jobs++
		return t.Jobs <= samples
	})
	if err != nil {
		return nil, plainly(err)
	}
	for _, p := range jobs {
		r.finish(p)
		t.Site.Name = cmp.Or(jobs[0].Company, t.Site.Name)
	}
	t.Read = jobs
	return t, nil
}

func plainly(err error) error {
	var refused refusal
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, ErrNeverOpened):
		return err
	case errors.As(err, &refused):
		return errors.New("I can't read its list of jobs: " + refused.Error())
	}
	return errors.New("I can't read its list of jobs: " + why(err))
}

// scout looks around on one site.
type scout struct {
	*Reader
	at      *url.URL
	rules   robots
	name    string
	feeds   []string
	systems []careers
	lists   []listing
	trouble error // why the page of the link gave nothing
	empty   bool  // the page of the link needs a browser
}

func (s *scout) try(ctx context.Context) (*Trial, error) {
	job, last, err := s.follow(ctx, s.at.String())
	if c := careersOf(last); err == nil && c != (careers{}) {
		return s.tryCareers(ctx, c)
	}
	isJob := err == nil && job.Title != "" && !careersTitle.MatchString(job.Title) && (job.Status == posting.Open || job.Status == posting.Closed)
	pages := []string{s.at.String()}
	if isJob {
		pages = above(s.at)
	}
	for _, p := range pages {
		s.lookAt(ctx, p, isJob)
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if len(s.systems) == 1 && !isJob {
		return s.tryCareers(ctx, s.systems[0])
	}
	s.collect(ctx)
	var all []*url.URL
	for _, l := range s.lists {
		for _, e := range l.entries {
			all = append(all, e.link)
		}
	}
	patterns := []pattern{patternOf(s.at, all)}
	if !isJob {
		patterns = guesses(under(s.at, all))
		for _, p := range guesses(all) {
			if !slices.Contains(patterns, p) {
				patterns = append(patterns, p)
			}
		}
		if patterns == nil {
			return nil, s.nothing(all)
		}
	}
	outcome := errNoList
	for _, p := range patterns {
		t, err := s.confirm(ctx, p, isJob)
		if err == nil || ctx.Err() != nil || errors.Is(err, errTurnsAway) {
			return t, err
		}
		if !errors.Is(outcome, errOnlyNumbers) {
			outcome = err
		}
	}
	if !isJob && !errors.Is(outcome, errEmptyPages) && !errors.Is(outcome, ErrKeepsAway) && !errors.Is(outcome, errOnlyNumbers) {
		outcome = s.nothing(all)
	}
	return nil, outcome
}

func (s *scout) nothing(all []*url.URL) error {
	switch {
	case s.trouble != nil && len(all) == 0:
		return plainly(s.trouble)
	case s.empty:
		return errEmptyPages
	case len(all) == 0:
		return errNoList
	}
	return ErrShowAJob
}

// above returns the pages over a job, where a list of jobs often is.
func above(job *url.URL) []string {
	parts := partsOf(job)
	var out []string
	for n := len(parts) - 1; n >= 0 && len(out) < 3; n-- {
		u := *job
		u.Path, u.RawQuery = "/"+strings.Join(parts[:n], "/"), ""
		out = append(out, u.String())
	}
	if job.RawQuery != "" {
		u := *job
		u.RawQuery = ""
		out = append([]string{u.String()}, out...)
	}
	return out
}

func (s *scout) lookAt(ctx context.Context, link string, isJob bool) {
	u, err := url.Parse(link)
	if err != nil || !s.rules.allows(u) {
		return
	}
	doc, final, err := s.page(ctx, link)
	if err != nil {
		if !isJob {
			s.trouble = err
		}
		return
	}
	if name := meta(doc)["og:site_name"]; s.name == "" && !anySite.MatchString(name) {
		s.name = name
	}
	s.empty = s.empty || !isJob && len([]rune(posting.NodeText(doc))) < fewestLettersOfAPage
	for _, f := range feedsOn(doc, final) {
		if !slices.Contains(s.feeds, f) {
			s.feeds = append(s.feeds, f)
		}
	}
	for _, c := range systemsOn(doc, final) {
		if !slices.Contains(s.systems, c) {
			s.systems = append(s.systems, c)
		}
	}
	s.keep(ctx, listing{way: ByPage, at: link})
}

// systemsOn returns the job systems that a page takes its jobs from.
func systemsOn(doc *html.Node, at *url.URL) []careers {
	var out []careers
	each(doc, func(n *html.Node) {
		for _, key := range []string{"href", "src", "data-src"} {
			if v := attribute(n, key); v != "" {
				if to, err := at.Parse(v); err == nil {
					if c := careersOf(to.String()); c != (careers{}) && !slices.Contains(out, c) {
						out = append(out, c)
					}
				}
			}
		}
	})
	return out
}

func (s *scout) collect(ctx context.Context) {
	for _, f := range s.feeds {
		s.keep(ctx, listing{way: ByFeed, at: f})
	}
	maps := s.rules.sitemaps
	if len(maps) == 0 {
		maps = []string{s.at.Scheme + "://" + s.at.Host + "/sitemap.xml"}
	}
	for _, m := range maps[:min(len(maps), samples)] {
		s.keep(ctx, listing{way: BySitemap, at: m})
	}
}

func (s *scout) keep(ctx context.Context, l listing) {
	all, err := s.listed(ctx, l.way, l.at, s.rules)
	if err != nil {
		return
	}
	for _, e := range all {
		if bare(e.link.Host) == bare(s.at.Host) {
			l.entries = append(l.entries, e)
		}
	}
	s.lists = append(s.lists, l)
}

// confirm takes the list with the most jobs, or the user's own page when that is a
// search on the site, and opens a few of the jobs.
func (s *scout) confirm(ctx context.Context, p pattern, isJob bool) (*Trial, error) {
	var best, titled listing
	forbidden := false
	for _, l := range s.lists {
		forbidden = forbidden || slices.ContainsFunc(l.entries, func(e entry) bool { return p.fits(e.link) && !s.rules.allows(e.link) })
		l.entries = jobsIn(l.entries, p, s.rules)
		own := !isJob && l.way == ByPage && s.at.RawQuery != "" && len(l.entries) > 0
		if own || len(l.entries) > len(best.entries) {
			if best = l; own {
				break
			}
		}
		if !isJob && l.way == ByPage && titled.entries == nil && p.saysWork(l.entries) {
			titled = l
		}
	}
	if len(best.entries) > mostOfASite && best.entries[0].day == "" && !p.saysWork(best.entries) {
		if titled.entries == nil {
			return nil, errOnlyNumbers
		}
		best = titled
	}
	if len(best.entries) == 0 {
		if forbidden {
			return nil, ErrKeepsAway
		}
		return nil, errNoList
	}
	t := &Trial{Jobs: len(best.entries), Site: Site{Link: s.at.Scheme + "://" + s.at.Host, Way: best.way, At: best.at, Jobs: string(p), JobData: true}}
	likely := spread(best.entries)
	empties := 0
	for _, e := range likely {
		job, how, err := s.jobPage(ctx, e.link)
		if errors.Is(err, errTurnsAway) {
			return nil, err
		}
		if err != nil {
			return nil, plainly(err)
		}
		switch {
		case how == empty:
			empties++
		case job.Status == posting.Open && job.Title != "" && isJobPage(job, how, false):
			s.finish(job)
			t.Read = append(t.Read, job)
			t.Site.JobData = t.Site.JobData && how == described
		}
	}
	switch {
	case empties == len(likely):
		return nil, errEmptyPages
	case len(t.Read) == 0 || len(t.Read) < len(likely)-1:
		return nil, ErrShowAJob
	}
	t.Site.Kind = kindOf(t.Read)
	t.Site.Name = cmp.Or(s.name, bare(s.at.Host))
	if t.Site.Kind == OneCompany {
		t.Site.Name = cmp.Or(t.Read[0].Company, s.name, nameIn(s.at.Hostname()))
	}
	return t, nil
}

// spread takes a few of the newest jobs, not in a row, because boards often list the
// jobs of one company together.
func spread(jobs []entry) []entry {
	most := 0
	for _, e := range jobs {
		most = max(most, min(detail(e.link), 3))
	}
	likely := slices.DeleteFunc(slices.Clone(jobs), func(e entry) bool { return detail(e.link) < most })
	if likely = likely[:min(len(likely), mostOfASite)]; len(likely) <= samples {
		return likely
	}
	var out []entry
	for i := range samples {
		out = append(out, likely[i*(len(likely)-1)/(samples-1)])
	}
	return out
}

// isJobPage is strict on a site whose jobs carry data, so that its other pages never
// pass for jobs.
func isJobPage(p *posting.Posting, how finding, needsData bool) bool {
	return how == described || !needsData && how.sure() && !careersTitle.MatchString(p.Title)
}

func nameIn(host string) string {
	site, err := publicsuffix.EffectiveTLDPlusOne(host)
	if err != nil {
		return host
	}
	name, _, _ := strings.Cut(site, ".")
	return title(name)
}

// kindOf guesses. The user has the last word.
func kindOf(jobs []*posting.Posting) Kind {
	companies := map[string]bool{}
	for _, p := range jobs {
		companies[posting.CompanyKey(p.Company)] = true
	}
	if len(companies) > 1 {
		return JobBoard
	}
	return OneCompany
}

// jobsIn returns each job once, the newest first when the list has dates.
func jobsIn(all []entry, p pattern, b robots) []entry {
	at := map[string]int{}
	var out []entry
	for _, e := range all {
		if !p.fits(e.link) || !b.allows(e.link) {
			continue
		}
		key := e.link.String()
		if i, seen := at[key]; seen {
			out[i].words = strings.TrimSpace(out[i].words + " " + e.words)
			continue
		}
		at[key] = len(out)
		out = append(out, e)
	}
	said := map[string]int{}
	for _, e := range out {
		said[e.words]++
	}
	for i, e := range out {
		if said[e.words] > mostAlike {
			out[i].words = ""
		}
	}
	slices.SortStableFunc(out, func(a, b entry) int { return strings.Compare(b.day, a.day) })
	return out
}

func (r *Reader) jobPage(ctx context.Context, link *url.URL) (*posting.Posting, finding, error) {
	p := &posting.Posting{URL: link.String(), Status: posting.Unknown}
	pg, err := r.get(ctx, p.URL, "text/html, application/xhtml+xml")
	if err != nil {
		return nil, general, err
	}
	if pg.asksForPerson || pg.status == http.StatusForbidden || pg.status == http.StatusUnauthorized || pg.status == http.StatusTooManyRequests {
		return nil, general, errTurnsAway
	}
	how, next := r.readPage(p, link, pg)
	if next.link != "" {
		how = maybeNoJob
	}
	return p, how, nil
}

func (r *Reader) searchSite(ctx context.Context, w wish.Wish, s Site, known []string) Haul {
	var h Haul
	if s.Way == BySystem {
		if c := careersOf(s.At); c != (careers{}) {
			return r.searchCompanies(ctx, w, []careers{c})
		}
		h.Problem = "I don't know its job system"
		return h
	}
	home, err := url.Parse(s.At)
	if err != nil || !mayOpen(s.At) {
		h.Problem = "its address in sources.yaml isn't a link"
		return h
	}
	rules, err := r.robotsOf(ctx, home)
	if err != nil {
		h.Problem = err.Error()
		return h
	}
	all, err := r.listed(ctx, s.Way, s.At, rules)
	if err != nil {
		h.stop(ctx, err)
		return h
	}
	site := cleanURL(s.Link)
	all = slices.DeleteFunc(all, func(e entry) bool {
		return site == nil || bare(e.link.Host) != bare(site.Host) || slices.Contains(known, e.link.String())
	})
	links := worthReading(jobsIn(all, pattern(s.Jobs), rules), w, pattern(s.Jobs))
	most, once := mostOfASite, gentlyAtOnce
	if rules.delay > 0 {
		most, once = min(most, int(siteTime/rules.delay)), 1
	}
	h.Unread = max(0, len(links)-most)
	failed := 0
	var turnedAway atomic.Bool
	pages := links[:len(links)-h.Unread]
	for _, p := range inParallel(pages, once, func(e entry) *posting.Posting {
		if turnedAway.Load() || !wait(ctx, max(rules.delay, r.pause)) {
			return nil
		}
		p, err := r.jobOf(ctx, s, e)
		if errors.Is(err, errTurnsAway) {
			turnedAway.Store(true)
		}
		return p
	}) {
		if p == nil {
			failed++
			continue
		}
		h.add(r, w, p)
	}
	switch {
	case turnedAway.Load() && failed == len(pages):
		h.Problem = errTurnsAway.Error()
	case turnedAway.Load():
		h.Problem = fmt.Sprintf("it let me read only %d of %d job pages", len(pages)-failed, len(pages))
	case failed > 0 && !errors.Is(ctx.Err(), context.Canceled):
		h.Problem = fmt.Sprintf("%d of %d job pages didn't load", failed, len(pages))
	}
	return h
}

// worthReading puts the jobs first whose address or link text names what the user looks
// for. An address that is only a number tells nothing, so it's worth a look.
func worthReading(all []entry, w wish.Wish, p pattern) []entry {
	var first, later []entry
	for _, e := range all {
		words := p.wordsOf(e)
		switch order := w.Order(words); {
		case order == wish.First:
			first = append(first, e)
		case order == wish.Later || !realWords.MatchString(words):
			later = append(later, e)
		}
	}
	return append(first, later...)
}

// jobOf returns a job without a text when the page isn't one.
func (p pattern) wordsOf(e entry) string { return e.words + " " + p.words(e.link) }

// saysWork tells whether a list shows what most of its jobs are about.
func (p pattern) saysWork(all []entry) bool {
	named := 0
	for _, e := range all {
		if realWords.MatchString(p.wordsOf(e)) {
			named++
		}
	}
	return 2*named > len(all)
}

func (r *Reader) jobOf(ctx context.Context, s Site, e entry) (*posting.Posting, error) {
	p, how, err := r.jobPage(ctx, e.link)
	if err != nil {
		return nil, err
	}
	if !isJobPage(p, how, s.JobData) {
		p.Text = ""
		return p, nil
	}
	p.Source = s.Name
	p.PostedOn = cmp.Or(p.PostedOn, e.day)
	if s.Kind == OneCompany {
		p.Company = cmp.Or(p.Company, s.Name)
		return p, nil
	}
	if p.Status == posting.Open {
		p.StatusProof, p.SeenOn = s.Name+" lists it as open today", ""
	}
	return p, nil
}
