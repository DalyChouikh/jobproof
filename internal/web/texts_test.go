package web

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DalyChouikh/jobproof/internal/application"
	"github.com/DalyChouikh/jobproof/internal/ask"
	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/profile"
)

// preparer answers questions for one job, and waits for the work in between.
type preparer struct {
	*session
	Talk
	job    int64
	opened []string
}

func prepares(t *testing.T, change ...func(*Env)) *preparer {
	t.Helper()
	p := &preparer{}
	p.session = visit(t, append(change, func(e *Env) {
		e.Show = func(path string) error {
			p.opened = append(p.opened, path)
			return nil
		}
	})...)
	p.job = p.check(newJob).Job
	return p
}

func (p *preparer) begin(make Making, text int64) {
	p.t.Helper()
	p.Talk = get[Talk](p.visitor, "prepare", Wanted{TextID: TextID{p.job, text}, Make: make, Window: "one"})
}

func (p *preparer) says(values ...string) {
	p.t.Helper()
	p.Talk = get[Talk](p.visitor, "answer", Answer{p.ID, values})
}

func (p *preparer) asks(question string) {
	p.t.Helper()
	if p.Field == nil || p.Field.Ask != question {
		p.t.Fatalf("%+v %+v, want %q", p.Talk, p.Field, question)
	}
}

// as leaves every answer as it is, until this question comes.
func (p *preparer) as(question string) {
	p.t.Helper()
	for range 20 {
		if p.Field == nil || p.Field.Ask == question {
			break
		}
		p.says(p.Field.Picked...)
	}
	p.asks(question)
}

func (p *preparer) works() Work {
	p.t.Helper()
	if p.Work == 0 || p.Field != nil {
		p.t.Fatalf("there is no work: %+v %+v", p.Talk, p.Field)
	}
	w := p.wait(p.Work)
	p.Talk = get[Talk](p.visitor, "talk", TalkID{p.ID})
	return w
}

func (p *preparer) needs() map[string]Need {
	p.t.Helper()
	out := map[string]Need{}
	for _, n := range get[[]Need](p.visitor, "needs", SavedOrFound{ID: p.job}) {
		out[n.Name] = n
	}
	return out
}

func (p *preparer) text(id int64) Text {
	p.t.Helper()
	return get[Text](p.visitor, "text", TextID{p.job, id})
}

const (
	letterByWhom = "Who writes the first draft?"
	topByWhom    = "What stands on top?"
)

func TestALetterFromTheQuestionsToItsFiles(t *testing.T) {
	p := prepares(t)
	if n := p.needs(); n["Resume to send"].Make != TheResume || n["Cover letter"].Text != 0 || len(n) < 10 {
		t.Fatalf("%+v", n)
	}
	p.begin("letter", 0)
	if p.asks("Why do you want this job?"); !p.First {
		t.Error("nothing was asked before")
	}
	p.says("I like tools that other people build on.")
	p.as(letterByWhom)
	p.says("stand-in")
	w := p.works()
	if w.Kind != Preparing || w.State != Done || w.By != "Invented AI (Big 2)" || w.Waits || w.Job != p.job || w.Make != "letter" || w.Text == 0 || !strings.Contains(w.Said, "first draft") {
		t.Errorf("%+v", w)
	}
	if p.Talk.Text != w.Text || p.Field != nil || p.Work != 0 {
		t.Errorf("%+v", p.Talk)
	}
	id := w.Text
	x := p.text(id)
	i := slices.IndexFunc(x.Found, func(r Remark) bool { return r.Words == "Terraform" })
	if i < 0 || !x.Found[i].Fix || !x.Found[i].CanConfirm || x.ToFix == 0 || x.State == application.Clean || x.Name != "Cover letter" || x.Subject == "" || len(x.Proofs) != 3 || len(x.Tips) == 0 {
		t.Fatalf("%+v", x)
	}
	if n := p.needs()["Cover letter"]; n.Text != id || !n.Ready || !strings.Contains(n.Note, "to fix") {
		t.Errorf("%+v", n)
	}

	if y := get[Text](p.visitor, "confirmWords", TrueWords{TextID{p.job, id}, "Terraform"}); y.ToFix != x.ToFix-1 {
		t.Errorf("after a yes there are %d things to fix, before %d", y.ToFix, x.ToFix)
	}
	clean := "Dear Wingtip Team,\n\nI like tools that other people build on.\n\nSami Ben Ali"
	y := get[Text](p.visitor, "saveText", NewText{TextID{p.job, id}, " ", clean + "\n"})
	if y.ToFix != 0 || y.State != application.Clean || y.Text != clean || y.Subject != x.Subject || y.File != "" {
		t.Errorf("%+v", y)
	}
	p.refused("saveText", NewText{TextID{p.job, id}, "", " \n"}, "no text to save")
	p.refused("text", TextID{p.job, id + 1}, "isn't there any more")

	p.begin(TheFiles, id)
	if w := p.works(); w.State != Done || w.Text != id || !strings.Contains(w.Said, "files") {
		t.Errorf("%+v", w)
	}
	if p.asks("What now?"); p.Files == nil || len(p.Files.Names) != 1 || !p.First {
		t.Fatalf("%+v", p.Talk)
	}
	p.says(application.OpenWord)
	if p.asks("What now?"); !slices.Equal(p.opened, []string{filepath.Join(p.Files.Folder, p.Files.Names[0])}) {
		t.Errorf("opened %q", p.opened)
	}
	if p.says(application.Done); p.Field != nil || p.Work != 0 {
		t.Errorf("%+v", p.Talk)
	}
	if y := p.text(id); !strings.HasPrefix(y.File, "Sami Ben Ali") {
		t.Errorf("%+v", y)
	}

	p.Talk = get[Talk](p.visitor, "askToRemove", TextID{p.job, id})
	if !strings.Contains(p.Field.Hint, "also deletes") {
		t.Errorf("%+v", p.Field)
	}
	if p.says(ask.No); p.Said != "" || p.needs()["Cover letter"].Text != id {
		t.Errorf("%+v", p.Talk)
	}
	p.Talk = get[Talk](p.visitor, "askToRemove", TextID{p.job, id})
	if p.says(ask.Yes); p.Said != "Removed." || p.needs()["Cover letter"].Text != 0 {
		t.Errorf("%+v", p.Talk)
	}
}

func TestAResumeFromTheQuestionsToItsFiles(t *testing.T) {
	p := prepares(t)
	p.begin(TheResume, 0)
	p.says(application.MakeOne)
	p.as(topByWhom)
	p.says("stand-in")
	if p.works(); p.Top == nil || !strings.HasPrefix(p.Top.Headline, "Software engineering student") || p.Top.Summary == "" || p.Top.By == "" {
		t.Fatalf("%+v", p.Talk)
	}
	p.says(application.UseTop)
	if p.works(); p.Top != nil || p.Files == nil {
		t.Fatalf("%+v", p.Talk)
	}
	if _, err := os.Stat(filepath.Join(p.Files.Folder, p.Files.Names[0])); err != nil {
		t.Error(err)
	}
	p.says(application.Done)
	if n := p.needs()["Resume to send"]; !n.Ready || !strings.HasPrefix(n.Note, "Made ") {
		t.Errorf("%+v", n)
	}
	p.begin(TheResume, 0)
	p.says(application.RemoveIt)
	if p.says(ask.Yes); !strings.HasPrefix(p.Said, "Removed") {
		t.Errorf("%+v", p.Talk)
	}
}

func TestADraftGoesOnWithoutItsWindow(t *testing.T) {
	agent := &standIn{wait: time.Hour}
	p := prepares(t, func(e *Env) { e.Desk.Agents = []check.Agent{agent} })
	p.begin("letter", 0)
	p.says("It is close to home.")
	p.as(letterByWhom)
	p.says("stand-in")
	first := p.Talk
	p.begin("letter", 0)
	if p.Work == 0 || p.Work != first.Work || p.ID == first.ID {
		t.Fatalf("the work isn't there any more: %+v, then %+v", first, p.Talk)
	}
	p.refused("talk", TalkID{first.ID}, "start again")
	get[None](p.visitor, "stop", WorkID{p.Work})
	if w := p.works(); w.State != Stopped {
		t.Errorf("%+v", w)
	}
	if p.asks(letterByWhom); p.Problem != "" {
		t.Errorf("the user stopped it, so that is no problem: %q", p.Problem)
	}
	p.Talk = get[Talk](p.visitor, "back", TalkID{p.ID})
	question := p.Field.Ask
	p.begin("letter", 0)
	p.asks(question)

	known, err := profile.Load(p.dir)
	if err == nil {
		known.Skills = append(known.Skills, "Kafka")
		err = known.Save(p.dir)
	}
	if err != nil {
		t.Fatal(err)
	}
	p.begin("letter", 0)
	if p.asks("Why do you want this job?"); !p.First || p.Field.Picked[0] != "" {
		t.Errorf("there is a new skill to talk about, and it goes on with %+v", p.Field)
	}

	agent.wait, agent.err = 0, os.ErrDeadlineExceeded
	p.as(letterByWhom)
	p.says("stand-in")
	failed := p.wait(p.Work)
	p.begin("letter", 0)
	if p.asks(letterByWhom); failed.State != Failed || p.Problem == "" || p.Problem != failed.Problem {
		t.Errorf("%+v %+v", failed, p.Talk)
	}
	if p.says(application.ByMe); p.Talk.Text == 0 || p.Problem != "" {
		t.Errorf("%+v", p.Talk)
	}
}

func TestPrepareAFoundJob(t *testing.T) {
	v := visit(t)
	v.wait(get[WorkID](v.visitor, "find", None{}).ID)
	link := get[*Found](v.visitor, "found", None{}).Jobs[0].Link
	before := get[[]Need](v.visitor, "needs", SavedOrFound{Link: link})
	id := get[JobID](v.visitor, "prepareLead", Link{link}).ID
	for _, in := range []SavedOrFound{{ID: id}, {Link: link}} {
		if after := get[[]Need](v.visitor, "needs", in); len(before) < 4 || before[0].Make != TheResume || !slices.Equal(before, after) {
			t.Errorf("%+v: %+v, then %+v", in, before, after)
		}
	}
	v.refused("prepare", Wanted{TextID: TextID{Job: id}, Make: "novel"}, "can't write")
	v.refused("prepare", Wanted{TextID: TextID{Job: id}, Make: TheFiles}, "can't write")
	v.refused("prepareLead", Link{"https://example.com/nothing"}, "")
}
