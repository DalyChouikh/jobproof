package cli

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"reflect"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/application"
	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/resume"
	"github.com/DalyChouikh/jobproof/internal/store"
	"github.com/DalyChouikh/jobproof/internal/when"
	"github.com/DalyChouikh/jobproof/internal/writing"
)

const (
	anAgent       = "your agent"
	doWithADraft  = "Write the text from these facts and rules, fill the form, and send it. In \"from\", name the facts that each sentence uses."
	askTheirWhy   = "Why do you want this job? One true reason, in your own words."
	askTheirWords = "What do you want to say, in your own words?"
)

type list []string

func (l *list) String() string     { return strings.Join(*l, ", ") }
func (l *list) Set(s string) error { *l = append(*l, s); return nil }

// openCase returns the desk and the job of the first argument.
func (a *App) openCase(rest []string, example string) (*application.Desk, *application.Case, error) {
	if len(rest) == 0 {
		return nil, nil, usageError{errors.New("which job? Try: jobproof " + example)}
	}
	id, err := store.ID(rest[0])
	if err != nil {
		return nil, nil, err
	}
	dir, err := profile.Dir()
	if err != nil {
		return nil, nil, err
	}
	d := &application.Desk{Dir: dir, Files: a.Files, Printer: a.Printer, Now: a.Now}
	c, err := d.Open(id)
	return d, c, err
}

// contactFlags save the name and address that go on letters and resumes.
func contactFlags(fs *flag.FlagSet) func(*application.Desk, *application.Case) error {
	name, reach := fs.String("name", "", ""), fs.String("reach", "", "")
	return func(d *application.Desk, c *application.Case) error {
		if *name == "" && *reach == "" {
			return nil
		}
		contact := &c.Profile.Contact
		if *name != "" {
			contact.Name = *name
		}
		if *reach != "" {
			contact.Reach = *reach
		}
		return d.SaveContact(*contact)
	}
}

func contactMissing(c *application.Case) error {
	now, found := c.Profile.Contact, c.Contact()
	var flags, guesses []string
	add := func(have, guess, name, example string) {
		if have != "" {
			return
		}
		if guess != "" {
			guesses, example = append(guesses, guess), guess
		}
		flags = append(flags, fmt.Sprintf("--%s %q", name, example))
	}
	add(now.Name, found.Name, "name", "Sami Ben Ali")
	add(now.Reach, found.Reach, "reach", "sami@example.com")
	if len(flags) == 0 {
		return nil
	}
	s := "tell me once what goes on your letters and resumes: add " + strings.Join(flags, " ")
	if len(guesses) > 0 {
		s += " (" + strings.Join(guesses, " and ") + " is what your resume says)"
	}
	return errors.New(s)
}

// request is one "write" command line.
type request struct {
	order              writing.Order // only what the user gave now
	text, draft, ai    string
	truths             list
	file, anew, remove bool
}

func (a *App) writeText(args []string) error {
	fs := flag.NewFlagSet("write", flag.ContinueOnError)
	saveContact := contactFlags(fs)
	var r request
	var questions, use list
	var limit, language, order string
	for name, value := range map[string]*string{"why": &r.order.Why, "say": &r.order.Own, "to": &r.order.To, "in": &language, "limit": &limit, "text": &r.text, "draft": &r.draft, "order": &order} {
		fs.StringVar(value, name, "", "")
	}
	for name, value := range map[string]*list{"question": &questions, "use": &use, "true": &r.truths} {
		fs.Var(value, name, "")
	}
	for name, value := range map[string]*bool{"file": &r.file, "new": &r.anew, "remove": &r.remove} {
		fs.BoolVar(value, name, false, "")
	}
	fs.BoolFunc("ai", "", func(s string) error { r.ai = s; return nil })
	rest, err := parse(fs, args)
	if err != nil {
		return err
	}
	if order != "" {
		if err := a.readOrder(order, &r.order); err != nil {
			return err
		}
	}
	if len(rest) > 1 {
		if r.order.Kind, err = writing.KindOf(strings.Join(rest[1:], "-")); err != nil {
			return usageError{err}
		}
	}
	if limit != "" {
		if r.order.Limit, err = writing.ParseLimit(limit); err != nil {
			return usageError{err}
		}
	}
	if r.order.Language, err = languageNamed(cmp.Or(language, r.order.Language)); err != nil {
		return usageError{err}
	}
	if r.file && r.order.Kind != writing.Letter {
		return usageError{errors.New("--file is for a letter. Copy the other texts from here")}
	}
	if len(use) > 0 {
		r.order.Use = use
	}
	switch {
	case len(questions) == 0:
	case r.order.Kind == writing.Question:
		r.order.Questions = questions
	default:
		r.order.Question = questions[0]
	}
	d, c, err := a.openCase(rest, "write 12 letter")
	if err != nil {
		return err
	}
	if err := saveContact(d, c); err != nil {
		return err
	}
	if len(rest) == 1 {
		return a.showTexts(c)
	}
	saved := c.Find(r.order)
	if r.remove {
		return a.removeText(d, saved)
	}
	p, err := a.piece(c, saved, r)
	if err != nil {
		return err
	}
	for _, words := range r.truths {
		p.Confirm(words)
	}
	if err := d.Save(c.Job.ID, p); err != nil {
		return err
	}
	var made *application.Made
	if r.file {
		if err := contactMissing(c); err != nil {
			return err
		}
		if made, err = d.Letter(context.Background(), c, p); err != nil {
			return err
		}
	}
	return a.reportText(c, p, made)
}

// readOrder takes the answers as data, for an agent that can't quote them in its shell.
func (a *App) readOrder(from string, o *writing.Order) error {
	b, err := a.input(from)
	if err != nil {
		return err
	}
	given := *o
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err := d.Decode(o); err != nil {
		return usageError{fmt.Errorf("I can't read these answers: %w", err)}
	}
	o.Confirmed = nil // only --true says that something is true
	*o = o.With(given)
	return nil
}

func (a *App) removeText(d *application.Desk, p *application.Piece) error {
	if p == nil {
		return errors.New("there is no such text")
	}
	if err := d.Remove(p); err != nil {
		return err
	}
	if a.json {
		return a.write(map[string]any{"removed": true})
	}
	fmt.Fprintln(a.Out, "Removed.")
	return nil
}

// piece returns the text that this command is about: the saved one, or a new one in its
// place.
func (a *App) piece(c *application.Case, saved *application.Piece, r request) (*application.Piece, error) {
	order := r.order
	if saved != nil {
		order = saved.Order.With(r.order)
	}
	if missing := order.Missing(); missing != "" && (order.Kind != writing.Question || len(c.Questions(order.Language)) == 0) {
		option := "--question"
		if order.Kind == writing.Thanks || order.Kind == writing.NewDate {
			option = "--say"
		}
		return nil, usageError{fmt.Errorf("I need %s: add %s \"…\"", missing, option)}
	}
	if r.text != "" {
		b, err := a.input(r.text)
		if err != nil {
			return nil, err
		}
		return c.Rewrite(saved, order, string(b))
	}
	changed := saved != nil && !reflect.DeepEqual(order, saved.Order)
	if saved != nil && !changed && !r.anew && r.ai == "" && r.draft == "" {
		return saved, nil
	}
	if c.Replaces(order) != nil && !r.anew {
		return nil, errors.New("you have this text already. Add --new to replace it, or --text <file> to change it")
	}
	p, err := a.newPiece(c, order, r)
	if err == nil && saved != nil {
		p.ID = saved.ID
	}
	return p, err
}

func (a *App) newPiece(c *application.Case, order writing.Order, r request) (*application.Piece, error) {
	switch {
	case r.draft != "":
		b, err := a.input(r.draft)
		if err != nil {
			return nil, err
		}
		d, err := writing.ParseDraft(b)
		if err != nil {
			return nil, err
		}
		return c.Judge(order, d, anAgent)
	case r.ai != "":
		return a.draftBy(c, order, r.ai)
	}
	return c.Start(order)
}

func languageNamed(s string) (string, error) {
	if s == "" {
		return "", nil
	}
	for _, l := range writing.Languages {
		if strings.EqualFold(l, s) || strings.EqualFold(writing.Code(l), s) {
			return l, nil
		}
	}
	return "", fmt.Errorf("I can't write in %q yet; use one of: %s", s, strings.Join(writing.Languages, ", "))
}

func (a *App) draftBy(c *application.Case, o writing.Order, id string) (*application.Piece, error) {
	if o.Kind.Ready() {
		return nil, usageError{errors.New("this email needs no AI. Run the same command without --ai")}
	}
	if id == flagWithoutValue {
		id = c.Profile.AI.Use
	}
	by, err := check.Choose(a.Agents, id)
	if err != nil {
		return nil, err
	}
	a.showProgress(by.Name() + " is writing a first draft…")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	p, err := c.Draft(ctx, o, by)
	a.showProgress("")
	if err != nil && ctx.Err() != nil {
		return nil, errors.New("stopped")
	}
	return p, err
}

func (a *App) showTexts(c *application.Case) error {
	if a.json {
		texts := []map[string]any{}
		for i := range c.Pieces {
			p := &c.Pieces[i]
			found, _ := c.Check(p)
			t := map[string]any{"kind": p.Order.Kind, "saved_on": p.Day(), "to_fix": writing.ToFix(found)}
			if p.Order.Question != "" {
				t["question"] = p.Order.Question
			}
			texts = append(texts, t)
		}
		can := []map[string]any{}
		for _, k := range writing.Kinds {
			can = append(can, map[string]any{"kind": k, "is": k.Label()})
		}
		return a.write(map[string]any{
			"job": c.Job.ID, "title": c.Posting.Title, "company": c.Posting.Company, "resume": resumeData(c),
			"now": append([]application.Suggestion{}, c.Suggestions...), "texts": texts, "can_write": can, "questions_to_ask": append([]string{}, c.Questions(c.Language)...),
		})
	}
	fmt.Fprintf(a.Out, "\n%s\n\n%s\n", joinFilled(c.Posting.Title, c.Posting.Company), "Resume: "+c.Need.Why)
	switch m := c.OwnResume; {
	case m != nil:
		fmt.Fprintf(a.Out, "You made one for this job on %s: %s\n", when.InWords(m.Day()), m.Detail)
	case c.Need.Needed:
		fmt.Fprintf(a.Out, "  jobproof resume %d\n", c.Job.ID)
	}
	for _, s := range c.Suggestions {
		fmt.Fprintf(a.Out, "\n%s %s. %s\n  jobproof write %d %s\n", a.paint(warning, "→"), s.Kind.Label(), s.Why, c.Job.ID, s.Kind)
	}
	if len(c.Pieces) > 0 {
		fmt.Fprint(a.Out, "\nYou have:\n")
		for i := range c.Pieces {
			p := &c.Pieces[i]
			about := ""
			if p.Order.Question != "" {
				about = " “" + shorten(p.Order.Question, 60) + "”"
			}
			fmt.Fprintf(a.Out, "  ✓ %s%s, %s\n", p.Order.Kind, about, when.InWords(p.Day()))
		}
	}
	fmt.Fprint(a.Out, "\nYou can write:\n")
	for _, k := range writing.Kinds {
		fmt.Fprintf(a.Out, "  jobproof write %d %-12s %s\n", c.Job.ID, k, a.paint(dim, k.Label()))
	}
	return nil
}

func (a *App) reportText(c *application.Case, p *application.Piece, made *application.Made) error {
	b, err := c.Brief(p.Order)
	if err != nil {
		return err
	}
	found, err := c.Check(p)
	if err != nil {
		return err
	}
	var fix, advice []writing.Finding
	for _, f := range found {
		if f.Fix {
			fix = append(fix, f)
		} else {
			advice = append(advice, f)
		}
	}
	if !a.json {
		a.printText(b, p, made, fix, advice)
		return nil
	}
	out := map[string]any{
		"job": c.Job.ID, "company": b.Company, "kind": p.Order.Kind, "language": b.Order.Language, "text": p.Text, "saved": true,
		"to_fix": append([]writing.Finding{}, fix...), "tips": b.Tips,
	}
	if p.Subject != "" {
		out["subject"] = p.Subject
	}
	if len(advice) > 0 {
		out["advice"] = advice
	}
	if len(b.Gaps) > 0 {
		out["skills_the_user_lacks"] = b.Gaps
	}
	if len(p.Proofs) > 0 {
		out["proofs"] = p.Proofs
	}
	if made != nil {
		out["files"] = made
	}
	if ask := toAsk(p.Order); ask != "" {
		out["ask_user"] = ask
	}
	if writing.Gap(p.Text) != "" && len(p.Proofs) == 0 && !p.Order.Kind.Ready() {
		out["next_step"] = map[string]any{
			"do": doWithADraft, "send": fmt.Sprintf("jobproof write %d %s%s --draft - --json", c.Job.ID, p.Order.Kind, questionFlag(p.Order)),
			"form": json.RawMessage(writing.Form), "facts": b.Facts, "their_words": append([]writing.Fact{}, b.Own()...), "rules": b.Rules(), "ad": b.Ad(),
		}
	}
	return a.write(out)
}

// toAsk is what only the user knows, and what makes the text theirs.
func toAsk(o writing.Order) string {
	switch {
	case o.Kind == writing.Letter && o.Why == "":
		return askTheirWhy
	case (o.Kind == writing.Answer || o.Kind == writing.Email) && o.Own == "":
		return askTheirWords
	}
	return ""
}

func questionFlag(o writing.Order) string {
	if o.Question == "" {
		return ""
	}
	return fmt.Sprintf(" --question %q", o.Question)
}

func (a *App) printText(b *writing.Brief, p *application.Piece, made *application.Made, fix, advice []writing.Finding) {
	w := a.Out
	if p.Subject != "" {
		fmt.Fprintf(w, "\n%s %s\n", a.paint(dim, "Subject:"), p.Subject)
	}
	fmt.Fprintf(w, "\n%s\n", p.Text)
	if len(fix) > 0 {
		fmt.Fprint(w, "\nFix this before it goes out:\n")
	}
	for _, f := range fix {
		fmt.Fprintf(w, "  %s %s\n", a.paint(colors["cant_apply"], "!"), findingLine(f))
	}
	if len(advice) > 0 {
		fmt.Fprint(w, "\nThe guides would change this:\n")
	}
	for _, f := range advice {
		fmt.Fprintf(w, "  · %s (%s)\n", findingLine(f), f.Guide)
	}
	if len(b.Gaps) > 0 && !p.Order.Kind.Ready() {
		fmt.Fprintf(w, "\nThe ad also names %s, which you don't have. They may ask about it.\n", strings.Join(b.Gaps, ", "))
	}
	if len(b.Tips) > 0 {
		fmt.Fprint(w, "\nTips:\n")
	}
	for _, t := range b.Tips {
		fmt.Fprintf(w, "  · %s %s\n", t.Say, a.paint(dim, "("+t.Guide+")"))
	}
	a.printFiles(made)
	fmt.Fprintf(w, "\n%s\n", a.paint(dim, "Saved. I never send anything: copy it and send it yourself."))
}

func findingLine(f writing.Finding) string {
	if f.Words == "" {
		return f.Why
	}
	return "“" + shorten(f.Words, 60) + "”: " + f.Why
}

func (a *App) printFiles(m *application.Made) {
	if m == nil {
		return
	}
	fmt.Fprint(a.Out, "\n")
	for _, path := range []string{m.PDF, m.Word} {
		if path != "" {
			fmt.Fprintf(a.Out, "%s %s\n", a.paint(colors["can_apply"], "✓"), path)
		}
	}
	for _, n := range m.Notes() {
		fmt.Fprintf(a.Out, "%s %s\n", a.paint(warning, "!"), n)
	}
}

func (a *App) resume(args []string) error {
	fs := flag.NewFlagSet("resume", flag.ContinueOnError)
	saveContact := contactFlags(fs)
	var use, skills list
	fs.Var(&use, "use", "")
	fs.Var(&skills, "skill", "")
	makeIt := fs.Bool("make", false, "")
	rest, err := parse(fs, args)
	if err != nil {
		return err
	}
	d, c, err := a.openCase(rest, "resume 12")
	if err != nil {
		return err
	}
	if err := saveContact(d, c); err != nil {
		return err
	}
	best := resume.Suggest(c.Profile, c.Score)
	if !*makeIt {
		return a.showResume(c, best)
	}
	if err := contactMissing(c); err != nil {
		return err
	}
	choice := best
	if len(use) > 0 {
		choice.Entries = use
	}
	if len(skills) > 0 {
		choice.Skills = skills
	}
	made, err := d.Resume(context.Background(), c, choice)
	if err != nil {
		return err
	}
	if a.json {
		return a.write(map[string]any{"job": c.Job.ID, "files": made, "used": choice})
	}
	a.printFiles(made)
	fmt.Fprintln(a.Out, "Every line is your own. Change the Word file as you like.")
	return nil
}

func resumeData(c *application.Case) map[string]any {
	n := c.Need
	out := map[string]any{"new_one_helps": n.Needed && c.OwnResume == nil, "why": n.Why}
	if n.Send != "" {
		out["send"], out["path"] = n.Send, c.ResumePath
	}
	if len(n.Absent) > 0 {
		out["leaves_out"] = n.Absent
	}
	if m := c.OwnResume; m != nil {
		out["made_for_this_job"] = map[string]string{"file": m.Detail, "on": m.Day()}
	}
	return out
}

func (a *App) showResume(c *application.Case, best resume.Choice) error {
	if a.json {
		entries := []map[string]any{}
		for _, p := range c.Proofs() {
			entries = append(entries, map[string]any{"name": p.Name(), "kind": p.Kind, "dates": p.Dates(), "shows": append([]string{}, p.Skills...)})
		}
		return a.write(map[string]any{"job": c.Job.ID, "resume": resumeData(c), "entries": entries, "suggested": best, "make": fmt.Sprintf("jobproof resume %d --make --json", c.Job.ID)})
	}
	fmt.Fprintf(a.Out, "\n%s\n", c.Need.Why)
	if !c.Need.Needed {
		fmt.Fprintf(a.Out, "Send this one: %s\n", c.ResumePath)
	}
	fmt.Fprint(a.Out, "\nA resume for this job would have:\n")
	for _, name := range best.Entries {
		fmt.Fprintf(a.Out, "  · %s\n", name)
	}
	fmt.Fprintf(a.Out, "  · Skills: %s\n\nTo make it: jobproof resume %d --make\n%s\n", strings.Join(best.Skills, ", "), c.Job.ID,
		a.paint(dim, "Your own choice: --use \"<name>\" for each entry and --skill <skill> for each skill."))
	return nil
}
