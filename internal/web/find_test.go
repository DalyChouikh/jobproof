package web

import (
	"encoding/json/v2"
	"net/http"
	"strings"
	"testing"

	"github.com/DalyChouikh/jobproof/internal/verdict"
)

// get asks for something that has to work.
func get[Out any](v *visitor, name string, in any) Out {
	v.t.Helper()
	var out Out
	status, body := v.ask(name, in, nil)
	if status != http.StatusOK {
		v.t.Fatalf("%s: %d %s", name, status, body)
	}
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		v.t.Fatal(err)
	}
	return out
}

// wait listens until the work is over.
func (v *visitor) wait(id int64) Work {
	v.t.Helper()
	next, hangUp := v.listen("waiting")
	defer hangUp()
	for {
		for _, w := range next().Works {
			if w.ID == id && w.State != Running {
				return w
			}
		}
	}
}

func visit(t *testing.T, change ...func(*Env)) *session {
	t.Helper()
	env := invented(t, 0)
	for _, how := range change {
		how(&env)
	}
	s := start(t, env.Dir, func(e *Env) { *e = env })
	s.enter()
	return s
}

func TestFindDecideAndTakeBack(t *testing.T) {
	v := visit(t)
	if s := get[Start](v.visitor, "start", None{}); !s.SetupDone || s.Version != "1.2.3" || len(s.LookingFor) == 0 || s.AI != nil {
		t.Errorf("%+v", s)
	}
	if f := get[*Found](v.visitor, "found", None{}); f != nil {
		t.Errorf("nothing was searched yet: %+v", f)
	}
	if w := v.wait(get[WorkID](v.visitor, "find", None{}).ID); w.State != Done || len(w.Sites) == 0 {
		t.Fatalf("%+v", w)
	}
	found := get[*Found](v.visitor, "found", None{})
	count := map[verdict.Level]int{}
	for _, j := range found.Jobs {
		count[j.Verdict]++
		if j.Reason == nil || j.Link == "" || j.Age == "" {
			t.Errorf("%+v", j)
		}
	}
	if count[verdict.Can] == 0 || count[verdict.Ask] == 0 || count[verdict.Cant] == 0 {
		t.Fatalf("%v", count)
	}
	best := get[Job](v.visitor, "lead", Link{found.Jobs[0].Link})
	if best.ID != 0 || len(best.Ad) == 0 || len(best.Rows) == 0 || len(best.Links) != 1 {
		t.Errorf("%+v", best)
	}

	two := []string{found.Jobs[0].Link, found.Jobs[1].Link}
	d := get[Decided](v.visitor, "decide", Decision{Picked: Picked{Links: two}, Status: "To apply"})
	if left := get[*Found](v.visitor, "found", None{}); len(left.Jobs) != len(found.Jobs)-2 || left.AlreadyMine != 2 {
		t.Errorf("%d jobs, %d known", len(left.Jobs), left.AlreadyMine)
	}
	mine := get[Mine](v.visitor, "jobs", None{})
	if len(mine.Jobs) != 2 || mine.Jobs[0].Status != "To apply" {
		t.Fatalf("%+v", mine)
	}
	first := mine.Jobs[0].ID
	if j := get[Job](v.visitor, "lead", Link{mine.Jobs[0].Link}); j.ID != first {
		t.Errorf("the link of a result leads to %+v after it was saved", j)
	}
	applied := get[Decided](v.visitor, "decide", Decision{Picked: Picked{IDs: []int64{first, mine.Jobs[1].ID}}, Status: "Applied"})
	if j := get[Job](v.visitor, "job", JobID{first}); j.Status != "Applied" || len(j.History) < 2 {
		t.Errorf("%+v", j)
	}
	noted := get[Decided](v.visitor, "addNote", NewNote{d.IDs, " they wrote back\n"})
	if j := get[Job](v.visitor, "job", JobID{d.IDs[0]}); j.Status != "Applied" || !strings.HasSuffix(j.Notes, ": they wrote back") {
		t.Errorf("%+v", j)
	}
	for _, wrong := range []NewNote{{d.IDs, " "}, {[]int64{first, 999}, "they wrote back"}} {
		if status, body := v.ask("addNote", wrong, nil); status != http.StatusUnprocessableEntity {
			t.Errorf("%+v: %d %s", wrong, status, body)
		}
	}
	if j := get[Job](v.visitor, "job", JobID{first}); strings.Count(j.Notes, "they wrote back") != 1 {
		t.Errorf("a failed note stays: %q", j.Notes)
	}
	get[None](v.visitor, "undo", UndoID{noted.Undo})
	get[None](v.visitor, "undo", UndoID{applied.Undo})
	if j := get[Job](v.visitor, "job", JobID{first}); j.Status != "To apply" || j.Notes != "" {
		t.Errorf("%+v", j)
	}
	get[None](v.visitor, "undo", UndoID{d.Undo})
	if back := get[*Found](v.visitor, "found", None{}); len(back.Jobs) != len(found.Jobs) || len(get[Mine](v.visitor, "jobs", None{}).Jobs) != 0 {
		t.Errorf("%d jobs after taking both back", len(back.Jobs))
	}
	if status, body := v.ask("undo", UndoID{d.Undo}, nil); status != http.StatusUnprocessableEntity {
		t.Errorf("a second time: %d %s", status, body)
	}
}

func TestOrderAndLookStay(t *testing.T) {
	v := visit(t)
	get[None](v.visitor, "saveOrder", Order{"newest"})
	get[None](v.visitor, "saveLook", Look{Dark, Frosted})
	if s := get[Start](v.visitor, "start", None{}); s.Look != (Look{Dark, Frosted}) {
		t.Errorf("%+v", s.Look)
	}
	if m := get[Mine](v.visitor, "jobs", None{}); m.Order != "newest" {
		t.Errorf("%+v", m)
	}
	for name, in := range map[string]any{"saveOrder": Order{"random"}, "saveLook": Look{"neon", ""}, "visit": Link{"file:///etc/passwd"}, "lead": Link{"https://jobs.example.com/1"}, "job": JobID{99}, "decide": Decision{Status: "Sleeping"}} {
		if status, body := v.ask(name, in, nil); status != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s", name, status, body)
		}
	}
}

func TestBeforeTheSetup(t *testing.T) {
	v := start(t, t.TempDir(), nil)
	v.enter()
	if s := get[Start](v.visitor, "start", None{}); s.SetupDone || s.LookingFor == nil {
		t.Errorf("%+v", s)
	}
	if m := get[Mine](v.visitor, "jobs", None{}); len(m.Jobs) != 0 {
		t.Errorf("%+v", m)
	}
	if f := get[*Found](v.visitor, "found", None{}); f != nil {
		t.Errorf("%+v", f)
	}
	if status, body := v.ask("find", None{}, nil); status != http.StatusUnprocessableEntity {
		t.Errorf("%d %s", status, body)
	}
}
