package cli

import (
	"net/http"
	"strings"
	"testing"

	"github.com/DalyChouikh/jobproof/internal/source/sourcetest"
)

func TestSources(t *testing.T) {
	r := start(t)
	r.setup()
	pages := http.NewServeMux()
	pages.Handle("/jobs", sourcetest.Page(`<a href="/jobs/backend-intern-1">Backend Intern</a><a href="/jobs/backend-intern-2">Backend Intern</a>`))
	pages.Handle("/jobs/backend-intern-1", sourcetest.Page(strings.ReplaceAll(page, "Acme", "Fabrikam")))
	pages.Handle("/jobs/backend-intern-2", sourcetest.Page(strings.ReplaceAll(page, "Acme", "Contoso")))
	r.app.Reader.Client.Transport.(sourcetest.Sites)["jobs.example.com"] = pages
	link := "https://jobs.example.com/jobs/backend-intern-1"

	found := r.data("", "check", link)["new_source"].(map[string]any)
	if found["site"] != "jobs.example.com" || found["try"] != `jobproof sources add "`+link+`" --json` {
		t.Errorf("%v", found)
	}
	if again := r.data("", "check", link); again["new_source"] != nil {
		t.Errorf("suggested twice: %v", again["new_source"])
	}
	tried := r.data("", "sources", "add", link)
	if tried["saved"] != false || tried["looks_like"] != "board" || tried["jobs"] != 2.0 || tried["caution"] == "" || len(tried["read"].([]any)) != 2 {
		t.Errorf("%v", tried)
	}
	if out := r.do("", 0, "sources", "add", link); !strings.Contains(out, "2 jobs") || !strings.Contains(out, "Backend Intern · Contoso · Berlin") || !strings.Contains(out, "terms of use") || !strings.Contains(out, "--as board") {
		t.Error(out)
	}
	if out := r.do("", 0, "sources"); strings.Contains(out, "jobs.example.com") || !strings.Contains(out, "[✓] Himalayas") {
		t.Error(out)
	}
	if saved := r.data("", "sources", "add", link, "--as", "board"); saved["saved"] != true || saved["name"] != "jobs.example.com" {
		t.Errorf("%v", saved)
	}
	sites := r.data("", "find")["sites"].([]any)
	if first := sites[0].(map[string]any); first["name"] != "jobs.example.com" || first["jobs"] != 1.0 {
		t.Errorf("%v", sites)
	}
	list := r.data("", "sources", "off", "germany", "dev", "jobs")["sources"].([]any)
	if first := list[0].(map[string]any); first["yours"] != true || first["on"] != true || first["about"] != "a job board you added" {
		t.Errorf("%v", first)
	}
	if out := r.do("", 0, "sources", "on", "Germany Dev Jobs"); !strings.Contains(out, "[✓] Germany Dev Jobs") {
		t.Error(out)
	}
	if out := r.do("", 0, "sources", "remove", "jobs.example.com"); strings.Contains(out, "jobs.example.com") {
		t.Error(out)
	}
	if m := r.data("", "sources", "never", "https://jobs.example.com"); m["never_ask"].([]any)[0] != "jobs.example.com" {
		t.Errorf("%v", m)
	}
	if out := r.do("", 0, "check", "https://acme.example.com/jobs/1"); !strings.Contains(out, "I don't look for jobs on acme.example.com yet") {
		t.Error(out)
	}
	if out := r.do("", 1, "sources", "add", "https://empty.example.com/jobs/1"); !strings.Contains(out, "without a browser") {
		t.Error(out)
	}
	if out := r.do("", 1, "sources", "remove", "Himalayas"); !strings.Contains(out, "switch it off") {
		t.Error(out)
	}
	r.do("", 2, "sources", "add")
	r.do("", 2, "sources", "forget", "Himalayas")
	r.do("", 2, "sources", "add", link, "--as", "both")
}
