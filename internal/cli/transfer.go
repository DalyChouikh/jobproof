package cli

import (
	"encoding/csv"
	"errors"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/DalyChouikh/jobproof/internal/skill"
	"github.com/DalyChouikh/jobproof/internal/source"
	"github.com/DalyChouikh/jobproof/internal/store"
)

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
	if *asCSV {
		return a.writeCSV(jobs)
	}
	for _, j := range jobs {
		if j.History, err = st.History(j.ID); err != nil {
			return err
		}
		if j.Texts, err = st.Texts(j.ID); err != nil {
			return err
		}
	}
	if jobs == nil {
		jobs = []*store.Job{}
	}
	return a.write(map[string]any{"exported_at": a.Now().Format(time.RFC3339), "jobs": jobs})
}

func (a *App) writeCSV(jobs []*store.Job) error {
	w := csv.NewWriter(a.Out)
	_ = w.Write([]string{"job", "company", "title", "status", "verdict", "score", "resume", "location", "applied_on", "deadline", "posted_on", "url", "notes"})
	for _, j := range jobs {
		row := []string{strconv.FormatInt(j.ID, 10), j.Company, j.Title, j.Status, j.Verdict, strconv.Itoa(j.Score), j.Resume, j.Location, j.AppliedOn, j.Deadline, j.PostedOn, j.URL, j.Notes}
		for i := range row {
			row[i] = withoutFormula(row[i])
		}
		_ = w.Write(row)
	}
	w.Flush()
	return w.Error()
}

// withoutFormula keeps a spreadsheet from running text that came from a job page.
func withoutFormula(cell string) string {
	if cell != "" && strings.ContainsRune("=+-@", rune(cell[0])) {
		return "'" + cell
	}
	return cell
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
