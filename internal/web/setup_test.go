package web

import (
	"bytes"
	"encoding/json/v2"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/DalyChouikh/jobproof/internal/application"
	"github.com/DalyChouikh/jobproof/internal/ask"
	"github.com/DalyChouikh/jobproof/internal/document"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/setup"
)

const resumeFile = "../document/testdata/latex.pdf"

func begin(t *testing.T) *session {
	t.Helper()
	env := newcomer(t, 0)
	v := start(t, env.Dir, func(e *Env) { *e = env })
	v.enter()
	return v
}

func (v *visitor) upload(name string, content []byte) (status int, body string) {
	v.t.Helper()
	return v.ask("file?name="+url.QueryEscape(name), nil, func(q *http.Request) {
		q.Body, q.ContentLength = io.NopCloser(bytes.NewReader(content)), int64(len(content))
	})
}

func resumeOf(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(resumeFile)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func (v *visitor) giveResume() (path string) {
	v.t.Helper()
	status, body := v.upload("CV.pdf", resumeOf(v.t))
	var at Path
	if err := json.Unmarshal([]byte(body), &at); err != nil || status != http.StatusOK {
		v.t.Fatal(status, body, err)
	}
	talk := get[Talk](v, "interview", None{})
	talk = get[Talk](v, "answer", Answer{talk.ID, []string{"give"}})
	talk = get[Talk](v, "answer", Answer{talk.ID, []string{at.Path}})
	if talk.Field != nil || !talk.Found {
		v.t.Fatalf("%+v", talk)
	}
	return at.Path
}

func (v *visitor) opens() setup.Opening { return get[Start](v, "start", None{}).Opens }

func namesOf(lines []FoundLine) []string {
	var out []string
	for _, l := range lines {
		out = append(out, l.Name)
	}
	return out
}

func TestSetupFromAFile(t *testing.T) {
	v := begin(t)
	if v.opens() != setup.OpenQuestions {
		t.Errorf("a newcomer sees %q", v.opens())
	}
	talk := get[Talk](v.visitor, "interview", None{})
	if talk.Greeting == "" || !talk.First || talk.At != 1 || talk.Of < 10 || len(talk.Field.Options) != 3 {
		t.Fatalf("%+v", talk)
	}
	talk = get[Talk](v.visitor, "answer", Answer{talk.ID, []string{"give"}})
	if talk.First || talk.Field.Input != ask.File {
		t.Fatalf("%+v", talk.Field)
	}
	talk = get[Talk](v.visitor, "answer", Answer{talk.ID, []string{filepath.Join(v.dir, "nothing.pdf")}})
	if talk.Problem == "" || talk.Field.Input != ask.File {
		t.Errorf("a file that isn't there: %+v", talk)
	}

	path := v.giveResume()
	if filepath.Dir(path) != filepath.Join(v.dir, "resumes") || v.opens() != setup.OpenQuestions {
		t.Errorf("%s, then %q", path, v.opens())
	}
	found := get[Findings](v.visitor, "findings", None{})
	if names := namesOf(found.Lines); !slices.Contains(names, "Skills") || !slices.Contains(names, "Languages") || found.Later == "" {
		t.Fatalf("%+v", found)
	}
	if options := optionsOf(found.Choice); options[0] != setup.SaveFound || !slices.Contains(options, setup.LetAIRead) {
		t.Errorf("%v", options)
	}
	if unread := get[[]string](v.visitor, "unread", None{}); len(unread) != 0 {
		t.Errorf("%v", unread)
	}

	skills := get[Talk](v.visitor, "change", ToldID{"skills"})
	if m := get[Matches](v.visitor, "matching", Typed{skills.ID, "kuber"}); !m.New || len(m.Options) != 1 || m.Options[0].Value != "Kubernetes" {
		t.Errorf("%+v", m)
	}
	if yes := get[Talk](v.visitor, "answer", Answer{skills.ID, []string{"Go", "Zig"}}); !strings.Contains(yes.Understood, "Zig") {
		t.Errorf("%+v", yes)
	}
	if said := get[Talk](v.visitor, "answer", Answer{skills.ID, []string{ask.Yes}}); said.Field != nil || said.Said == "" {
		t.Errorf("%+v", said)
	}
	if said := get[Said](v.visitor, "settle", Choice{setup.SaveFound}).Text; said == "" || v.opens() != setup.OpenQuestions {
		t.Errorf("%q, then %q", said, v.opens())
	}
	if p, err := profile.Load(v.dir); err != nil || !slices.Equal(p.Skills, []string{"Go", "Zig"}) || len(p.Languages) == 0 {
		t.Errorf("%+v %v", p, err)
	}
	if next := get[Talk](v.visitor, "interview", None{}); next.Field == nil || next.At != 2 {
		t.Errorf("%+v", next)
	}
}

func TestAnswerAgainWhenItIsNotUnderstood(t *testing.T) {
	v := visit(t)
	talk := get[Talk](v.visitor, "change", ToldID{"pay"})
	answer := func(values ...string) { talk = get[Talk](v.visitor, "answer", Answer{talk.ID, values}) }
	answer("month")
	answer("EUR")
	amount := talk.Field.Ask
	answer("a lot")
	if talk.Problem == "" || talk.Field.Ask != amount || talk.Field.Picked[0] != "a lot" {
		t.Errorf("%+v %+v", talk, talk.Field)
	}
	answer("1500")
	for talk.Problem == "" && talk.Understood == "" {
		answer(talk.Field.Options[0].Value)
	}
	if !strings.Contains(talk.Understood, "1500") && !strings.Contains(talk.Understood, "1,500") {
		t.Fatalf("%+v", talk)
	}
	answer(ask.Yes)
	told := get[Profile](v.visitor, "told", None{})
	if i := slices.IndexFunc(told.Told, func(x application.Told) bool { return x.ID == "pay" }); talk.Field != nil || !strings.Contains(told.Told[i].Answer, "month") || told.Folder != v.dir {
		t.Errorf("%+v %+v", talk, told)
	}
	v.refused("change", ToldID{"shoes"}, "shoes")
}

func TestFoundJobsFollowTheProfile(t *testing.T) {
	v := visit(t)
	v.wait(get[WorkID](v.visitor, "find", None{}).ID)
	fits := func() (out int) {
		for _, j := range get[*Found](v.visitor, "found", None{}).Jobs {
			if j.Verdict == "can_apply" {
				out++
			}
		}
		return out
	}
	before := fits()
	next, hangUp := v.listen("one")
	defer hangUp()
	next()
	talk := get[Talk](v.visitor, "change", ToldID{"languages"})
	for _, values := range [][]string{{"French"}, {"C1"}, {ask.Yes}} {
		talk = get[Talk](v.visitor, "answer", Answer{talk.ID, values})
	}
	if !next().Changed {
		t.Error("the page doesn't learn that the jobs have to be read again")
	}
	if after := fits(); after >= before {
		t.Errorf("%d jobs fit before, and %d after", before, after)
	}
}

func TestAnAIReadsTheResumesToo(t *testing.T) {
	v := begin(t)
	v.giveResume()
	talk := get[Talk](v.visitor, "askToRead", Window{"one"})
	for _, value := range []string{"stand-in", ask.Yes} {
		if talk.Field == nil || !slices.Contains(optionsOf(talk.Field), value) {
			t.Fatalf("%q isn't in %+v", value, talk.Field)
		}
		talk = get[Talk](v.visitor, "answer", Answer{talk.ID, []string{value}})
	}
	next, hangUp := v.listen("one")
	defer hangUp()
	works := next().Works
	if len(works) != 1 || works[0].Kind != ReadingResumes || works[0].Window != "one" {
		t.Fatalf("%+v", works)
	}
	if w := v.wait(works[0].ID); w.State != Done || !strings.Contains(w.Said, "Invented AI (Big 2) read it too") {
		t.Errorf("%+v", w)
	}
}

func TestTakesOnlyFilesItCanRead(t *testing.T) {
	v := begin(t)
	for name, x := range map[string]struct {
		content []byte
		status  int
		why     string
	}{
		"CV.exe":   {[]byte("MZ"), http.StatusUnprocessableEntity, "PDF"},
		"CV.pdf":   {[]byte("no PDF"), http.StatusUnprocessableEntity, "error"},
		"Film.pdf": {make([]byte, largestFile+1), http.StatusRequestEntityTooLarge, "20 MB"},
	} {
		if status, body := v.upload(name, x.content); status != x.status || !strings.Contains(body, x.why) {
			t.Errorf("%s: %d %s", name, status, body)
		}
	}
	if left, _ := os.ReadDir(filepath.Join(v.dir, "resumes")); len(left) != 0 {
		t.Errorf("it kept %v", left)
	}
	v.key = "guessed"
	if status, _ := v.upload("CV.pdf", resumeOf(t)); status != http.StatusUnauthorized {
		t.Errorf("a stranger gets %d", status)
	}
}

func TestChangesDontWaitForTheRules(t *testing.T) {
	s := server{env: invented(t, 0), work: newWorkshop(t.Context(), newLife(func() {}))}
	s.finds.mu.Lock() // the rules decide on the jobs
	defer s.finds.mu.Unlock()
	if _, err := s.turnPlace(t.Context(), PlaceTurn{PlaceName{"Arbeitnow"}, false}); err != nil {
		t.Fatal(err)
	}
}

func TestJobSites(t *testing.T) {
	v := visit(t)
	place := func(name string) *Place {
		all := get[[]Place](v.visitor, "places", None{})
		if i := slices.IndexFunc(all, func(p Place) bool { return p.Name == name }); i >= 0 {
			return &all[i]
		}
		return nil
	}
	const builtIn = "Arbeitnow"
	for _, on := range []bool{false, true} {
		if said := get[Said](v.visitor, "turnPlace", PlaceTurn{PlaceName{builtIn}, on}).Text; said == "" || place(builtIn).On != on {
			t.Errorf("%q, and it is %+v", said, place(builtIn))
		}
	}
	v.refused("dropPlace", PlaceName{builtIn}, "switch it off")
	v.refused("keepPlace", None{}, "taken back")

	w := v.wait(get[WorkID](v.visitor, "trySite", SiteVisit{Visit{Link{newJob}, "one"}, true}).ID)
	get[Said](v.visitor, "addSite", NewSite{w.ID, "board"})
	added := place(newHost)
	if added == nil || !added.Own || !added.On {
		t.Fatalf("%+v", added)
	}
	get[Said](v.visitor, "dropPlace", PlaceName{newHost})
	if place(newHost) != nil {
		t.Error("it still looks in the site")
	}
	get[Said](v.visitor, "keepPlace", None{})
	if again := place(newHost); again == nil || *again != *added {
		t.Errorf("%+v, want %+v", again, added)
	}
}

func TestBrowsesFolders(t *testing.T) {
	v := visit(t)
	if err := os.MkdirAll(filepath.Join(v.dir, "Letters", "2027"), 0o700); err != nil {
		t.Fatal(err)
	}
	at := get[document.Folder](v.visitor, "folderAt", Path{filepath.Join(v.dir, "Letters")})
	if at.Path != filepath.Join(v.dir, "Letters") || at.Up != v.dir {
		t.Errorf("%+v", at)
	}
}
