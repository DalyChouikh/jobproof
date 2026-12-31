package cli

import (
	"net/http"
	"strings"
	"testing"

	"github.com/DalyChouikh/jobproof/internal/source/sourcetest"
)

func TestFind(t *testing.T) {
	r := start(t)
	if out := r.do("", 1, "find"); !strings.Contains(out, "jobproof setup") {
		t.Errorf("without a profile: %s", out)
	}
	r.setup()
	sites := r.app.Reader.Client.Transport.(sourcetest.Sites)
	intern := func(company, more string) string {
		return `{"title":"Backend Intern","companyName":"` + company + `","employmentType":"Intern","description":"<p>You write services in Go with Docker. Good English skills. ` + more + `</p>","pubDate":1798300000,"applicationLink":"https://himalayas.app/companies/` + company + `/jobs/backend-intern?utm_source=api"}`
	}
	sites["himalayas.app"] = http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if q.URL.Query().Get("page") != "1" {
			_, _ = w.Write([]byte(`{"jobs":[]}`))
			return
		}
		_, _ = w.Write([]byte(`{"jobs":[` + intern("acme", "") + "," + intern("contoso", "Fluent German is a must.") + "," + intern("fabrikam", "Duration: 12 months.") + `]}`))
	})
	out := r.do("", 0, "find", "--max", "2")
	for _, want := range []string{"Looking for: Internships", "Can apply", "Backend Intern · acme · ", "https://himalayas.app/companies/acme/jobs/backend-intern?utm_source=api", "Ask first", "1 more: jobproof find --max 3", "Jobicy: I can't find this site"} {
		if !strings.Contains(out, want) {
			t.Errorf("%q is missing:\n%s", want, out)
		}
	}
	m := r.data("", "find", "--verdict", "ask_first")
	jobs := m["jobs"].([]any)
	if len(jobs) != 1 || m["more"] != 0.0 || m["count"].(map[string]any)["can_apply"] != 1.0 {
		t.Fatalf("%v", m)
	}
	job := jobs[0].(map[string]any)
	point := job["open_points"].([]any)[0].(map[string]any)
	if job["verdict"] != "ask_first" || job["source"] != "Himalayas" || point["quote"] != "Fluent German is a must." {
		t.Errorf("%v", job)
	}
	if newest := r.data("", "find", "--order", "newest"); newest["order"] != "newest" || m["order"] != "best" {
		t.Errorf("sorted by %v and %v", newest["order"], m["order"])
	}
	r.do("", 2, "find", "--order", "loudest")
	r.do("", 2, "list", "--order", "loudest")
	r.do("", 2, "find", "--verdict", "maybe")
	r.do("", 2, "find", "backend")
}
