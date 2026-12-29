package browser

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
)

const untilPrinted = 20 * time.Second

// Print turns a page that jobproof made into a PDF.
func (b *Browser) Print(ctx context.Context, html string) ([]byte, error) {
	var failures []string
	for _, p := range b.programs {
		pdf, err := b.print(ctx, p.path, html)
		if err == nil {
			return pdf, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		failures = append(failures, p.name+" "+inWords(err))
	}
	return nil, errors.New(strings.Join(failures, ", and "))
}

func (b *Browser) print(ctx context.Context, path, html string) ([]byte, error) {
	ctx, stop := b.start(ctx, path)
	defer stop()
	if err := prepare(ctx); err != nil {
		return nil, fmt.Errorf("%w: %w", errStart, err)
	}
	ctx, cancel := context.WithTimeout(ctx, untilPrinted)
	defer cancel()
	tree, err := chromedp.Call(ctx, page.GetFrameTree, cdp.Empty{})
	if err != nil {
		return nil, err
	}
	if _, err := chromedp.Call(ctx, page.SetDocumentContent, page.SetDocumentContentParams{FrameID: tree.FrameTree.Frame.ID, HTML: html}); err != nil {
		return nil, err
	}
	printed, err := chromedp.Call(ctx, page.PrintToPDF, page.PrintToPDFParams{PreferCSSPageSize: new(true), GenerateTaggedPDF: new(true)})
	return printed.Data, err
}
