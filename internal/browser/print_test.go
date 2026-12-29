package browser

import (
	"context"
	"strings"
	"testing"

	"github.com/DalyChouikh/jobproof/internal/document"
	"github.com/DalyChouikh/jobproof/internal/paper"
)

func TestPrint(t *testing.T) { everyBrowser(t, prints) }

func prints(t *testing.T, b *Browser) {
	p := &paper.Page{Title: "Resume, Sami Ben Ali", Language: "en", Dense: true}
	p.Add(paper.Name, "Sami Ben Ali")
	p.Add(paper.Contact, "sami@example.com · https://example.com/sami")
	p.Lines = append(p.Lines, paper.Line{Style: paper.Entry, Text: "Backend intern, Contoso", Right: "June 2026 to August 2026"})
	p.Add(paper.Bullet, "Built an API <in Go> for 12 warehouses & 3 shops")
	pdf, err := b.Print(context.Background(), p.HTML())
	if err != nil {
		t.Fatal(err)
	}
	text, links, err := document.PDF(strings.NewReader(string(pdf)), int64(len(pdf)))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Sami Ben Ali", "Backend intern, Contoso", "June 2026 to August 2026", "Built an API <in Go> for 12 warehouses & 3 shops"} {
		if !strings.Contains(text, want) {
			t.Errorf("the PDF has no %q:\n%s", want, text)
		}
	}
	if document.Pages(pdf) != 1 || len(links) != 2 {
		t.Errorf("%d pages, links %+v", document.Pages(pdf), links)
	}
}
