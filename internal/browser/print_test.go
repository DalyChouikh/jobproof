package browser

import (
	"bytes"
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DalyChouikh/jobproof/internal/career"
	"github.com/DalyChouikh/jobproof/internal/document"
	"github.com/DalyChouikh/jobproof/internal/link"
	"github.com/DalyChouikh/jobproof/internal/paper"
)

func TestPrint(t *testing.T) { everyBrowser(t, prints) }

// prints makes a resume, and reads it back the way the user's own files are read.
func prints(t *testing.T, b *Browser) {
	p := &paper.Page{Title: "Resume, Sami Ben Ali", Language: "en", Room: paper.Close}
	p.Add(paper.Name, "Sami Ben Ali")
	p.Add(paper.Headline, "Backend Developer | Go, PostgreSQL")
	p.Add(paper.Contact, "sami@example.com · https://example.com/sami")
	p.Add(paper.Heading, "Work Experience")
	p.Add(paper.Entry, "Backend Intern")
	p.Add(paper.Detail, "Contoso | Tunis, Tunisia | Jun 2026 – Aug 2026")
	p.Add(paper.Bullet, "Built an API <in Go> for 12 warehouses & 3 shops")
	p.Add(paper.Heading, "Certifications")
	const proof = "https://example.com/proof/42"
	p.Lines = append(p.Lines, paper.Line{Style: paper.Entry, Text: "Cloud Basics", Links: []link.Link{{Words: "Cloud Basics", URL: proof}}})
	p.Add(paper.Detail, "Fabrikam | May 2026")
	pdf, err := b.Print(context.Background(), p.HTML())
	if err != nil {
		t.Fatal(err)
	}
	text, links, err := document.PDF(bytes.NewReader(pdf), int64(len(pdf)))
	if err != nil {
		t.Fatal(err)
	}
	if document.Pages(pdf) != 1 || len(links) != 3 {
		t.Errorf("%d pages, links %+v", document.Pages(pdf), links)
	}
	last := 0
	for _, want := range []string{"Sami Ben Ali", "Backend Developer | Go, PostgreSQL", "sami@example.com", "Work Experience", "Backend Intern", "Contoso", "• Built an API <in Go> for 12 warehouses & 3 shops", "Certifications", "Cloud Basics", "May 2026"} {
		at := strings.Index(text, want)
		if at < last {
			t.Errorf("%q isn't in its place:\n%s", want, text)
		}
		last = max(last, at)
	}
	found := career.Read("made.pdf", text, links, time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC))
	if !slices.ContainsFunc(found.Entries, func(e career.Entry) bool {
		return e.Kind == career.Job && strings.HasPrefix(e.Title, "Backend Intern") && e.From == "2026-06" && e.To == "2026-08"
	}) {
		t.Errorf("the job is lost: %+v", found.Entries)
	}
	i := slices.IndexFunc(found.Entries, func(e career.Entry) bool { return e.Kind == career.Certificate })
	if i < 0 || !slices.ContainsFunc(found.Entries[i].Links, func(l link.Link) bool { return l.URL == proof }) {
		t.Errorf("the certificate or its link is lost: %+v", found.Entries)
	}
}
