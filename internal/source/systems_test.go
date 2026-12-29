package source

import (
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/DalyChouikh/jobproof/internal/posting"
	"github.com/DalyChouikh/jobproof/internal/source/sourcetest"
)

// at serves pages by their whole address without "https://".
func at(pages map[string]answer) *Reader {
	r, sites := New("test"), sourcetest.Sites{}
	r.Now = func() time.Time { return now }
	for address := range pages {
		host, _, _ := strings.Cut(address, "/")
		sites[host] = http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
			if show, ok := pages[host+q.URL.RequestURI()]; ok {
				show(w, q)
				return
			}
			w.WriteHeader(http.StatusNotFound)
		})
	}
	r.Client.Transport = sites
	return r
}

func bambooAnswer(change ...string) answer {
	return says(strings.NewReplacer(change...).Replace(`{"meta":{},"result":{"jobOpening":{"jobOpeningName":"Firmware Intern","jobOpeningStatus":"Open","employmentStatusLabel":"Internship",
		"location":{"city":"Barcelona","state":null,"postalCode":"08001","addressCountry":"Spain"},"atsLocation":{"country":null,"countryId":null,"state":null,"city":null},
		"description":"<p>` + long + `</p>","compensation":null,"datePosted":"2026-10-27","locationType":"0"}}}`))
}

func TestBambooHR(t *testing.T) {
	r := at(map[string]answer{
		"acme-labs.bamboohr.com/careers/1/detail": bambooAnswer(),
		"acme-labs.bamboohr.com/careers/2/detail": bambooAnswer(`"city":"Barcelona"`, `"city":null`, `"addressCountry":"Spain"`, `"addressCountry":null`, `"country":null`, `"country":"Germany"`,
			`"locationType":"0"`, `"locationType":"1"`, `"compensation":null`, `"compensation":"1,300 EUR a month"`),
		"acme-labs.bamboohr.com/careers/3/detail": bambooAnswer(`"Open"`, `"On Hold"`),
		"acme-labs.bamboohr.com/careers/4/detail": says(`{"new":"shape"}`),
		"acme-labs.bamboohr.com/careers/4":        says(jobPage("Intern on the page")),
		"acme-labs.bamboohr.com/careers":          says(jobPage("Our openings")),
	})
	p := read(t, r, "https://acme-labs.bamboohr.com/careers/1?utm_source=board&utm_medium=x")
	if p.Status != posting.Open || p.Title != "Firmware Intern" || p.Company != "Acme Labs" || p.Location != "Barcelona, Spain" || p.PostedOn != "2026-10-27" ||
		p.Workplace != posting.OnSite || p.Remote || p.Employment != "Internship" || !strings.Contains(p.Text, "You build and test") {
		t.Errorf("%+v", p)
	}
	if old := read(t, r, "https://acme-labs.bamboohr.com/jobs/view.php?id=1"); old.Title != p.Title {
		t.Errorf("the older link: %+v", old)
	}
	if p = read(t, r, "https://acme-labs.bamboohr.com/careers/2"); p.Location != "Germany" || !p.Remote || !strings.Contains(p.Text, "Compensation: 1,300 EUR a month") {
		t.Errorf("remote: %+v", p)
	}
	if p = read(t, r, "https://acme-labs.bamboohr.com/careers/3"); p.Status != posting.Unknown || !strings.Contains(p.StatusProof, "On Hold") || p.Text == "" {
		t.Errorf("on hold: %+v", p)
	}
	if p = read(t, r, "https://acme-labs.bamboohr.com/careers/4"); p.Status != posting.Open || p.Title != "Intern on the page" {
		t.Errorf("the page is read when the answer changes its shape: %+v", p)
	}
	if p = read(t, r, "https://acme-labs.bamboohr.com/careers/5"); p.Status != posting.Closed {
		t.Errorf("gone: %+v", p)
	}
	if _, err := r.Read(t.Context(), "https://acme-labs.bamboohr.com/careers"); err != ErrGeneralPage {
		t.Errorf("the list: %v", err)
	}
}

func TestWorkable(t *testing.T) {
	job := `{"title":"Backend Intern","remote":false,"location":{"city":"Lyon","country":"France","region":"Rhône"},
		"locations":[{"city":"Lyon","country":"France","region":"Rhône","hidden":false},{"city":"Porto","country":"Portugal","region":"Porto","hidden":false},{"city":"Oslo","country":"Norway","region":"","hidden":true}],
		"state":"published","published":"2026-12-10T00:00:00.000Z","workplace":"on_site","description":"<p>` + long + `</p>","requirements":"<ul><li>Go</li></ul>","benefits":"<p>Lunch</p>"}`
	r := at(map[string]answer{
		"apply.workable.com/j/AAA111": func(w http.ResponseWriter, q *http.Request) {
			http.Redirect(w, q, "/acme-labs/j/AAA111", http.StatusMovedPermanently)
		},
		"apply.workable.com/acme-labs/j/AAA111":                    says(shell),
		"apply.workable.com/api/v2/accounts/acme-labs/jobs/AAA111": says(job),
		"apply.workable.com/api/v2/accounts/acme-labs/jobs/BBB222": says(strings.Replace(job, `"published","published"`, `"archived","published"`, 1)),
		"apply.workable.com/api/v1/accounts/acme-labs":             says(`{"name":"ACME Laboratories"}`),
		"apply.workable.com/api/v2/accounts/nameless/jobs/CCC333":  says(job),
	})
	p := read(t, r, "https://apply.workable.com/j/AAA111")
	if p.URL != "https://apply.workable.com/acme-labs/j/AAA111" || p.Status != posting.Open || p.Company != "ACME Laboratories" || p.Workplace != posting.OnSite ||
		p.Location != "Lyon, Rhône, France; Porto, Portugal" || !reflect.DeepEqual(p.Countries, []string{"FR", "PT"}) || p.PostedOn != "2026-12-10" {
		t.Errorf("%+v", p)
	}
	for _, part := range []string{"You build and test", "Go", "Lunch"} {
		if !strings.Contains(p.Text, part) {
			t.Errorf("the text lacks %q", part)
		}
	}
	if p = read(t, r, "https://apply.workable.com/acme-labs/j/BBB222/apply"); p.Status != posting.Unknown || !strings.Contains(p.StatusProof, "archived") {
		t.Errorf("archived: %+v", p)
	}
	if p = read(t, r, "https://apply.workable.com/nameless/j/CCC333"); p.Status != posting.Open || p.Company != "Nameless" {
		t.Errorf("without the company's name: %+v", p)
	}
	if p = read(t, r, "https://apply.workable.com/acme-labs/j/DDD444"); p.Status != posting.Closed {
		t.Errorf("gone: %+v", p)
	}
}

func TestJobDataInsideThePage(t *testing.T) {
	r := company(t, map[string]answer{"/open/1": says(`<title>Data Intern</title><main itemscope itemtype="http://schema.org/JobPosting"><h1 itemprop="title"><b>Data Intern</b></h1>
		<ul><li itemprop="jobLocation" itemscope itemtype="http://schema.org/Place"><span itemprop="address" itemscope><meta itemprop="addressCountry" content="DK"><meta itemprop="addressLocality" content="Aarhus"></span></li>
		<li itemprop="employmentType">Part-time</li></ul><div itemprop="hiringOrganization" itemscope><meta itemprop="name" content="Acme Denmark"></div>
		<time itemprop="datePosted" datetime="2026-12-18T14:47:46.107Z">last week</time><div itemprop="description"><section itemprop="responsibilities"><p>` + long + `</p></section></div></main>`)})
	p := read(t, r, "https://acme.example.com/open/1")
	if p.Status != posting.Open || p.Title != "Data Intern" || p.Company != "Acme Denmark" || p.Location != "Aarhus, Denmark" || p.Employment != "Part-time" ||
		p.PostedOn != "2026-12-18" || !strings.Contains(p.Text, "You build and test") {
		t.Errorf("%+v", p)
	}
}

func TestAHumanCheckIsRespected(t *testing.T) {
	r := company(t, map[string]answer{"/open/1": func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Cf-Mitigated", "challenge")
		w.WriteHeader(http.StatusTooManyRequests)
	}})
	r.Browser = shown{"/open/1": {content: jobPage("Not asked")}}
	if p := read(t, r, "https://acme.example.com/open/1"); p.Status != posting.Unknown || !strings.Contains(p.StatusProof, "human check") || p.Text != "" {
		t.Errorf("%+v", p)
	}
}

func TestAGeneralNameIsNoCompany(t *testing.T) {
	for name, want := range map[string]string{"External Site": "", "Careers": "", "Job Portal": "", "Acme": "Acme", "Jobs by Acme": "Jobs by Acme", "The Site Company": "The Site Company"} {
		r := company(t, map[string]answer{"/open/1": says(strings.Replace(jobPage("Intern"), "<head>", `<head><meta property="og:site_name" content="`+name+`">`, 1))})
		if p := read(t, r, "https://acme.example.com/open/1"); p.Company != want {
			t.Errorf("%q: company %q, want %q", name, p.Company, want)
		}
	}
}

func TestPlaceIn(t *testing.T) {
	for _, tt := range []struct{ text, want string }{
		{"Intern\nParis, France\nTrending", "Paris, France"},
		{"Menu\nIntern\nEngineering\nFull-time\nGdańsk, Poland", "Gdańsk, Poland"},
		{"Intern\n- Location: Gdańsk\nDeadline: 24/01/2027", "Gdańsk"},
		{"Intern\nStandort\nMünchen", "München"},
		{"Intern\n📍 Lieu de travail : Lyon 7e", "Lyon 7e"},
		{"Intern\nEngineering📍Amsterdam", "Amsterdam"},
		{"Intern\nLocation: Remote", "Remote"},
		{"Intern\nSan Francisco, CA", ""},
		{"Intern\nLocation: near the station", ""},
		{"Intern\nWe have customers in Paris, France", ""},
		{"Intern\nCustomers in Paris, France", ""},
		{"Intern\nFrankfurt am Main, Hessen, Germany", "Frankfurt am Main, Hessen, Germany"},
		{"Intern\nÎle-de-France, France", "Île-de-France, France"},
		{"Intern\nAbout us\nOur story\nOur team\nBerlin, Germany", ""},
		{"Our customers\nParis, France\nBerlin, Germany", ""},
		{"Intern\nLocation: " + strings.Repeat("Berlin or Munich or ", 6), ""},
	} {
		t.Run(fmt.Sprintf("%.40q", tt.text), func(t *testing.T) {
			if got := placeIn(tt.text, "Intern"); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
