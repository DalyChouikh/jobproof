package web

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DalyChouikh/jobproof/internal/ask"
	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/search"
)

func (v *visitor) check(link string) Work {
	v.t.Helper()
	return v.wait(get[WorkID](v, "check", Visit{Link{link}, "one"}).ID)
}

func (v *visitor) refused(name string, in any, why string) {
	v.t.Helper()
	if status, body := v.ask(name, in, nil); status != http.StatusUnprocessableEntity || !strings.Contains(body, why) {
		v.t.Errorf("%s: %d %s, want %q", name, status, body, why)
	}
}

func optionsOf(f *ask.Field) []string {
	var out []string
	for _, o := range f.Options {
		out = append(out, o.Value)
	}
	return out
}

func TestCheckALink(t *testing.T) {
	v := visit(t)
	w := v.check("  " + newJob + "?utm_source=chat ")
	if w.State != Done || w.Job == 0 || w.Title != "Go Intern" || w.NewSite != newHost || w.Window != "one" {
		t.Fatalf("%+v", w)
	}
	j := get[Job](v.visitor, "job", JobID{w.Job})
	if j.Link != newJob || j.Status != "To apply" || !j.AIHelps || len(j.Ad) == 0 {
		t.Errorf("%+v", j)
	}
	if again := v.check(newJob); again.Job != w.Job {
		t.Errorf("the same link is another job: %+v", again)
	}
	for link, ways := range map[string][]string{
		emptyJob:                               {check.OpenPage, check.PasteText, check.SameLink, check.OtherLink},
		"https://www.linkedin.com/jobs/view/1": {check.PasteText, check.OtherLink},
	} {
		if w := v.check(link); w.State != Failed || w.Problem == "" || w.Next == nil || !slices.Equal(optionsOf(w.Next), ways) {
			t.Errorf("%s: %+v", link, w)
		}
	}
	if w := v.check("not a link"); w.State != Failed || w.Problem == "" || w.Next != nil {
		t.Errorf("%+v", w)
	}
}

func TestCheckAFoundJobTakesItOutOfTheResults(t *testing.T) {
	v := visit(t)
	v.wait(get[WorkID](v.visitor, "find", None{}).ID)
	before := get[*Found](v.visitor, "found", None{})
	v.check(before.Jobs[0].Link)
	if after := get[*Found](v.visitor, "found", None{}); len(after.Jobs) != len(before.Jobs)-1 {
		t.Errorf("%d jobs, then %d", len(before.Jobs), len(after.Jobs))
	}
}

func TestCheckAText(t *testing.T) {
	v := visit(t)
	in := Pasted{Link: emptyJob, Text: "Go Intern at Tailspin\n\n" + openings[5].page()}
	asked := get[[]ask.Field](v.visitor, "details", in)
	if len(asked) != 4 || asked[0].Picked[0] != "Go Intern at Tailspin" || !asked[2].Optional || len(asked[3].Options) != 2 {
		t.Fatalf("%+v", asked)
	}
	yes := asked[3].Options[0].Value
	id := get[JobID](v.visitor, "checkText", PastedJob{Pasted: in, Answers: [][]string{{"Go Intern"}, {"Tailspin"}, {""}, {yes}}}).ID
	if j := get[Job](v.visitor, "job", JobID{id}); j.Title != "Go Intern" || j.Company != "Tailspin" || j.Link != emptyJob {
		t.Errorf("%+v", j)
	}
	v.refused("checkText", PastedJob{Pasted: in, Answers: [][]string{{"Go Intern"}, {""}, {""}, {yes}}}, "Which company is it? Type an answer first")
	v.refused("checkText", PastedJob{Pasted: in, Answers: [][]string{{"Go Intern"}, {"Tailspin"}}}, "other questions")
	v.refused("checkText", PastedJob{Pasted: in, Answers: [][]string{{"Go Intern"}, {"Tailspin"}, {""}, {yes}, {"more"}}}, "other questions")
	v.refused("checkText", PastedJob{Pasted: Pasted{Text: "Too short"}, Answers: [][]string{{"Go Intern"}, {"Tailspin"}, {""}, {yes}}}, "too short")
}

func TestChooseAnAIThenRead(t *testing.T) {
	v := visit(t)
	id := v.check(newJob).Job
	v.refused("read", JobRef{ID: id}, "Choose first")

	talk := get[Talk](v.visitor, "change", ToldID{"ai"})
	if !talk.First || !slices.Equal(optionsOf(talk.Field), []string{"stand-in", "nobody"}) {
		t.Fatalf("%+v", talk.Field)
	}
	answer := func(value string) { talk = get[Talk](v.visitor, "answer", Answer{talk.ID, []string{value}}) }
	answer("stand-in")
	answer("small-1")
	if talk.First || !strings.Contains(talk.Field.Ask, "Small 1") || talk.Field.Hint == "" {
		t.Fatalf("%+v", talk.Field)
	}
	if talk = get[Talk](v.visitor, "back", TalkID{talk.ID}); talk.Field.Picked[0] != "small-1" {
		t.Errorf("%+v", talk.Field)
	}
	answer("big-2")
	answer("asked")
	if talk.Field != nil || talk.Said == "" {
		t.Errorf("%+v", talk)
	}
	v.refused("answer", Answer{talk.ID, []string{"asked"}}, "over")
	if ai := get[Start](v.visitor, "start", None{}).AI; ai == nil || ai.Name != "Invented AI (Big 2)" || ai.Always {
		t.Errorf("%+v", ai)
	}

	w := v.wait(get[WorkID](v.visitor, "read", JobRef{ID: id, Window: "one"}).ID)
	if w.State != Done || w.By != "Invented AI (Big 2)" || w.Job != id || w.Title != "Go Intern" || w.Window != "one" {
		t.Errorf("%+v", w)
	}
	if j := get[Job](v.visitor, "job", JobID{id}); j.AIHelps || !strings.Contains(j.HowChecked, "Invented AI") {
		t.Errorf("%+v", j)
	}
}

func using(ai profile.AI, agent *standIn) func(*Env) {
	return func(e *Env) {
		e.Desk.Agents = []check.Agent{agent}
		if err := e.Desk.SaveAI(ai); err != nil {
			panic(err)
		}
	}
}

func TestReadAFoundJob(t *testing.T) {
	v := visit(t, using(profile.AI{Use: "stand-in"}, &standIn{}))
	v.wait(get[WorkID](v.visitor, "find", None{}).ID)
	link := get[*Found](v.visitor, "found", None{}).Jobs[0].Link
	if w := v.wait(get[WorkID](v.visitor, "read", JobRef{Link: link}).ID); w.State != Done || w.Link != link {
		t.Errorf("%+v", w)
	}
	if j := get[Job](v.visitor, "lead", Link{link}); j.ID == 0 || j.AIHelps {
		t.Errorf("%+v", j)
	}
}

// readings waits until the AI read as many jobs, and returns the work.
func (v *visitor) readings(count int) []Work {
	v.t.Helper()
	next, hangUp := v.listen("readings")
	defer hangUp()
	over := map[int64]Work{}
	for len(over) < count {
		for _, w := range next().Works {
			if w.Kind == Reading && w.State != Running {
				over[w.ID] = w
			}
		}
	}
	var out []Work
	for _, w := range over {
		out = append(out, w)
	}
	return out
}

func TestReadAfterEveryCheck(t *testing.T) {
	v := visit(t, using(profile.AI{Use: "stand-in", Always: true}, &standIn{wait: 20 * time.Millisecond}))
	v.wait(get[WorkID](v.visitor, "find", None{}).ID)
	found := get[*Found](v.visitor, "found", None{}).Jobs
	take := func(status Status, links ...string) {
		get[Decided](v.visitor, "decide", Decision{Picked: Picked{Links: links}, Status: status})
	}
	take("Skipped", found[0].Link)
	take("To apply", found[1].Link, found[2].Link)
	take("To apply", found[3].Link)
	job := v.check(newJob).Job
	var read []string
	for _, w := range v.readings(2) {
		if w.State != Done {
			t.Errorf("%+v", w)
		}
		read = append(read, w.Link)
	}
	slices.Sort(read)
	if want := []string{newJob, found[3].Link}; !slices.Equal(read, slices.Sorted(slices.Values(want))) {
		t.Errorf("the AI read %q, want %q", read, want)
	}
	if j := get[Job](v.visitor, "job", JobID{job}); j.AIHelps {
		t.Errorf("%+v", j)
	}
}

func TestAStoppedCheckSavesNothing(t *testing.T) {
	v := visit(t)
	id := get[WorkID](v.visitor, "check", Visit{Link{slowJob}, "one"}).ID
	get[None](v.visitor, "stop", WorkID{id})
	if w := v.wait(id); w.State != Stopped || w.Job != 0 || w.Problem != "" {
		t.Errorf("%+v", w)
	}
}

func TestReadingStopsAndFails(t *testing.T) {
	v := visit(t, using(profile.AI{Use: "stand-in"}, &standIn{wait: time.Hour}))
	first, second := v.check(newJob).Job, v.check("https://"+newHost+"/jobs/contoso-go-intern-2").Job
	read := func(id int64) int64 { return get[WorkID](v.visitor, "read", JobRef{ID: id}).ID }
	one, two := read(first), read(second)
	if read(first) != one {
		t.Error("an AI reads the same job twice")
	}
	for _, id := range []int64{two, one} {
		get[None](v.visitor, "stop", WorkID{id})
		if w := v.wait(id); w.State != Stopped || w.Problem != "" {
			t.Errorf("%+v", w)
		}
	}

	v = visit(t, using(profile.AI{Use: "stand-in"}, &standIn{err: errors.New("your plan has no messages left")}))
	id := v.check(newJob).Job
	if w := v.wait(get[WorkID](v.visitor, "read", JobRef{ID: id}).ID); w.State != Failed || !strings.Contains(w.Problem, "no messages left") {
		t.Errorf("%+v", w)
	}
	v = visit(t, using(profile.AI{Use: "gone"}, &standIn{}))
	id = v.check(newJob).Job
	if w := v.wait(get[WorkID](v.visitor, "read", JobRef{ID: id}).ID); w.State != Failed || !strings.Contains(w.Problem, "gone") {
		t.Errorf("%+v", w)
	}
}

func TestSearchANewSiteToo(t *testing.T) {
	v := visit(t)
	try := func(link string, offered bool) Work {
		return v.wait(get[WorkID](v.visitor, "trySite", SiteVisit{Visit{Link{link}, "one"}, offered}).ID)
	}
	w := try(newJob, true)
	if w.State != Done || w.Trial == nil || len(w.Trial.Read) != 3 || w.Trial.Read[0].Company != "Wingtip" || w.Trial.Caution == "" || !slices.Equal(optionsOf(w.Next), []string{"board", "company", search.NotNow}) {
		t.Fatalf("%+v %+v", w, w.Trial)
	}
	if said := get[Said](v.visitor, "addSite", NewSite{w.ID, "board"}).Text; !strings.Contains(said, newHost) {
		t.Error(said)
	}
	if w := v.check(newJob); w.NewSite != "" {
		t.Errorf("%+v", w)
	}
	if w := v.wait(get[WorkID](v.visitor, "find", None{}).ID); !slices.ContainsFunc(w.Sites, func(x Site) bool { return x.Name == newHost && x.Done }) {
		t.Errorf("%+v", w.Sites)
	}

	for offered, ways := range map[bool][]string{true: {"link", "no", "never"}, false: {"link", "no"}} {
		if w := try("https://nowhere.example.com", offered); w.State != Failed || !slices.Equal(optionsOf(w.Next), ways) {
			t.Errorf("%+v", w)
		}
	}
	v.refused("addSite", NewSite{99, "board"}, "again")
}

func TestNeverAskAboutASite(t *testing.T) {
	v := visit(t)
	if said := get[Said](v.visitor, "neverAsk", Link{newJob}).Text; !strings.Contains(said, newHost) {
		t.Error(said)
	}
	if w := v.check(newJob); w.NewSite != "" {
		t.Errorf("%+v", w)
	}
	v.refused("neverAsk", Link{newJob}, "don't ask")
}
