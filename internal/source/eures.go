package source

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/DalyChouikh/jobproof/internal/pay"
	"github.com/DalyChouikh/jobproof/internal/place"
	"github.com/DalyChouikh/jobproof/internal/posting"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/wish"
)

const (
	euresHost      = "europa.eu"
	euresFeed      = "https://" + euresHost + "/eures/api/jv-searchengine/public"
	euresPages     = "/eures/portal/jv-se/jv-details/"
	euresLook      = "?lang=en"
	euresPause     = 10 * time.Second // its robots.txt asks for it
	euresQuestions = 5
	euresPerPage   = 50 // the site refuses to give more
	euresNewest    = "MOST_RECENT"
	inTitle        = "TITLE"
	germanAgency   = "-S 1"                                // how the ids of its jobs end
	itWork         = "http://data.europa.eu/esco/isco/C25" // the official class of software, data and network jobs
)

// The site looks for words that are nearly the same, so "junior" finds "senior" too and
// the wish has the last word.
var euresTitles = map[string]string{
	profile.Internship: "internship praktikum praktikant praktikantin pflichtpraktikum werkstudent abschlussarbeit masterarbeit stagiaire stage prácticas becario tirocinio",
	profile.FirstJob:   "junior trainee graduate absolvent berufseinsteiger débutant",
}

var euresOffers = map[string]string{profile.Internship: "internship", profile.Freelance: "selfemployed"}

var euresKinds = map[string]string{"internship": "Internship", "apprenticeship": "Apprenticeship", "selfemployed": "Freelance", "temporary": "Temporary"}

var euresCountries = strings.Fields("AT BE BG CH CY CZ DE DK EE ES FI FR GR HR HU IE IS IT LI LT LU LV MT NL NO PL PT RO SE SI SK")

type euresQuestion struct {
	ResultsPerPage       int          `json:"resultsPerPage"`
	Page                 int          `json:"page"`
	SortSearch           string       `json:"sortSearch"`
	Keywords             []euresWords `json:"keywords"`
	OccupationUris       []string     `json:"occupationUris"`
	PositionOfferingCode []string     `json:"positionOfferingCodes"`
	LocationCodes        []string     `json:"locationCodes"`
	SessionID            string       `json:"sessionId"`
}

type euresWords struct {
	Keyword            string `json:"keyword"`
	SpecificSearchCode string `json:"specificSearchCode"`
}

type euresJob struct {
	ID, Title, Description     string
	CreationDate               int64 // in milliseconds
	PositionOfferingCode       string
	Employer                   struct{ Name string }
	LocationMap                map[string][]string
	Locations                  []euresPlace
	OfferedRemunerationPackage struct {
		Salaries []struct {
			MinimumSalary, MaximumSalary     float64
			CurrencyCode, PayingIntervalCode string
		}
	}
}

type euresPlace struct{ CountryCode, CityName string }

func (r *Reader) searchEures(ctx context.Context, w wish.Wish) Haul {
	var h Haul
	questions := euresAsks(w)
	seen := map[string]bool{}
	for asked := 0; len(questions) > 0 && asked < euresQuestions; asked++ {
		if asked > 0 && !wait(ctx, r.longPause) {
			break
		}
		q := questions[0]
		questions = questions[1:]
		var pg struct {
			NumberRecords int
			Jvs           []euresJob
		}
		if err := r.postJSON(ctx, euresFeed+"/jv-search/search", q, &pg); err != nil {
			h.stop(ctx, err)
			return h
		}
		for _, j := range pg.Jvs {
			if j.ID == "" || seen[j.ID] {
				continue
			}
			seen[j.ID] = true
			p := &posting.Posting{URL: "https://" + euresHost + euresPages + j.ID + euresLook}
			fillEures(p, j)
			h.add(r, w, p) // with the occupation, because a title such as "Master thesis" doesn't name the work
			p.Title = withoutOccupation(j)
		}
		if q.Page*q.ResultsPerPage < pg.NumberRecords {
			q.Page++
			questions = append(questions, q)
		}
	}
	return h
}

func euresAsks(w wish.Wish) []euresQuestion {
	ask := func(countries []string) euresQuestion {
		return euresQuestion{ResultsPerPage: euresPerPage, Page: 1, SortSearch: euresNewest, Keywords: []euresWords{}, OccupationUris: []string{itWork}, PositionOfferingCode: []string{}, LocationCodes: countries, SessionID: "jobproof"}
	}
	titled := func(q euresQuestion) euresQuestion {
		q.Keywords = []euresWords{{euresTitles[w.Looking], inTitle}}
		return q
	}
	offered := func(q euresQuestion, kind string) euresQuestion {
		q.PositionOfferingCode = []string{kind}
		return q
	}
	all := euresPlaces(w)
	offer := euresOffers[w.Looking]
	var own []euresQuestion
	if areas := w.OwnAreas(); len(areas) > 0 {
		q := ask(all)
		q.Keywords, q.OccupationUris = []euresWords{{strings.Join(areas, " "), inTitle}}, []string{}
		if offer != "" {
			q = offered(q, offer)
		}
		own = append(own, q)
	}
	switch {
	case w.OnlyOwnAreas():
		return own
	case w.Looking == profile.Internship:
		return append(own, offered(ask(all), offer), titled(ask(all)))
	case offer != "":
		return append(own, offered(ask(all), offer))
	}
	apart := [][]string{all}
	if len(all) > 0 && len(all) <= euresQuestions {
		apart = slices.Collect(slices.Chunk(all, 1)) // or Germany would leave no room for the others
	}
	var first, later []euresQuestion
	for _, countries := range apart {
		if w.Looking == profile.FirstJob {
			first = append(first, titled(ask(countries)))
		}
		later = append(later, ask(countries))
	}
	return slices.Concat(own, first, later)
}

// euresPlaces is empty when every country will do.
func euresPlaces(w wish.Wish) []string {
	out := []string{}
	for _, c := range euresCountries {
		if w.Place([]string{c}, false) {
			out = append(out, strings.ToLower(strings.Replace(c, "GR", "EL", 1)))
		}
	}
	if len(out) == len(euresCountries) {
		return []string{}
	}
	return out
}

func euresCountry(code string) string {
	return strings.Replace(strings.ToUpper(code), "EL", "GR", 1)
}

func euresID(u *url.URL) string {
	if bare(u.Host) != euresHost {
		return ""
	}
	id, ok := strings.CutPrefix(u.Path, euresPages)
	if !ok {
		return ""
	}
	return strings.Trim(id, "/")
}

func (r *Reader) eures(ctx context.Context, p *posting.Posting, id string) error {
	p.Source = "EURES"
	pg, err := r.get(ctx, euresFeed+"/jv/id/"+url.PathEscape(id)+"?requestLang=en", "application/json")
	if err != nil {
		return err
	}
	if gone(p, pg, "EURES") {
		return nil
	}
	var answer struct {
		CreationDate      int64
		PreferredLanguage string
		JvProfiles        map[string]euresJob
	}
	if err := json.Unmarshal(pg.body, &answer); err != nil || answer.JvProfiles[answer.PreferredLanguage].Title == "" {
		p.StatusProof = "the answer of EURES couldn't be read"
		return nil
	}
	j := answer.JvProfiles[answer.PreferredLanguage]
	j.ID, j.CreationDate = id, answer.CreationDate
	fillEures(p, j)
	p.Title = withoutOccupation(j)
	return nil
}

var noEmployer = regexp.MustCompile(`(?i)^(?:siehe beschreibung|non renseigné)$`)

func fillEures(p *posting.Posting, j euresJob) {
	p.Source, p.Title, p.Employment = "EURES", j.Title, euresKinds[j.PositionOfferingCode]
	if name := strings.TrimSpace(j.Employer.Name); !noEmployer.MatchString(name) {
		p.Company = name
	}
	p.Text, p.PostedOn = unglued(j.Description), day(j.CreationDate/1000)
	places := j.Locations
	if len(places) == 0 {
		for _, c := range slices.Sorted(maps.Keys(j.LocationMap)) {
			places = append(places, euresPlace{CountryCode: c})
		}
	}
	var where []string
	for _, l := range places {
		c := euresCountry(l.CountryCode)
		if !slices.Contains(euresCountries, c) {
			continue // "NS" is a job that doesn't say where it is
		}
		if !slices.Contains(p.Countries, c) {
			p.Countries = append(p.Countries, c)
		}
		if at := joined(l.CityName, place.Name(c)); !slices.Contains(where, at) {
			where = append(where, at)
		}
	}
	p.Location = strings.Join(where, "; ")
	for _, x := range j.OfferedRemunerationPackage.Salaries {
		p.Pay = append(p.Pay, pay.Field(x.MinimumSalary, x.MaximumSalary, x.CurrencyCode, x.PayingIntervalCode)...)
	}
	p.Status, p.StatusProof = posting.Open, "EURES lists it as open today"
}

// withoutOccupation is the employer's own title. The German agency writes the official
// occupation in brackets behind it.
func withoutOccupation(j euresJob) string {
	title := strings.TrimSpace(j.Title)
	handle, _ := base64.RawURLEncoding.DecodeString(j.ID)
	if !strings.HasSuffix(string(handle), germanAgency) || !strings.HasSuffix(title, ")") {
		return title
	}
	open := 0
	for i := len(title) - 1; i > 0; i-- {
		switch title[i] {
		case ')':
			open++
		case '(':
			open--
		}
		if open == 0 {
			return strings.TrimSpace(title[:i])
		}
	}
	return title
}

func (r *Reader) postJSON(ctx context.Context, link string, question, answer any) error {
	body, err := json.Marshal(question)
	if err != nil {
		return err
	}
	pg, err := r.once(ctx, http.MethodPost, link, "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	return cmp.Or(pg.refused(), unreadable(json.Unmarshal(pg.body, answer)))
}
