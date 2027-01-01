package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/document"
	"github.com/DalyChouikh/jobproof/internal/paper"
	"github.com/DalyChouikh/jobproof/internal/place"
	"github.com/DalyChouikh/jobproof/internal/posting"
	"github.com/DalyChouikh/jobproof/internal/profile"
	"github.com/DalyChouikh/jobproof/internal/resume"
	"github.com/DalyChouikh/jobproof/internal/store"
	"github.com/DalyChouikh/jobproof/internal/writing"
)

// Printer makes a PDF. It's nil on a computer without a browser that can.
type Printer interface {
	Print(ctx context.Context, html string) ([]byte, error)
}

// Made says where the files are. Without a PDF, NoPDF says why.
type Made struct {
	Word  string   `json:"word"`
	PDF   string   `json:"pdf,omitempty"`
	Pages int      `json:"pages,omitempty"`
	NoPDF string   `json:"no_pdf,omitempty"`
	Notes []string `json:"notes,omitempty"`
}

// Remarks are what the user should know before they send the file.
func (m *Made) Remarks() []string {
	if m.NoPDF == "" {
		return m.Notes
	}
	return append(slices.Clone(m.Notes), m.NoPDF)
}

const (
	letterFile = "letter"
	resumeFile = "resume"

	madeLetter    = "made a letter"
	madeResume    = "made a resume"
	removedLetter = "removed the letter file"
	removedResume = "removed the resume"
)

// OwnFile is a letter or a resume that jobproof made for this job.
type OwnFile struct{ store.File }

func (f *OwnFile) Name() string { return filepath.Base(f.Word) }

// Changed looks at the file again each time, because the user can have it open in Word.
func (f *OwnFile) Changed() bool {
	b, err := os.ReadFile(f.Word)
	return err == nil && sum(b) != f.Sum
}

const longestName = 120 // characters; Windows stops at 260 for the whole path

var notInNames = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]+`)

var (
	// ErrNoName comes back for a letter without a name to put under it.
	ErrNoName = errors.New("a letter needs your name")
	// ErrChanged comes back before the user's own changes in a file would be lost.
	ErrChanged = errors.New("you changed the Word file yourself")
)

// Unproven comes back for a headline or a summary that says more than the user's facts.
type Unproven struct{ Found []writing.Finding }

func (u *Unproven) Error() string {
	var why []string
	for _, f := range u.Found {
		why = append(why, f.Line())
	}
	return "the headline or the summary says something I can't prove: " + strings.Join(why, " ")
}

// own finds the files of this job that are still there.
func own(st *store.Store, job int64, kind string) (*OwnFile, error) {
	f, err := st.FileOf(job, kind)
	if f == nil || err != nil {
		return nil, err
	}
	if !exists(f.Word) && !exists(f.PDF) {
		return nil, nil
	}
	return &OwnFile{*f}, nil
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return path != "" && err == nil
}

func sum(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// Letter saves a cover letter as Word and PDF, in the place of an earlier one. Over says
// that the user's own changes may go.
func (d *Desk) Letter(ctx context.Context, c *Case, p *Piece, over bool) (*Made, error) {
	contact := c.Profile.Contact
	if contact.Name == "" {
		return nil, ErrNoName
	}
	if writing.Gap(p.Text) != "" {
		return nil, errors.New("the letter still has a gap: fill it or take it out first")
	}
	page := &paper.Page{Title: p.Subject, Author: contact.Name, Language: writing.Code(p.Order.Language)}
	page.Add(paper.Name, contact.Name)
	if reach := c.Profile.Reach(); reach != "" {
		page.Add(paper.Contact, reach)
	}
	page.Add(paper.Text, writing.Today(p.Order.Language, c.now))
	page.Add(paper.Strong, p.Subject)
	for _, paragraph := range strings.Split(strings.ReplaceAll(strings.TrimSpace(p.Text), "\r", ""), "\n\n") {
		if paragraph = strings.TrimSpace(paragraph); paragraph != "" {
			page.Add(paper.Text, paragraph)
		}
	}
	files, err := d.print(ctx, page)
	if err != nil {
		return nil, err
	}
	files.kind, files.did, files.title = letterFile, madeLetter, writing.LetterName(p.Order.Language)
	made, err := d.put(c, files, c.OwnLetter, over)
	if err == nil && made.Pages > 1 {
		made.Notes = append(made.Notes, fmt.Sprintf("It has %s, and a letter has one. Shorten it.", pagesInWords(made.Pages)))
	}
	return made, err
}

// Resume makes the resume for this job from the user's own lines, in the place of an
// earlier one. Over says that the user's own changes may go.
func (d *Desk) Resume(ctx context.Context, c *Case, choice resume.Choice, over bool) (*Made, error) {
	found, err := c.CheckTop(choice)
	if err != nil {
		return nil, err
	}
	if wrong := writing.Fixes(found); len(wrong) > 0 {
		return nil, &Unproven{wrong}
	}
	draft, err := c.Plan().Make(choice)
	if err != nil {
		return nil, err
	}
	most := choice.Pages
	if most == 0 {
		most = resume.MostPages
	}
	files, err := d.fit(ctx, draft, most)
	if err != nil {
		return nil, err
	}
	files.kind, files.did, files.title = resumeFile, madeResume, resume.Title(draft.Language)
	if files.with, err = json.Marshal(choice); err != nil {
		return nil, err
	}
	made, err := d.put(c, files, c.OwnResume, over)
	if err != nil {
		return nil, err
	}
	made.Notes = append(resumeNotes(made, draft, most, c.Language), made.Notes...)
	return made, nil
}

const (
	mayTry      = 1.04 // of the space, because the estimate is careful and the PDF is counted
	wordNeeds   = 0.97 // of the space, because only the PDF tells how many pages there are
	shorterEach = 0.05
	mostPrints  = 6
)

// fit prints, and takes more out while the PDF has too many pages.
func (d *Desk) fit(ctx context.Context, draft *resume.Draft, pages int) (*output, error) {
	room := float64(pages) * mayTry
	if d.Printer == nil {
		room = float64(pages) * wordNeeds
	}
	for n := 1; ; n++ {
		more := draft.Fit(room)
		files, err := d.print(ctx, draft.Page())
		if err != nil || files.pages <= pages || !more || n == mostPrints {
			return files, err
		}
		room = min(room, draft.Size()) - shorterEach*float64(pages)
	}
}

func resumeNotes(m *Made, draft *resume.Draft, most int, adLanguage string) []string {
	var out []string
	var gone []string
	entries, groups, lines := draft.LeftOut()
	for _, name := range entries {
		gone = append(gone, "“"+name+"”")
	}
	for _, name := range groups {
		gone = append(gone, "the skills under “"+name+"”")
	}
	switch {
	case lines == 1:
		gone = append(gone, "one line")
	case lines > 1:
		gone = append(gone, fmt.Sprintf("%d lines", lines))
	}
	if len(gone) > 0 {
		out = append(out, fmt.Sprintf("To stay on %s I left out what fits this job least: %s.", pagesInWords(most), place.Join(gone, "and")))
	}
	if m.Pages > most {
		out = append(out, fmt.Sprintf("It still has %s. Take out what fits this job least.", pagesInWords(m.Pages)))
	}
	if draft.Language != adLanguage {
		out = append(out, fmt.Sprintf("Your lines are in %s and the ad is in %s. I don't translate them, because a translation can change what you said.", draft.Language, adLanguage))
	}
	return out
}

func pagesInWords(n int) string {
	switch n {
	case 1:
		return "one page"
	case 2:
		return "two pages"
	}
	return fmt.Sprintf("%d pages", n)
}

// output is a file before it's on the disk.
type output struct {
	kind, did, title string
	word, pdf        []byte
	pages            int
	noPDF            string
	with             json.RawMessage
}

func (d *Desk) print(ctx context.Context, page *paper.Page) (*output, error) {
	word, err := page.Word()
	if err != nil {
		return nil, err
	}
	out := &output{word: word}
	if d.Printer == nil {
		out.noPDF = "I found no Chrome or Edge that can make a PDF. Open the Word file and save it as PDF there."
		return out, nil
	}
	pdf, err := d.Printer.Print(ctx, page.HTML())
	switch {
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case err != nil:
		out.noPDF = "I couldn't make a PDF: " + err.Error() + ". Open the Word file and save it as PDF there."
	default:
		out.pdf, out.pages = pdf, document.Pages(pdf)
	}
	return out, nil
}

// put writes the files, moves the earlier ones out of their way, and remembers them.
func (d *Desk) put(c *Case, files *output, before *OwnFile, over bool) (*Made, error) {
	if before != nil && before.Changed() && !over {
		return nil, ErrChanged
	}
	st, err := store.Open(d.Dir, d.Now)
	if err != nil {
		return nil, err
	}
	defer st.Close()
	old := &aside{}
	if before != nil {
		if err := old.move(before.Word, before.PDF); err != nil {
			return nil, err
		}
	}
	made, err := d.write(c.Profile, fileName(c.Profile.Contact.Name, files.title, posting.CompanyName(c.Posting.Company)), files)
	if err != nil {
		old.back()
		return nil, err
	}
	f := store.File{Kind: files.kind, Word: made.Word, PDF: made.PDF, Pages: made.Pages, Sum: sum(files.word), MadeWith: files.with}
	if err := st.SaveFile(c.Job.ID, &f); err != nil {
		_, _ = os.Remove(made.Word), os.Remove(made.PDF)
		old.back()
		return nil, err
	}
	old.drop()
	if files.kind == resumeFile {
		c.OwnResume = &OwnFile{f}
	} else {
		c.OwnLetter = &OwnFile{f}
	}
	return made, st.Record(c.Job.ID, files.did, filepath.Base(made.Word))
}

// write tries the user's folder, then the spare one, which jobproof keeps from then on.
func (d *Desk) write(p *profile.Profile, name string, files *output) (*Made, error) {
	first := d.folder(p)
	made, err := save(first, name, files)
	if err == nil {
		return made, nil
	}
	if d.Spare != "" && d.Spare != first {
		if made, again := save(d.Spare, name, files); again == nil {
			if p.Folder == "" {
				if err := d.keepFolder(d.Spare); err != nil {
					return nil, err
				}
				p.Folder = d.Spare
			}
			made.Notes = append(made.Notes, fmt.Sprintf("I can't write in %s, so the files are in %s. Windows can block programs that it doesn't know there. You can choose another folder in your profile.", first, d.Spare))
			return made, nil
		}
	}
	return nil, fmt.Errorf("I can't write in %s. Choose another folder in your profile, or with: jobproof settings --folder <path>. The computer said: %w", first, err)
}

func (d *Desk) folder(p *profile.Profile) string {
	if p.Folder != "" {
		return p.Folder
	}
	return d.Files
}

func save(folder, name string, files *output) (*Made, error) {
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return nil, err
	}
	base, err := freeName(folder, name)
	if err != nil {
		return nil, err
	}
	made := &Made{Word: base + ".docx", Pages: files.pages, NoPDF: files.noPDF}
	if err := os.WriteFile(made.Word, files.word, 0o600); err != nil {
		return nil, errors.Join(err, dropped(os.Remove(made.Word)))
	}
	if len(files.pdf) > 0 {
		made.PDF = base + ".pdf"
		if err := os.WriteFile(made.PDF, files.pdf, 0o600); err != nil {
			return nil, errors.Join(err, dropped(os.Remove(made.PDF)), os.Remove(made.Word))
		}
	}
	return made, nil
}

// dropped forgives a file that isn't there.
func dropped(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// aside keeps earlier files until the new ones are there.
type aside struct{ from []string }

const asideName = ".before"

func (a *aside) move(paths ...string) error {
	for _, path := range paths {
		if path == "" {
			continue
		}
		switch err := os.Rename(path, path+asideName); {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			a.back()
			return fmt.Errorf("I can't replace %s. If it's open in Word or in a PDF program, close it there and try again", filepath.Base(path))
		default:
			a.from = append(a.from, path)
		}
	}
	return nil
}

func (a *aside) back() {
	for _, path := range a.from {
		_ = os.Rename(path+asideName, path)
	}
	a.from = nil
}

func (a *aside) drop() {
	for _, path := range a.from {
		_ = os.Remove(path + asideName)
	}
	a.from = nil
}

// RemoveResume deletes the Word and the PDF file that were made for this job. Over says that
// the user's own changes may go.
func (d *Desk) RemoveResume(c *Case, over bool) error {
	err := d.removeFile(c, c.OwnResume, removedResume, over)
	if err == nil {
		c.OwnResume = nil
	}
	return err
}

func (d *Desk) RemoveLetter(c *Case, over bool) error {
	err := d.removeFile(c, c.OwnLetter, removedLetter, over)
	if err == nil {
		c.OwnLetter = nil
	}
	return err
}

func (d *Desk) removeFile(c *Case, f *OwnFile, did string, over bool) error {
	switch {
	case f == nil:
		return errors.New("there is no file for this job that I made")
	case f.Changed() && !over:
		return ErrChanged
	}
	old := &aside{}
	if err := old.move(f.Word, f.PDF); err != nil {
		return err
	}
	st, err := store.Open(d.Dir, d.Now)
	if err != nil {
		old.back()
		return err
	}
	defer st.Close()
	if err := st.ForgetFile(c.Job.ID, f.Kind); err != nil {
		old.back()
		return err
	}
	old.drop()
	return st.Record(c.Job.ID, did, f.Name())
}

// Folder is where the next files go.
func (d *Desk) Folder() (string, error) {
	p, err := profile.Load(d.Dir)
	if err != nil && !errors.Is(err, profile.ErrNone) {
		return "", err
	}
	return d.folder(p), nil
}

// ChooseFolder takes a folder that jobproof can write in. Without a path, the usual one is
// back.
func (d *Desk) ChooseFolder(path string) error {
	if path = strings.TrimSpace(path); path != "" {
		path = document.Clean(path)
		if err := writable(path); err != nil {
			return fmt.Errorf("I can't write in %s. The computer said: %w", path, err)
		}
	}
	return d.keepFolder(path)
}

func (d *Desk) keepFolder(path string) error {
	return d.change(func(p *profile.Profile) { p.Folder = path })
}

func writable(folder string) error {
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(folder, "jobproof-*.tmp")
	if err != nil {
		return err
	}
	return errors.Join(f.Close(), os.Remove(f.Name()))
}

func fileName(parts ...string) string {
	var out []string
	for _, p := range parts {
		p = strings.Trim(strings.Join(strings.Fields(notInNames.ReplaceAllString(p, " ")), " "), " .")
		if p != "" {
			out = append(out, p)
		}
	}
	name := []rune(strings.Join(out, " - "))
	return strings.TrimRight(string(name[:min(len(name), longestName)]), " .-")
}

// freeName never returns the name of a file that is there, because it can be for another
// job at the same company.
func freeName(folder, name string) (string, error) {
	const most = 1000
	for n := 1; n < most; n++ {
		base := filepath.Join(folder, name)
		if n > 1 {
			base += fmt.Sprintf(" (%d)", n)
		}
		if !exists(base+".docx") && !exists(base+".pdf") {
			return base, nil
		}
	}
	return "", fmt.Errorf("there are too many files called %q in %s", name, folder)
}
