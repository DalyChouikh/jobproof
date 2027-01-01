package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/source"
	"github.com/DalyChouikh/jobproof/internal/source/sourcetest"
)

const page = `<html><head><title>Backend Intern</title><script type="application/ld+json">{"@type":"JobPosting","title":"Backend Intern","datePosted":"2026-12-10","hiringOrganization":{"name":"Acme"},"jobLocation":{"address":{"addressLocality":"Berlin","addressCountry":"DE"}},"description":"<p>You write services in Go with Docker.</p><p>Fluent German is a must.</p><p>Good English skills.</p><p>Duration: 6 months. Start: March 2027.</p><p>We have a nice office in the middle of the city, and a small team that likes to share what it knows.</p>"}</script></head><body></body></html>`

type run struct {
	t   *testing.T
	app *App
}

func start(t *testing.T) *run {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("JOBPROOF_HOME", filepath.Join(dir, "jobproof"))
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	now := func() time.Time { return time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC) }
	r := source.New("test")
	r.Now, r.Client.Transport = now, sourcetest.Sites{"acme.example.com": sourcetest.Page(page), "empty.example.com": sourcetest.Page(`<html><body><div id="root"></div></body></html>`)}
	return &run{t, &App{Version: "1.2.3", Now: now, Reader: r}}
}

func (r *run) do(in string, want int, args ...string) string {
	r.t.Helper()
	var out, errs bytes.Buffer
	r.app.In, r.app.Out, r.app.Err, r.app.json = strings.NewReader(in), &out, &errs, false
	if code := r.app.Run(args); code != want {
		r.t.Fatalf("%v: exit code %d, want %d\n%s%s", args, code, want, out.String(), errs.String())
	}
	return out.String() + errs.String()
}

func (r *run) data(in string, args ...string) map[string]any {
	r.t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(r.do(in, 0, append(args, "--json")...)), &m); err != nil {
		r.t.Fatalf("%v: %v", args, err)
	}
	return m
}

var answers = [][2]string{
	{"files", `{"paths":["../document/testdata/word.docx"]}`},
	{"looking", `{"choice":"internship"}`},
	{"areas", `{"choices":["backend","ai"]}`},
	{"places", `{"places":["Germany","France"]}`},
	{"office", `{"choice":"3"}`},
	{"timing", `{"from":"2027-02","to":"2027-04","min_months":4,"max_months":6}`},
	{"pay", `{"least":1000,"currency":"EUR","per":"month"}`},
	{"never", `{"unpaid":true,"words":["on-site sales"]}`},
	{"home", `{"country":"Tunisia","work_in":["Tunisia"]}`},
	{"study", `{"school":"ISSAT Sousse","country":"Tunisia","until":"2027"}`},
	{"mandatory", `{"choice":"yes"}`},
	{"degree", `{"choice":"master"}`},
	{"languages", `{"languages":[{"name":"English","level":"B2"},{"name":"French","level":"B1"}]}`},
	{"skills", `{"skills":["Go","Docker"]}`},
	{"career", `{"entries":[{"kind":"project","title":"Queue Watcher","from":"2026-01","to":"now","lines":["A command-line tool in Go"]}]}`},
	{"links", `{"links":["https://github.com/sami-exemple"]}`},
}

func (r *run) setup() {
	r.t.Helper()
	for i, a := range answers {
		q := r.data("", "setup", "--next")
		if q["done"] == true || q["step"] != float64(i+1) {
			r.t.Fatalf("step %d: %v", i+1, q)
		}
		question := q["question"].(map[string]any)
		if question["id"] != a[0] {
			r.t.Fatalf("question %v, want %s", question["id"], a[0])
		}
		u := r.data(a[1], "setup", "--answer", a[0], "--values", "-")
		picked := question["kind"] != "text"
		if u["saved"] != picked {
			r.t.Fatalf("%s: saved is %v, but only picked answers are saved without a yes", a[0], u["saved"])
		}
		if !picked {
			r.data("", "setup", "--confirm", a[0])
		}
	}
	if q := r.data("", "setup", "--next"); q["done"] != true {
		r.t.Fatalf("not done: %v", q)
	}
}

func TestSetupIsNeededFirst(t *testing.T) {
	r := start(t)
	if out := r.do("", 1, "check", "https://acme.example.com/jobs/1"); !strings.Contains(out, "jobproof setup") {
		t.Error(out)
	}
}

func TestAgentChecksAJob(t *testing.T) {
	r := start(t)
	r.setup()
	first := r.data("", "check", "https://acme.example.com/jobs/1?utm_source=x")
	next, ok := first["next_step"].(map[string]any)
	if !ok {
		t.Fatalf("%v", first)
	}
	if first["job"] != 1.0 || first["verdict"] != "ask_first" || first["rows"] != nil || !strings.Contains(next["text"].(string), "Fluent German is a must") {
		t.Fatalf("%v", first)
	}
	// An invented quote is refused; the sentence it skipped is still found.
	bad := r.data(`{"languages":[{"name":"English","need":"required","quote":"English is our company language"}]}`, "judge", "1", "--reading", "-")
	if bad["dropped"] == nil || bad["verdict"] == "can_apply" {
		t.Fatalf("%v", bad)
	}
	good := r.data(`{"languages":[{"name":"German","need":"required","quote":"Fluent German is a must."},{"name":"English","need":"required","quote":"Good English skills."}],"skills":[{"any_of":["Go"],"need":"required","quote":"Go"}]}`, "judge", "1", "--reading", "-")
	if good["verdict"] != "cant_apply" || good["dropped"] != nil || good["resume"] != "word.docx" || !strings.HasSuffix(good["resume_path"].(string), "word.docx") {
		t.Fatalf("%v", good)
	}
	if out := r.do("", 0, "show", "1"); !strings.Contains(out, "CAN'T APPLY") || !strings.Contains(out, "“Fluent German is a must.”") {
		t.Error(out)
	}
}

func TestPersonChecksAndTracksAJob(t *testing.T) {
	r := start(t)
	r.setup()
	out := r.do("", 0, "https://acme.example.com/jobs/1")
	for _, want := range []string{"Backend Intern · Acme · Berlin, Germany", "ASK FIRST", "send: word.docx", "You can prove: Go (Queue Watcher)", "Dates     15/15  your dates fit", "The file: ", "Saved as job 1", "Quick check without AI"} {
		if !strings.Contains(out, want) {
			t.Errorf("%q is missing:\n%s", want, out)
		}
	}
	if strings.Contains(out, "\x1b[") {
		t.Error("no colours when it isn't a terminal")
	}
	dry := r.data("", "set", "1", "applied", "--note", "sent the PDF", "--dry-run")
	if dry["saved"] != false || dry["understood"] != `Job 1, Backend Intern at Acme: To apply → Applied, with the note "sent the PDF".` {
		t.Errorf("%v", dry)
	}
	if s := r.data("", "show", "1"); s["status"] != "To apply" {
		t.Error("a dry run changed the job")
	}
	r.do("", 0, "set", "1", "applied")
	if out := r.do("", 0, "list", "--status", "applied"); !strings.Contains(out, "Backend Intern") {
		t.Error(out)
	}
	if out := r.do("Another ad from the same company. You write Python and you like it a lot, every day of the week.", 0, "check", "--text", "-", "--title", "Data Intern", "--company", "Acme GmbH"); !strings.Contains(out, "You already applied to Acme GmbH: Backend Intern (job 1, applied, applied 28 Dec 2026)") {
		t.Error(out)
	}
	if out := r.do("", 0, "show", "1"); !strings.Contains(out, "\n  28 Dec 2026  ") || strings.Contains(out, "2026-12") {
		t.Error(out)
	}
	if out := r.do("", 0, "export", "--csv"); !strings.HasPrefix(out, "job,company,title") || strings.Count(out, "\n") != 3 {
		t.Error(out)
	}
	file := filepath.Join(t.TempDir(), "export.json")
	if err := os.WriteFile(file, []byte(r.do("", 0, "export")), 0o600); err != nil {
		t.Fatal(err)
	}
	if out := r.do("", 0, "import", file); !strings.Contains(out, "Added 0 jobs. 2 were already there") {
		t.Error(out)
	}
}

func TestGoodToKnowIsShown(t *testing.T) {
	r := start(t)
	r.setup()
	const ad = "Good English skills. You write Go for our payment team, every day of the week.\nYou take part in the on-call rotation.\nNo cover letter needed."
	out := r.do(ad, 0, "check", "--text", "-", "--title", "Backend Intern", "--company", "Contoso", "--location", "Berlin, Germany")
	for _, want := range []string{"Good to know:", "On call            On-call duty comes with the job\n", "“You take part in the on-call rotation.”", "Cover letter       Not needed\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("%q is missing:\n%s", want, out)
		}
	}
	for _, data := range []map[string]any{
		r.data(`{"languages":[{"name":"English","need":"required","quote":"Good English skills"}]}`, "judge", "1", "--reading", "-"),
		r.data("", "show", "1"),
	} {
		list, _ := data["good_to_know"].([]any)
		if len(list) != 2 || !reflect.DeepEqual(list[0], map[string]any{"about": "On call", "says": "On-call duty comes with the job", "quote": "You take part in the on-call rotation."}) {
			t.Errorf("%v", data["good_to_know"])
		}
	}
}

func TestLaterChangeNeedsAYes(t *testing.T) {
	r := start(t)
	r.setup()
	r.data(`{"country":"France","work_in":["France"]}`, "setup", "--answer", "home", "--values", "-")
	if p := r.data("", "setup", "--show"); p["country"] != "TN" {
		t.Errorf("changed before the yes: %v", p["country"])
	}
	r.data("", "setup", "--confirm", "home")
	if p := r.data("", "setup", "--show"); p["country"] != "FR" {
		t.Errorf("not changed after the yes: %v", p["country"])
	}
}

type fakeAgent struct {
	id     string
	answer string
	err    error
	asked  int

	missing, signedOut bool
}

func (f *fakeAgent) ID() string      { return f.id }
func (f *fakeAgent) Name() string    { return strings.ToUpper(f.id) }
func (f *fakeAgent) Caution() string { return "" }
func (f *fakeAgent) Installed() bool { return !f.missing }
func (f *fakeAgent) Models() []check.Model {
	return []check.Model{{ID: "big-2", Name: "Big 2", Usual: true}, {ID: "small-1", Name: "Small 1"}}
}

func (f *fakeAgent) Look(context.Context) check.Readiness { return f.state() }
func (f *fakeAgent) Setup() check.Setup {
	return check.Setup{Needs: "An account", Install: "get it", SignIn: "sign in"}
}

func (f *fakeAgent) state() check.Readiness {
	if f.signedOut {
		return check.SignedOut
	}
	return check.Ready
}
func (f *fakeAgent) Ask(_ context.Context, model, _, _ string) (*check.Answer, error) {
	f.asked++
	return &check.Answer{Text: []byte(f.answer), Model: model}, f.err
}

func TestCheckWithAnAI(t *testing.T) {
	r := start(t)
	r.setup()
	good := &fakeAgent{id: "good", answer: `{"languages":[{"name":"German","need":"required","quote":"Fluent German is a must."},{"name":"Dutch","need":"required","quote":"Dutch is needed"}]}`}
	bad := &fakeAgent{id: "bad", err: errors.New("BAD hit its limit")}
	r.app.Agents = []check.Agent{bad, good}
	const link = "https://acme.example.com/jobs/1"

	if out := r.do("", 0, "check", link); !strings.Contains(out, "add --ai") || good.asked+bad.asked > 0 {
		t.Errorf("no AI may start without --ai:\n%s", out)
	}
	if out := r.do("", 1, "check", link, "--ai=other"); !strings.Contains(out, "use one of: bad, good") {
		t.Error(out)
	}
	if out := r.do("", 1, "check", link, "--ai"); !strings.Contains(out, "ASK FIRST") || !strings.Contains(out, "BAD hit its limit. The quick check is saved as job 1") {
		t.Error(out)
	}
	if out := r.do("", 1, "check", link, "--ai", "--json"); !strings.HasPrefix(out, `{"error":`) {
		t.Error("agents get errors as data:", out)
	}
	out := r.do("", 0, "check", "--ai=good", link)
	for _, want := range []string{"CAN'T APPLY", "“Fluent German is a must.”", "the ad doesn't prove it", "Dutch", "GOOD (Big 2) read the ad on"} {
		if !strings.Contains(out, want) {
			t.Errorf("%q is missing:\n%s", want, out)
		}
	}
	if m := r.data("", "check", link, "--ai=good"); m["verdict"] != "cant_apply" || m["next_step"] != nil || good.asked != 1 || m["read_by"] != "GOOD (Big 2)" {
		t.Errorf("the same ad was read %d times: %v", good.asked, m)
	}
}

func TestOnlyABareCommandOpensTheApp(t *testing.T) {
	r := start(t)
	opened := 0
	r.app.Screen = func() error { opened++; return nil }
	if out := r.do("", 0); out != "" || opened != 1 {
		t.Errorf("opened %d times, printed %q", opened, out)
	}
	r.do("", 0, "--json")
	r.do("", 0, "list")
	r.app.Screen = nil
	if out := r.do("", 0); !strings.Contains(out, "jobproof check <link>") || opened != 1 {
		t.Errorf("opened %d times, printed %q", opened, out)
	}
}

func TestSkillInstall(t *testing.T) {
	r := start(t)
	r.do("", 0, "skill", "install")
	home, _ := os.UserHomeDir()
	for _, d := range []string{".claude", ".agents"} {
		b, err := os.ReadFile(filepath.Join(home, d, "skills", "jobproof", "SKILL.md"))
		if err != nil || !strings.HasPrefix(string(b), "---\nname: jobproof\n") {
			t.Error(d, err)
		}
	}
}

func TestMistakesGetAnAnswer(t *testing.T) {
	r := start(t)
	ready := false
	for _, tt := range []struct {
		code int
		want string
		args []string
	}{
		{2, `did you mean "check"?`, []string{"chek"}},
		{2, "which job?", []string{"check"}},
		{1, "LinkedIn", []string{"check", "https://www.linkedin.com/jobs/view/1"}},
		{1, "--text", []string{"check", "https://empty.example.com/jobs/1"}},
		{1, "no job 99", []string{"show", "99"}},
		{2, "Statuses", []string{"help", "set"}},
		{1, "can't open", []string{"import", "nope.json"}},
	} {
		if tt.args[0] == "help" {
			tt.code = 0
		}
		if tt.args[0] == "check" && len(tt.args) > 1 && !ready {
			r.setup()
			ready = true
		}
		if out := r.do("", tt.code, tt.args...); !strings.Contains(strings.ToLower(out), strings.ToLower(tt.want)) {
			t.Errorf("%v: %s", tt.args, out)
		}
	}
	if m := r.do("", 1, "show", "99", "--json"); !strings.HasPrefix(m, `{"error":`) {
		t.Error("agents get errors as data:", m)
	}
}

func TestSettings(t *testing.T) {
	r := start(t)
	r.setup()
	r.app.Files = filepath.Join(t.TempDir(), "usual")
	r.app.Agents = []check.Agent{&fakeAgent{id: "gone", missing: true}, &fakeAgent{id: "one", signedOut: true}, &fakeAgent{id: "two"}}
	has(t, r.do("", 0, "settings"), "ONE (Big 2). Not signed in: run sign in", "Models: Big 2, Small 1", "More that you can install:", "GONE. Needs: An account", r.app.Files, "A text of your own: none")
	has(t, r.do("", 0, "settings", "--ai", "two", "--model", "small 1"), "✓ two", "TWO (Small 1)")
	mine := filepath.Join(t.TempDir(), "mine")
	got := r.data(strings.Repeat("I count the buses every day. ", 10), "settings", "--folder", mine, "--sample", "-")
	if got["folder"] != mine || got["has_sample"] != true || got["ais"].([]any)[1].(map[string]any)["model"] != "Small 1" {
		t.Errorf("%v", got)
	}
	got = r.data("", "settings", "--folder", "usual", "--sample", "none", "--ai", "none")
	if got["folder"] != r.app.Files || got["has_sample"] != false || got["ais"].([]any)[1].(map[string]any)["in_use"] != false {
		t.Errorf("%v", got)
	}
	first, more := got["ais"].([]any)[0].(map[string]any), got["more"].([]any)[0].(map[string]any)
	if first["state"] != "signed_out" || more["id"] != "gone" || more["needs"] != "An account" || len(more["steps"].([]any)) != 3 {
		t.Errorf("%v", got)
	}
	has(t, r.do("too short", 1, "settings", "--sample", "-"), "too short to show how you write")
	has(t, r.do("", 1, "settings", "--ai", "three"), "use one of: gone, one, two")
	has(t, r.do("", 2, "settings", "folder"), "--folder <path>")
	has(t, r.do("", 2, "check", "https://acme.example.com/jobs/1", "--model", "Small 1"), "--model goes with --ai")
}
