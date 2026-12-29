package search

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DalyChouikh/jobproof/internal/source"
	"github.com/DalyChouikh/jobproof/internal/source/sourcetest"
)

var example = source.Site{Name: "Example Jobs", Link: "https://www.example.com", Kind: source.JobBoard, Way: source.ByPage, At: "https://www.example.com/jobs", Jobs: "/jobs/*"}

func sources(t *testing.T, dir string) *Sources {
	t.Helper()
	s, err := LoadSources(dir)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func switched(s *Sources, on bool) string {
	var out []string
	for _, p := range s.Places() {
		if p.On == on {
			out = append(out, p.Name)
		}
	}
	return strings.Join(out, ", ")
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestSources(t *testing.T) {
	dir := t.TempDir()
	s := sources(t, dir)
	if got := s.Places(); len(got) != len(source.Known) || switched(s, false) != "" {
		t.Errorf("%+v", got)
	}
	add := func(x source.Site) string {
		t.Helper()
		name, err := s.Add(x)
		must(t, err)
		return name
	}
	add(example)
	add(example)
	other := example
	other.At += "?q=go"
	if got := add(other); got != "Example Jobs (example.com)" {
		t.Error(got)
	}
	other.At += "&place=berlin"
	if got := add(other); got != "Example Jobs (example.com, 2)" {
		t.Error(got)
	}
	clash := example
	clash.Name, clash.At, clash.Kind = "Jobicy", "https://www.example.com/more", source.OneCompany
	if got := add(clash); got != "Jobicy (example.com)" {
		t.Error(got)
	}
	must(t, s.Switch("jobicy", false))
	must(t, s.Switch("Jobicy", false))
	must(t, s.Switch("example jobs", false))
	must(t, s.Remove("Example Jobs (example.com, 2)"))
	s = sources(t, dir)
	if got := switched(s, false); got != "Example Jobs, Jobicy" {
		t.Error(got)
	}
	if len(s.Sites) != 3 || s.Sites[0] != example {
		t.Errorf("%+v", s.Sites)
	}
	must(t, s.Remove("Example Jobs"))
	must(t, s.Switch("Jobicy", true))
	if s = sources(t, dir); len(s.Off) != 0 || len(s.Sites) != 2 {
		t.Errorf("%+v", s)
	}
	if err := s.Remove("Himalayas"); err == nil || !strings.Contains(err.Error(), "switch it off") {
		t.Error(err)
	}
	if err := s.Switch("Elsewhere", false); err == nil || !strings.Contains(err.Error(), "Arbeitnow") {
		t.Error(err)
	}
}

func TestNewSite(t *testing.T) {
	s := sources(t, t.TempDir())
	_, err := s.Add(example)
	must(t, err)
	must(t, s.DontAsk("https://www.fabrikam.example/jobs/1"))
	must(t, s.DontAsk("tailspin.example"))
	for link, want := range map[string]string{
		"https://jobs.acme.example/jobs/1": "jobs.acme.example",
		"https://www.acme.example/jobs/1":  "acme.example",
		"https://example.com/jobs/1":       "",
		"https://fabrikam.example/jobs/2":  "",
		"https://www.tailspin.example/1":   "",
		"https://jobicy.com/jobs/1":        "",
		"https://jobs.lever.co/acme/1":     "",
		"https://www.linkedin.com/jobs/1":  "",
		"":                                 "",
	} {
		if got := s.NewSite(link); got != want {
			t.Errorf("%s: %q", link, got)
		}
	}
}

func TestSourcesFileOfAUser(t *testing.T) {
	dir := t.TempDir()
	write := func(text string) {
		must(t, os.WriteFile(filepath.Join(dir, sourcesFile), []byte(text), 0o600))
	}
	write("\ufeffsites:\r\n  - link: https://www.example.com\r\n    at: https://www.example.com/jobs\r\n    jobs: /jobs/*\r\noff: [himalayas]\r\n")
	if s := sources(t, dir); s.Sites[0].Name != "example.com" || s.On("Himalayas") {
		t.Errorf("%+v", s)
	}
	write("sites: {")
	if _, err := LoadSources(dir); err == nil || !strings.Contains(err.Error(), sourcesFile) {
		t.Error(err)
	}
}

func TestSearchFollowsTheSources(t *testing.T) {
	d := sitDown(t)
	d.lists["himalayas.app"] = himalayas(job("Acme", "Backend Intern", ""))
	d.reader.Client.Transport.(sourcetest.Sites)["www.example.com"] = sourcetest.Page(`<title>Backend Intern</title><script type="application/ld+json">{"@type":"JobPosting","title":"Backend Intern","jobLocationType":"TELECOMMUTE","description":"` + strings.Repeat(text, 5) + `"}</script><a href="/jobs/backend-intern">Backend Intern</a><h1>Backend Intern</h1><a>Apply now</a>`)
	company := example
	company.Name, company.Kind = "Contoso", source.OneCompany
	s := sources(t, d.dir)
	_, err := s.Add(company)
	must(t, err)
	r := d.search()
	if len(r.Jobs) != 2 || r.Reports[0].Name != "Contoso" || r.Reports[0].Jobs != 1 {
		t.Fatalf("%d jobs, %+v", len(r.Jobs), r.Reports)
	}
	must(t, s.Switch("Himalayas", false))
	if r = d.search(); len(r.Jobs) != 1 || r.Jobs[0].Posting.Company != "Contoso" {
		t.Errorf("%+v", r.Reports)
	}
	before := d.asked["himalayas.app"].Load()
	must(t, s.Switch("Himalayas", true))
	if r = d.search(); len(r.Jobs) != 2 || d.asked["himalayas.app"].Load() != before {
		t.Errorf("%+v, asked again", r.Reports)
	}
	for _, p := range s.Places() {
		must(t, s.Switch(p.Name, false))
	}
	if r = d.search(); len(r.Jobs)+len(r.Reports) != 0 {
		t.Errorf("%+v", r)
	}
}
