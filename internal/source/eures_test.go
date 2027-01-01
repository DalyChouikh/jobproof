package source

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DalyChouikh/jobproof/internal/posting"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/source/sourcetest"
	"github.com/DalyChouikh/jobproof/internal/wish"
)

const euresAd = "AufgabenbeschreibungYou build data tools for our plants.Your profile- You study computer science"

// euresID1 is written the way EURES does it: number, agency.
func euresID1(handle string) string { return base64.RawURLEncoding.EncodeToString([]byte(handle)) }

func euresListed(handle, title, company string, more string) string {
	return fmt.Sprintf(`{"id":%q,"title":%q,"description":%q,"creationDate":1798300000000,"employer":{"name":%q},"locationMap":{"DE":["DE212"]}%s}`, euresID1(handle), title, long, company, more)
}

func euresSite(t *testing.T, answers ...string) (*Reader, *[]euresQuestion) {
	t.Helper()
	var asked []euresQuestion
	r := New("test")
	r.longPause = 0
	r.Now = func() time.Time { return now }
	r.Client.Transport = sourcetest.Sites{euresHost: http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if q.Method != http.MethodPost || q.Header.Get("Content-Type") != "application/json" {
			t.Errorf("%s with %q", q.Method, q.Header.Get("Content-Type"))
		}
		body, _ := io.ReadAll(q.Body)
		var one euresQuestion
		if err := json.Unmarshal(body, &one); err != nil {
			t.Errorf("%s: %v", body, err)
		}
		asked = append(asked, one)
		if len(asked) > len(answers) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		io.WriteString(w, answers[len(asked)-1])
	})}
	return r, &asked
}

func TestEuresSearch(t *testing.T) {
	r, asked := euresSite(t,
		`{"numberRecords":4,"jvs":[`+strings.Join([]string{
			euresListed("10001-1-S 1", "Praktikum Softwareentwicklung (m/w/d) (Informatiker/in)", "Acme GmbH", `,"positionOfferingCode":"internship"`),
			euresListed("10001-2-S 1", "Master Thesis: Search App (d/f/m) (Backend Developer (Hochschule))", "Contoso", `,"positionOfferingCode":"internship"`),
			euresListed("10001-3-S 1", "Praktikum Verkauf (Verkäufer/in)", "Acme GmbH", `,"positionOfferingCode":"internship"`),
			euresListed("20002 43", "Backend Engineer (Java)", "Fabrikam", ""),
		}, ",")+`]}`,
		`{"numberRecords":2,"jvs":[`+euresListed("10001-1-S 1", "Praktikum Softwareentwicklung (m/w/d) (Informatiker/in)", "Acme GmbH", "")+","+euresListed("20003 43", "Softwareentwicklung Praktikum (Java)", "siehe Beschreibung", "")+`]}`)
	h := search(t, r, "EURES", wanted)
	if got := titles(h); got != "Praktikum Softwareentwicklung (m/w/d), Master Thesis: Search App (d/f/m), Softwareentwicklung Praktikum (Java)" || h.Problem != "" {
		t.Fatalf("%s %q", got, h.Problem)
	}
	p := h.Jobs[0]
	if p.URL != "https://europa.eu/eures/portal/jv-se/jv-details/"+euresID1("10001-1-S 1")+"?lang=en" || p.Company != "Acme GmbH" || p.Employment != "Internship" || p.Location != "Germany" || p.PostedOn != "2026-12-26" || p.Status != posting.Open {
		t.Errorf("%+v", p)
	}
	if c := h.Jobs[2].Company; c != "" {
		t.Errorf("a company called %q", c)
	}
	if clean, _ := Clean(p.URL); clean != p.URL || KnownAs(p.URL) != "EURES" {
		t.Errorf("%s, %q", clean, KnownAs(p.URL))
	}
	for _, q := range *asked {
		if q.ResultsPerPage != 50 || !slices.Equal(q.LocationCodes, []string{"de"}) || !slices.Equal(q.OccupationUris, []string{itWork}) {
			t.Errorf("asked %+v", q)
		}
	}
}

func TestEuresQuestions(t *testing.T) {
	many := func() string { return `{"numberRecords":900,"jvs":[]}` }
	for name, tt := range map[string]struct {
		looking string
		places  []string
		want    string
		areas   []string
	}{
		"internship":           {profile.Internship, []string{"AT", "GR"}, "at+el internship 1, at+el words 1, at+el internship 2, at+el words 2, at+el internship 3", nil},
		"first job":            {profile.FirstJob, []string{"AT", "DE"}, "at words 1, de words 1, at 1, de 1, at words 2", nil},
		"job":                  {profile.Job, []string{"AT", "DE"}, "at 1, de 1, at 2, de 2, at 3", nil},
		"freelance everywhere": {profile.Freelance, []string{"anywhere"}, "selfemployed 1, selfemployed 2, selfemployed 3, selfemployed 4, selfemployed 5", nil},
		"an own kind, too":     {profile.Internship, []string{"AT"}, "at internship words in any job 1, at internship 1, at words 1, at internship words in any job 2, at internship 2", []string{"backend", "Robotics"}},
		"only an own kind":     {profile.Job, []string{"AT"}, "at words in any job 1, at words in any job 2, at words in any job 3, at words in any job 4, at words in any job 5", []string{"Robotics"}},
	} {
		r, asked := euresSite(t, many(), many(), many(), many(), many())
		search(t, r, "EURES", wish.Wish{Looking: tt.looking, Places: tt.places, Areas: tt.areas})
		var got []string
		for _, q := range *asked {
			parts := []string{strings.Join(q.LocationCodes, "+")}
			parts = append(parts, q.PositionOfferingCode...)
			if len(q.Keywords) > 0 {
				parts = append(parts, "words")
			}
			if len(q.OccupationUris) == 0 {
				parts = append(parts, "in any job")
			}
			got = append(got, strings.TrimSpace(strings.Join(append(parts, fmt.Sprint(q.Page)), " ")))
		}
		if s := strings.Join(got, ", "); s != tt.want {
			t.Errorf("%s: %s", name, s)
		}
	}
}

func TestEuresKeepsWhatItFoundBeforeAFault(t *testing.T) {
	r, _ := euresSite(t, `{"numberRecords":1,"jvs":[`+euresListed("20002 43", "Backend Praktikum", "Fabrikam", "")+`]}`)
	if h := search(t, r, "EURES", wanted); titles(h) != "Backend Praktikum" || !strings.Contains(h.Problem, "error (400)") {
		t.Errorf("%s %q", titles(h), h.Problem)
	}
}

func TestEuresIsAskedSlowly(t *testing.T) {
	r, asked := euresSite(t, `{"numberRecords":1,"jvs":[]}`)
	r.longPause = New("test").longPause
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	r.searchEures(ctx, wanted)
	if len(*asked) != 1 {
		t.Errorf("%d questions at once", len(*asked))
	}
}

func TestEuresJobByItsLink(t *testing.T) {
	id := euresID1("10001-1-S 1")
	r, _ := lists(map[string]map[string]answer{euresHost: {
		"/eures/api/jv-searchengine/public/jv/id/" + id: says(`{"creationDate":1798300000000,"preferredLanguage":"de","jvProfiles":{"de":{"title":"Backend Praktikum (m/w/d) (Informatiker/in)","description":"` + euresAd + `","positionOfferingCode":"internship","employer":{"name":"Acme GmbH"},
			"offeredRemunerationPackage":{"salaries":[{"minimumSalary":1500.0,"maximumSalary":null,"currencyCode":"EUR","payingIntervalCode":"month"}]},
			"locations":[{"countryCode":"de","cityName":"Bremen"},{"countryCode":"de","cityName":"Bremen"},{"countryCode":"at","cityName":null}]}}}`),
	}})
	link := "https://europa.eu/eures/portal/jv-se/jv-details/"
	p, err := r.Read(context.Background(), link+id+"?jvDisplayLanguage=de&lang=fr")
	if err != nil || p.URL != link+id+"?lang=en" || p.Source != "EURES" || p.Title != "Backend Praktikum (m/w/d)" || p.Company != "Acme GmbH" || p.Location != "Bremen, Germany; Austria" || strings.Join(p.Countries, " ") != "DE AT" || p.Status != posting.Open || p.PostedOn != "2026-12-26" {
		t.Fatalf("%+v %v", p, err)
	}
	if len(p.Pay) != 1 || p.Pay[0].Min != 1500 {
		t.Errorf("pay %+v", p.Pay)
	}
	if p, err := r.Read(context.Background(), link+euresID1("10001-9-S 1")); err != nil || p.Status != posting.Closed {
		t.Errorf("a job that is gone: %+v %v", p, err)
	}
}
