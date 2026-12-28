// Package cli is the command line: it reads the arguments, calls the other
// packages, and writes for people or, with --json, for programs.
package cli

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/DalyChouikh/jobproof/internal/facts"
	"github.com/DalyChouikh/jobproof/internal/place"
	"github.com/DalyChouikh/jobproof/internal/posting"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/reading"
	"github.com/DalyChouikh/jobproof/internal/score"
	"github.com/DalyChouikh/jobproof/internal/setup"
	"github.com/DalyChouikh/jobproof/internal/skill"
	"github.com/DalyChouikh/jobproof/internal/source"
	"github.com/DalyChouikh/jobproof/internal/store"
	"github.com/DalyChouikh/jobproof/internal/verdict"
)

// App is one run of the program.
type App struct {
	In       io.Reader
	Out, Err io.Writer
	Color    bool
	Version  string
	Now      func() time.Time
	Reader   *source.Reader
	json     bool
}

const help = `jobproof tells you if you can really apply to a job, and proves it.

  jobproof setup                 answer a few questions, like a chat
  jobproof check <link>          check one job
  jobproof list                  see the jobs you checked
  jobproof show 12               one job, with its proof and history
  jobproof set 12 applied        change a status
  jobproof skill install         teach Claude Code, Codex and other agents to use it

More: import <file>, export, judge, version, help <command>
Add --json to any command to get data instead of text.
`

var usage = map[string]string{
	"setup": `jobproof setup            continue the questions, or start them
jobproof setup --show     what you told jobproof so far
jobproof setup --redo timing   change one answer

For agents:
  --next                      the next question
  --answer <id> --values '<json>' | -    an answer as data
  --answer <id> --text '<words>'         an answer in plain words
  --confirm <id>[,<id>]       the user said yes`,
	"check": `jobproof check <link>
jobproof check --text ad.txt --title "Backend Intern" --company Acme --location Berlin

  --text <file> | -    read the job from a file or from standard input
  --open               you saw yourself that the job still takes applications`,
	"judge":  `jobproof judge <job> --reading <file> | -     check an AI's reading of a job and decide`,
	"list":   `jobproof list [--status applied] [--verdict can_apply|ask_first|cant_apply] [--min 70] [--search berlin]`,
	"show":   `jobproof show <job>`,
	"set":    "jobproof set <job> <status> [--note \"…\"] [--dry-run]\n\nStatuses: " + "To apply, Applied, Screening, Interview, Technical test, Offer, Accepted, Rejected, Withdrawn, Skipped, Closed",
	"import": `jobproof import <file>     bring in a Career hub backup or a jobproof export (JSON)`,
	"export": `jobproof export [--csv]    write every job to standard output`,
	"skill":  "jobproof skill install [--project]    for all your folders, or only for this one\njobproof skill                        print the skill",
}

type usageError struct{ error }

// Run runs one command and returns the exit code.
func (a *App) Run(args []string) int {
	for i, x := range args { // --json works anywhere
		if x == "--json" {
			a.json = true
			args = append(append([]string{}, args[:i]...), args[i+1:]...)
			break
		}
	}
	err := a.run(args)
	if err == nil {
		return 0
	}
	code := 1
	var u usageError
	if errors.As(err, &u) {
		code = 2
	}
	if a.json {
		a.write(map[string]any{"error": err.Error()})
		return code
	}
	fmt.Fprintf(a.Err, "%s\n", upper(err.Error()))
	return code
}

func (a *App) run(args []string) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		if len(args) > 1 && usage[args[1]] != "" {
			fmt.Fprintln(a.Out, usage[args[1]])
			return nil
		}
		fmt.Fprint(a.Out, help)
		return nil
	}
	name, rest := args[0], args[1:]
	for _, x := range rest {
		if (x == "-h" || x == "--help") && usage[name] != "" {
			fmt.Fprintln(a.Out, usage[name])
			return nil
		}
	}
	commands := map[string]func([]string) error{"setup": a.setup, "check": a.check, "judge": a.judge, "list": a.list, "show": a.show, "set": a.set, "import": a.importFile, "export": a.export, "skill": a.skill}
	if f, ok := commands[name]; ok {
		return f(rest)
	}
	if name == "version" || name == "--version" || name == "-v" {
		if a.json {
			return a.write(map[string]string{"version": a.Version})
		}
		fmt.Fprintf(a.Out, "jobproof %s\n", a.Version)
		return nil
	}
	if strings.Contains(name, "://") || regexp.MustCompile(`^[\w-]+(\.[\w-]+)+/`).MatchString(name) {
		return a.check(args) // "jobproof <link>" is what people will type
	}
	return usageError{fmt.Errorf("there is no command %q%s. Run \"jobproof help\"", name, closest(name))}
}

func closest(name string) string {
	best, d := "", 3
	for c := range usage {
		if x := distance(name, c); x < d {
			best, d = c, x
		}
	}
	if best == "" {
		return ""
	}
	return fmt.Sprintf("; did you mean %q?", best)
}

func distance(a, b string) int {
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := 1; i <= len(a); i++ {
		prev := row[0]
		row[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			prev, row[j] = row[j], min(row[j]+1, row[j-1]+1, prev+cost)
		}
	}
	return row[len(b)]
}

// parse reads flags that may stand before or after the other arguments.
func parse(fs *flag.FlagSet, args []string) ([]string, error) {
	fs.SetOutput(io.Discard)
	var rest []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, usageError{fmt.Errorf("%w. Run \"jobproof help %s\"", err, fs.Name())}
		}
		if fs.NArg() == 0 {
			return rest, nil
		}
		if fs.Arg(0) == "-" || len(args) == fs.NArg() {
			rest = append(rest, fs.Arg(0))
			args = fs.Args()[1:]
			continue
		}
		rest = append(rest, fs.Arg(0))
		args = fs.Args()[1:]
	}
}

func (a *App) write(v any) error {
	e := json.NewEncoder(a.Out)
	e.SetEscapeHTML(false)
	if !a.json {
		e.SetIndent("", "  ")
	}
	return e.Encode(v)
}

// input reads a file, or standard input for "-".
func (a *App) input(name string) ([]byte, error) {
	if name == "-" {
		return io.ReadAll(io.LimitReader(a.In, 16<<20))
	}
	b, err := os.ReadFile(name)
	if err != nil {
		return nil, fmt.Errorf("I can't open %s", name)
	}
	return b, nil
}

/* ---------- setup ---------- */

func (a *App) setup(args []string) error {
	fs := flag.NewFlagSet("setup", flag.ContinueOnError)
	next, show := fs.Bool("next", false, ""), fs.Bool("show", false, "")
	answer, values, text := fs.String("answer", "", ""), fs.String("values", "", ""), fs.String("text", "", "")
	confirm, redo := fs.String("confirm", "", ""), fs.String("redo", "", "")
	if rest, err := parse(fs, args); err != nil {
		return err
	} else if len(rest) > 0 {
		return usageError{fmt.Errorf("setup doesn't take %q", rest[0])}
	}
	dir, err := profile.Dir()
	if err != nil {
		return err
	}
	s, err := setup.Open(dir, a.Now())
	if err != nil {
		return err
	}
	switch {
	case *show:
		if a.json {
			return a.write(s.Profile())
		}
		return a.showProfile(s)
	case *answer != "":
		var u setup.Understood
		switch {
		case *values != "":
			b := []byte(*values)
			if *values == "-" {
				if b, err = a.input("-"); err != nil {
					return err
				}
			}
			u, err = s.AnswerValues(*answer, b)
		case *text != "":
			u, err = s.AnswerText(*answer, *text)
		default:
			return usageError{errors.New("--answer needs --values or --text")}
		}
		if err != nil {
			return err
		}
		if a.json {
			out := map[string]any{"understood": u.Sentence, "saved": u.Saved}
			if !u.Saved {
				out["ask_user"] = "Show this sentence as it is and ask if it's right."
				out["after_yes"] = "jobproof setup --confirm " + u.ID + " --json"
			}
			return a.write(out)
		}
		fmt.Fprintln(a.Out, u.Sentence)
		if !u.Saved {
			fmt.Fprintf(a.Out, "Not saved yet. If it's right: jobproof setup --confirm %s\n", u.ID)
		}
		return nil
	case *confirm != "":
		var saved []string
		for _, id := range strings.Split(*confirm, ",") {
			u, err := s.Confirm(strings.TrimSpace(id))
			if err != nil {
				return err
			}
			saved = append(saved, u.Sentence)
		}
		if a.json {
			return a.write(map[string]any{"saved": saved, "next": a.question(s)})
		}
		fmt.Fprintf(a.Out, "Saved: %s\n", strings.Join(saved, " "))
		return nil
	case *redo != "":
		if err := s.Redo(*redo); err != nil {
			return err
		}
		if a.json {
			return a.write(a.question(s))
		}
	case *next || a.json:
		return a.write(a.question(s))
	}

	if q, _, _ := s.Next(); q == nil {
		fmt.Fprintln(a.Out, "Your setup is finished. Here is what I know:")
		return a.showProfile(s)
	}
	done, err := s.Chat(a.In, a.Out, a.style())
	if err != nil {
		return err
	}
	if !done {
		fmt.Fprintln(a.Out, "\nNo problem. Your answers so far are saved; run \"jobproof setup\" to continue.")
		return nil
	}
	fmt.Fprintf(a.Out, "\nAll set. Your files are in %s\nNow try: jobproof check <link to a job>\n", s.Dir())
	if s.Profile().Looking != profile.Internship {
		fmt.Fprintln(a.Out, "Note: the rules are finished for internships. For other jobs I check if it's open, languages, start and the right to work.")
	}
	return nil
}

func (a *App) question(s *setup.Session) map[string]any {
	q, step, of := s.Next()
	if q == nil {
		return map[string]any{"done": true, "folder": s.Dir()}
	}
	return map[string]any{"done": false, "step": step, "of": of, "question": q}
}

func (a *App) showProfile(s *setup.Session) error {
	for _, l := range setup.Summary(s.Profile()) {
		fmt.Fprintf(a.Out, "  %-10s %s\n", l[0], l[1])
	}
	fmt.Fprintf(a.Out, "\nChange one: jobproof setup --redo <name>. Your files: %s\n", s.Dir())
	return nil
}

func (a *App) style() setup.Style {
	if !a.Color {
		return setup.Style{}
	}
	return setup.Style{Bold: "\x1b[1m", Dim: "\x1b[2m", Good: "\x1b[32m", Reset: "\x1b[0m"}
}

/* ---------- check and judge ---------- */

// saved is what the tracker keeps, so that judge can decide again later.
type saved struct {
	Posting *posting.Posting `json:"posting"`
	Reading *reading.Reading `json:"reading,omitempty"`
	Verdict verdict.Result   `json:"verdict"`
	Score   score.Score      `json:"score"`
	Resume  string           `json:"resume,omitempty"`
	WhyCV   string           `json:"resume_why,omitempty"`
}

func (a *App) check(args []string) error {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	text, title, company, location := fs.String("text", "", ""), fs.String("title", "", ""), fs.String("company", "", ""), fs.String("location", "", "")
	open := fs.Bool("open", false, "")
	rest, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(rest) > 1 {
		return usageError{errors.New("check one link at a time")}
	}
	if len(rest) == 0 && *text == "" {
		return usageError{errors.New("which job? Try: jobproof check <link>")}
	}
	u, dir, err := a.profile()
	if err != nil {
		return err
	}
	var p *posting.Posting
	link := ""
	if len(rest) == 1 {
		link = rest[0]
	}
	if *text != "" {
		b, err := a.input(*text)
		if err != nil {
			return err
		}
		if p, err = a.pasted(link, string(b), *title, *company, *location, *open); err != nil {
			return err
		}
	} else {
		if a.Color {
			fmt.Fprintf(a.Err, "\x1b[2mOpening the job…\x1b[0m\r")
		}
		p, err = a.Reader.Read(context.Background(), link)
		if a.Color {
			fmt.Fprint(a.Err, "\x1b[K")
		}
		if err != nil {
			return err
		}
		if p.Text == "" && p.Status != posting.Closed {
			return fmt.Errorf("I can't read this job: %s. Copy its text into a file and run: jobproof check %s --text <file> --title \"…\" --company \"…\" --location \"…\"", p.StatusProof, p.URL)
		}
	}
	return a.decide(dir, u, p, nil, nil)
}

func (a *App) profile() (*profile.Profile, string, error) {
	dir, err := profile.Dir()
	if err != nil {
		return nil, "", err
	}
	u, err := profile.Load(dir)
	return u, dir, err
}

// pasted makes a posting from text that the user or the agent copied.
func (a *App) pasted(link, text, title, company, location string, open bool) (*posting.Posting, error) {
	p := &posting.Posting{Source: "pasted text", Title: title, Company: company, Location: location, Text: posting.Tidy(text), Status: posting.Unknown, StatusProof: "you gave me the text, so I didn't see the page"}
	if len([]rune(p.Text)) < 80 {
		return nil, errors.New("this text is too short to be a job ad")
	}
	if link != "" {
		c, err := source.Clean(link)
		if err != nil {
			return nil, err
		}
		p.URL = c
	}
	if p.Title == "" {
		first, _, _ := strings.Cut(p.Text, "\n")
		if len([]rune(first)) <= 120 {
			p.Title = first
		}
	}
	p.Countries, p.Remote = place.Find(p.Location), regexp.MustCompile(`(?i)\bremote\b`).MatchString(p.Location)
	if open {
		p.Status, p.StatusProof, p.SeenOn = posting.Open, "seen open on its page today", a.Now().Format("2006-01-02")
	}
	return p, nil
}

func (a *App) judge(args []string) error {
	fs := flag.NewFlagSet("judge", flag.ContinueOnError)
	from := fs.String("reading", "-", "")
	rest, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(rest) != 1 {
		return usageError{errors.New("which job? Try: jobproof judge 12 --reading reading.json")}
	}
	id, err := store.ID(rest[0])
	if err != nil {
		return err
	}
	b, err := a.input(*from)
	if err != nil {
		return err
	}
	ai, err := reading.Parse(b)
	if err != nil {
		return err
	}
	u, dir, err := a.profile()
	if err != nil {
		return err
	}
	st, err := store.Open(dir, a.Now)
	if err != nil {
		return err
	}
	j, err := st.Get(id)
	st.Close()
	if err != nil {
		return err
	}
	var old saved
	if err := json.Unmarshal(j.Result, &old); err != nil || old.Posting == nil {
		return fmt.Errorf("job %d has no text to read: check its link first", id)
	}
	old.Posting.Text = j.Text
	dropped := reading.Check(ai, j.Text, a.Now())
	return a.decide(dir, u, old.Posting, ai, dropped)
}

const maxText = 14000 // about 3,500 tokens; longer ads repeat themselves

func (a *App) decide(dir string, u *profile.Profile, p *posting.Posting, ai *reading.Reading, dropped []reading.Dropped) error {
	now := a.Now()
	f := facts.Find(p, now)
	if p.Deadline == "" {
		p.Deadline = f.Deadline
	}
	if p.Deadline != "" && p.Deadline < now.Format("2006-01-02") && p.Status != posting.Closed {
		p.Status, p.StatusProof = posting.Closed, "the deadline was "+p.Deadline
	}
	res := verdict.Decide(p, f, ai, dropped, u, now)
	sc := score.Of(p, f, ai, res, u, now)
	cv, why := score.Resume(p, f, ai, u)

	keep := *p
	keep.Text = "" // stored in its own column
	blob, err := json.Marshal(saved{&keep, ai, res, sc, cv, why})
	if err != nil {
		return err
	}
	st, err := store.Open(dir, a.Now)
	if err != nil {
		return err
	}
	defer st.Close()
	j := &store.Job{URL: p.URL, Source: p.Source, Company: p.Company, Title: p.Title, Location: p.Location, Verdict: string(res.Verdict), Quick: res.Quick, Score: sc.Total, Resume: cv, PostedOn: p.PostedOn, Deadline: p.Deadline, Open: string(p.Status), Text: p.Text, Result: blob}
	isNew, err := st.Check(j)
	if err != nil {
		return err
	}
	before, err := st.Applied(j.Company, j.ID)
	if err != nil {
		return err
	}
	if a.json {
		return a.write(a.answer(j, isNew, p, f, ai, res, sc, cv, why, before))
	}
	a.print(j, isNew, p, res, sc, cv, why, before)
	return nil
}

func (a *App) answer(j *store.Job, isNew bool, p *posting.Posting, f facts.Facts, ai *reading.Reading, res verdict.Result, sc score.Score, cv, why string, before []*store.Job) map[string]any {
	out := map[string]any{
		"job": j.ID, "new": isNew, "status": j.Status, "title": p.Title, "company": p.Company, "location": p.Location, "url": p.URL, "source": p.Source,
		"verdict": res.Verdict, "score": sc, "resume": cv,
	}
	if why != "" {
		out["resume_why"] = why
	}
	for k, v := range map[string]string{"posted_on": p.PostedOn, "deadline": p.Deadline} {
		if v != "" {
			out[k] = v
		}
	}
	if len(before) > 0 {
		var l []string
		for _, b := range before {
			l = append(l, applied(b))
		}
		out["already_applied_here"] = l
	}
	if len(res.Warnings) > 0 {
		out["warnings"] = res.Warnings
	}
	if len(res.Dropped) > 0 {
		out["dropped"] = res.Dropped
	}
	if ai != nil || p.Status == posting.Closed || p.Text == "" {
		out["rows"] = res.Rows
		if len(res.Notes) > 0 {
			out["ask_employer"] = res.Notes
		}
		return out
	}
	// The quick answer isn't the final one: the agent reads the text next.
	out["verdict_is"] = "quick check only; do next_step for the real one"
	text := []rune(p.Text)
	if len(text) > maxText {
		text = text[:maxText]
	}
	out["next_step"] = map[string]any{
		"do":   "Read the text, fill the form with what it says, and send it. Quote exact words. Leave out what the text doesn't say.",
		"send": fmt.Sprintf("jobproof judge %d --reading - --json", j.ID),
		"form": json.RawMessage(compact(reading.Form)),
		"text": string(text),
	}
	return out
}

func compact(s string) string {
	return regexp.MustCompile(`\n\s*`).ReplaceAllString(s, "")
}

func applied(j *store.Job) string {
	s := fmt.Sprintf("%s (job %d, %s", j.Title, j.ID, strings.ToLower(j.Status))
	if j.AppliedOn != "" {
		s += ", applied " + j.AppliedOn
	}
	return s + ")"
}

func (a *App) paint(code, s string) string {
	if !a.Color {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

var colors = map[verdict.Level]string{verdict.Can: "1;32", verdict.Ask: "1;33", verdict.Cant: "1;31"}
var marks = map[verdict.Level]string{verdict.Can: "✓", verdict.Ask: "?", verdict.Cant: "✗"}

func (a *App) print(j *store.Job, isNew bool, p *posting.Posting, res verdict.Result, sc score.Score, cv, why string, before []*store.Job) {
	w := a.Out
	head := []string{}
	for _, x := range []string{p.Title, p.Company, p.Location} {
		if x != "" {
			head = append(head, x)
		}
	}
	fmt.Fprintf(w, "\n%s\n", strings.Join(head, " · "))
	fmt.Fprintf(w, "%s   %d/100", a.paint(colors[res.Verdict], strings.ToUpper(res.Verdict.Label())), sc.Total)
	if cv != "" && res.Verdict != verdict.Cant {
		fmt.Fprintf(w, "   send: %s", cv)
	}
	fmt.Fprintf(w, "\n\n")
	for _, r := range res.Rows {
		fmt.Fprintf(w, "  %s %-13s  %s\n", a.paint(colors[r.Level], marks[r.Level]), r.Check, r.Why)
		if r.Quote != "" && r.Level != verdict.Can {
			fmt.Fprintf(w, "                   %s\n", a.paint("2", "“"+shorten(r.Quote, 220)+"”"))
		}
	}
	for _, x := range res.Warnings {
		fmt.Fprintf(w, "\n  %s %s\n", a.paint("1;33", "!"), x)
	}
	if len(before) > 0 {
		fmt.Fprintf(w, "\n  %s You already applied to %s: %s\n", a.paint("1;33", "!"), p.Company, applied(before[0]))
	}
	if len(res.Notes) > 0 {
		fmt.Fprintf(w, "\nThe job doesn't say everything. You could ask:\n")
		for _, n := range res.Notes {
			fmt.Fprintf(w, "  - %s\n", n.Question)
		}
	}
	if why != "" && res.Verdict != verdict.Cant {
		fmt.Fprintf(w, "\nResume: %s, because %s.\n", cv, why)
	}
	if res.Quick && p.Status != posting.Closed && p.Text != "" {
		fmt.Fprintf(w, "\n%s\n", a.paint("2", "Quick check without AI: I can miss details in long sentences. For the full check, ask your agent to check this link."))
	}
	verb := "Saved as"
	if !isNew {
		verb = "Updated"
	}
	fmt.Fprintf(w, "%s\n", a.paint("2", fmt.Sprintf("%s job %d (%s).", verb, j.ID, strings.ToLower(j.Status))))
}

func shorten(s string, n int) string {
	r := []rune(strings.Join(strings.Fields(s), " "))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n]) + "…"
}

/* ---------- tracker ---------- */

func (a *App) tracker() (*store.Store, error) {
	dir, err := profile.Dir()
	if err != nil {
		return nil, err
	}
	return store.Open(dir, a.Now)
}

func (a *App) list(args []string) error {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	status, level, search := fs.String("status", "", ""), fs.String("verdict", "", ""), fs.String("search", "", "")
	lowest := fs.Int("min", 0, "")
	rest, err := parse(fs, args)
	if err != nil {
		return err
	}
	f := store.Filter{Search: strings.TrimSpace(*search + " " + strings.Join(rest, " ")), MinScore: *lowest}
	if *status != "" {
		if f.Status, err = store.Status(*status); err != nil {
			return usageError{err}
		}
	}
	if *level != "" {
		f.Verdict = strings.ReplaceAll(strings.ToLower(*level), "-", "_")
		if verdict.Level(f.Verdict).Label() == "" {
			return usageError{errors.New("--verdict is can_apply, ask_first or cant_apply")}
		}
	}
	st, err := a.tracker()
	if err != nil {
		return err
	}
	defer st.Close()
	jobs, err := st.List(f)
	if err != nil {
		return err
	}
	if a.json {
		out := []map[string]any{}
		for _, j := range jobs {
			out = append(out, map[string]any{"job": j.ID, "score": j.Score, "verdict": j.Verdict, "status": j.Status, "title": j.Title, "company": j.Company, "location": j.Location, "deadline": j.Deadline, "url": j.URL})
		}
		return a.write(out)
	}
	if len(jobs) == 0 {
		if f == (store.Filter{}) {
			fmt.Fprintln(a.Out, "No jobs yet. Try: jobproof check <link>")
		} else {
			fmt.Fprintln(a.Out, "No job fits.")
		}
		return nil
	}
	for _, j := range jobs {
		l := verdict.Level(j.Verdict)
		label := l.Label()
		if label == "" {
			label = "Not checked"
		}
		points := strconv.Itoa(j.Score)
		if j.Score == 0 && j.Verdict == "" {
			points = "–"
		}
		fmt.Fprintf(a.Out, "%5d  %3s  %s  %-14s  %s · %s\n", j.ID, points, a.paint(colors[l], fmt.Sprintf("%-11s", label)), j.Status, shorten(j.Title, 52), shorten(j.Company, 26))
	}
	fmt.Fprintf(a.Out, "%s\n", a.paint("2", fmt.Sprintf("%d jobs. Details: jobproof show <number>", len(jobs))))
	return nil
}

func (a *App) show(args []string) error {
	if len(args) != 1 {
		return usageError{errors.New("which job? Try: jobproof show 12")}
	}
	id, err := store.ID(args[0])
	if err != nil {
		return err
	}
	st, err := a.tracker()
	if err != nil {
		return err
	}
	defer st.Close()
	j, err := st.Get(id)
	if err != nil {
		return err
	}
	events, err := st.History(id)
	if err != nil {
		return err
	}
	links, err := st.Links(id)
	if err != nil {
		return err
	}
	var s saved
	_ = json.Unmarshal(j.Result, &s)
	if a.json {
		out := map[string]any{"job": j.ID, "title": j.Title, "company": j.Company, "location": j.Location, "status": j.Status, "applied_on": j.AppliedOn, "links": links, "notes": j.Notes, "posted_on": j.PostedOn, "deadline": j.Deadline, "checked_on": j.CheckedOn, "history": events}
		if s.Posting != nil {
			out["verdict"], out["rows"], out["ask_employer"], out["score"], out["resume"], out["quick"] = s.Verdict.Verdict, s.Verdict.Rows, s.Verdict.Notes, s.Score, s.Resume, s.Verdict.Quick
		}
		return a.write(out)
	}
	if s.Posting != nil {
		s.Posting.Text = j.Text
		a.print(j, false, s.Posting, s.Verdict, s.Score, s.Resume, s.WhyCV, nil)
	} else {
		where := ""
		if j.Location != "" {
			where = " · " + j.Location
		}
		fmt.Fprintf(a.Out, "\n%s · %s%s\n%s, not checked by jobproof yet\n", j.Title, j.Company, where, j.Status)
	}
	for _, l := range links {
		fmt.Fprintf(a.Out, "\n%s", l)
	}
	if j.Notes != "" {
		fmt.Fprintf(a.Out, "\n\nNotes:\n%s", j.Notes)
	}
	fmt.Fprintf(a.Out, "\n\nHistory:\n")
	for _, e := range events {
		fmt.Fprintf(a.Out, "  %s  %s  %s\n", day(e.At), e.What, strings.ReplaceAll(e.Detail, "_", " "))
	}
	return nil
}

func (a *App) set(args []string) error {
	fs := flag.NewFlagSet("set", flag.ContinueOnError)
	note, dry := fs.String("note", "", ""), fs.Bool("dry-run", false, "")
	rest, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(rest) < 2 {
		return usageError{errors.New("say which job and which status: jobproof set 12 applied")}
	}
	id, err := store.ID(rest[0])
	if err != nil {
		return err
	}
	status, err := store.Status(strings.Join(rest[1:], " "))
	if err != nil {
		return usageError{err}
	}
	st, err := a.tracker()
	if err != nil {
		return err
	}
	defer st.Close()
	j, err := st.Get(id)
	if err != nil {
		return err
	}
	say := fmt.Sprintf("Job %d, %s at %s: %s → %s", id, j.Title, j.Company, j.Status, status)
	if *note != "" {
		say += ", with the note " + strconv.Quote(*note)
	}
	if !*dry {
		if _, err := st.SetStatus(id, status, *note); err != nil {
			return err
		}
	}
	if a.json {
		return a.write(map[string]any{"understood": say + ".", "saved": !*dry})
	}
	if *dry {
		say = "Would change " + strings.ToLower(say[:1]) + say[1:]
	}
	fmt.Fprintln(a.Out, say+".")
	return nil
}

func (a *App) importFile(args []string) error {
	if len(args) != 1 {
		return usageError{errors.New("which file? Try: jobproof import career-hub-backup.json")}
	}
	b, err := a.input(args[0])
	if err != nil {
		return err
	}
	st, err := a.tracker()
	if err != nil {
		return err
	}
	defer st.Close()
	r, err := st.Import(b, source.Clean)
	if err != nil {
		return err
	}
	if a.json {
		return a.write(map[string]any{"added": r.Added, "already_there": r.Skipped, "problems": r.Problems})
	}
	fmt.Fprintf(a.Out, "Added %d jobs. %d were already there.\n", r.Added, r.Skipped)
	for _, p := range r.Problems {
		fmt.Fprintf(a.Out, "  ! %s\n", p)
	}
	return nil
}

func (a *App) export(args []string) error {
	fs := flag.NewFlagSet("export", flag.ContinueOnError)
	asCSV := fs.Bool("csv", false, "")
	if _, err := parse(fs, args); err != nil {
		return err
	}
	st, err := a.tracker()
	if err != nil {
		return err
	}
	defer st.Close()
	jobs, err := st.List(store.Filter{})
	if err != nil {
		return err
	}
	if !*asCSV {
		for _, j := range jobs {
			if j.History, err = st.History(j.ID); err != nil {
				return err
			}
		}
		if jobs == nil {
			jobs = []*store.Job{}
		}
		return a.write(map[string]any{"exported_at": a.Now().Format(time.RFC3339), "jobs": jobs})
	}
	w := csv.NewWriter(a.Out)
	_ = w.Write([]string{"job", "company", "title", "status", "verdict", "score", "resume", "location", "applied_on", "deadline", "posted_on", "url", "notes"})
	for _, j := range jobs {
		row := []string{strconv.FormatInt(j.ID, 10), j.Company, j.Title, j.Status, j.Verdict, strconv.Itoa(j.Score), j.Resume, j.Location, j.AppliedOn, j.Deadline, j.PostedOn, j.URL, j.Notes}
		for i, c := range row { // a cell that starts like a formula stays text
			if c != "" && strings.ContainsRune("=+-@", rune(c[0])) {
				row[i] = "'" + c
			}
		}
		_ = w.Write(row)
	}
	w.Flush()
	return w.Error()
}

func (a *App) skill(args []string) error {
	fs := flag.NewFlagSet("skill", flag.ContinueOnError)
	project := fs.Bool("project", false, "")
	rest, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(rest) == 0 {
		fmt.Fprint(a.Out, skill.Text)
		return nil
	}
	if rest[0] != "install" {
		return usageError{fmt.Errorf("skill doesn't know %q; try: jobproof skill install", rest[0])}
	}
	root, err := os.UserHomeDir()
	if *project {
		root, err = os.Getwd()
	}
	if err != nil {
		return err
	}
	files, err := skill.Install(root)
	if err != nil {
		return err
	}
	if a.json {
		return a.write(map[string]any{"installed": files})
	}
	fmt.Fprintf(a.Out, "Installed for Claude Code and for agents that read .agents/skills:\n  %s\n\nOpen your agent and say: check this job <link>\n", strings.Join(files, "\n  "))
	return nil
}

func day(at string) string {
	if len(at) > 10 {
		return at[:10]
	}
	return at
}

func upper(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	if !strings.HasSuffix(s, ".") && !strings.HasSuffix(s, "?") && !strings.HasSuffix(s, "\"") {
		s += "."
	}
	return strings.ToUpper(string(r[0])) + string([]rune(s)[1:])
}
