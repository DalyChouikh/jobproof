package application

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/DalyChouikh/jobproof/internal/document"
	"github.com/DalyChouikh/jobproof/internal/paper"
	"github.com/DalyChouikh/jobproof/internal/posting"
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
	Word  string `json:"word"`
	PDF   string `json:"pdf,omitempty"`
	Pages int    `json:"pages,omitempty"`
	NoPDF string `json:"no_pdf,omitempty"`
	Note  string `json:"note,omitempty"`
}

// Notes are what the user should know before they send the file.
func (m *Made) Notes() []string {
	var out []string
	if m.Pages > 1 {
		out = append(out, fmt.Sprintf("It has %d pages. One page is best for a student, and two is the most. Take out what fits this job least.", m.Pages))
	}
	for _, s := range []string{m.Note, m.NoPDF} {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

const (
	madeLetter = "made a letter"
	madeResume = "made a resume"
)

const longestName = 120 // characters; Windows stops at 260 for the whole path

var notInNames = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]+`)

// ErrNoName comes back for a letter without a name to put under it.
var ErrNoName = errors.New("a letter needs your name")

// Letter saves a cover letter as Word and PDF.
func (d *Desk) Letter(ctx context.Context, c *Case, p *Piece) (*Made, error) {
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
	return d.put(ctx, page, c, madeLetter, writing.LetterName(p.Order.Language))
}

// Resume makes a resume for this job from the user's own lines.
func (d *Desk) Resume(ctx context.Context, c *Case, choice resume.Choice) (*Made, error) {
	page, language, err := resume.Page(c.Profile, choice)
	if err != nil {
		return nil, err
	}
	made, err := d.put(ctx, page, c, madeResume, resume.Title(language))
	if err == nil && language != c.Language {
		made.Note = fmt.Sprintf("Your lines are in %s and the ad is in %s. I don't translate them, because a translation can change what you said.", language, c.Language)
	}
	return made, err
}

func (d *Desk) put(ctx context.Context, page *paper.Page, c *Case, did, title string) (*Made, error) {
	made, err := d.files(ctx, page, fileName(c.Profile.Contact.Name, title, posting.CompanyName(c.Posting.Company)))
	if err != nil {
		return nil, err
	}
	st, err := store.Open(d.Dir, d.Now)
	if err != nil {
		return nil, err
	}
	defer st.Close()
	return made, st.Record(c.Job.ID, did, filepath.Base(made.Word))
}

func (d *Desk) files(ctx context.Context, page *paper.Page, name string) (*Made, error) {
	word, err := page.Word()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(d.Files, 0o755); err != nil {
		return nil, err
	}
	base, err := freeName(d.Files, name)
	if err != nil {
		return nil, err
	}
	made := &Made{Word: base + ".docx"}
	if err := os.WriteFile(made.Word, word, 0o600); err != nil {
		return nil, err
	}
	if d.Printer == nil {
		made.NoPDF = "I found no Chrome or Edge that can make a PDF. Open the Word file and save it as PDF there."
		return made, nil
	}
	pdf, err := d.Printer.Print(ctx, page.HTML())
	if ctx.Err() != nil {
		return nil, errors.Join(ctx.Err(), os.Remove(made.Word))
	}
	if err == nil {
		err = os.WriteFile(base+".pdf", pdf, 0o600)
	}
	if err != nil {
		made.NoPDF = "I couldn't make a PDF: " + err.Error() + ". Open the Word file and save it as PDF there."
		return made, nil
	}
	made.PDF, made.Pages = base+".pdf", document.Pages(pdf)
	return made, nil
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

// freeName never returns the name of a file that is there, because the user may have
// changed it by hand.
func freeName(folder, name string) (string, error) {
	const most = 1000
	for n := 1; n < most; n++ {
		base := filepath.Join(folder, name)
		if n > 1 {
			base += fmt.Sprintf(" (%d)", n)
		}
		taken := false
		for _, ext := range []string{".docx", ".pdf"} {
			_, err := os.Stat(base + ext)
			taken = taken || !errors.Is(err, fs.ErrNotExist)
		}
		if !taken {
			return base, nil
		}
	}
	return "", fmt.Errorf("there are too many files called %q in %s", name, folder)
}
