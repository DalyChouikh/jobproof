// Package browser shows a page in the Chrome, Edge or similar browser that the user
// already has, out of sight and with an empty profile, and returns what it shows.
package browser

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"sync"
	"time"

	cdpbrowser "github.com/chromedp/cdproto/browser"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
)

const (
	fewestLettersOfAPage = 300
	glance               = 200 * time.Millisecond
)

// patience says how long a page gets.
type patience struct {
	untilStarted        time.Duration
	quiet               time.Duration
	quietWhenEmpty      time.Duration
	untilNoiseIsIgnored time.Duration
	total               time.Duration
}

var usual = patience{untilStarted: 15 * time.Second, quiet: 700 * time.Millisecond, quietWhenEmpty: 3 * time.Second, untilNoiseIsIgnored: 9 * time.Second, total: 25 * time.Second}

type Browser struct {
	paths    []string
	patience patience
	options  []chromedp.ExecAllocatorOption
}

// Find returns nil when the computer has no browser that jobproof can use.
func Find() *Browser {
	if runsWithoutSandbox() {
		return nil
	}
	if paths := installed(); len(paths) > 0 {
		return &Browser{paths: paths, patience: usual}
	}
	return nil
}

var errNoStart = errors.New("the browser didn't start")

// Open returns the address that the page ended up at, and its content as HTML.
func (b *Browser) Open(ctx context.Context, link string) (address, content string, err error) {
	for _, path := range b.paths {
		address, content, err = b.open(ctx, path, link)
		if !errors.Is(err, errNoStart) || ctx.Err() != nil {
			break
		}
	}
	return address, content, err
}

func (b *Browser) open(ctx context.Context, path, link string) (address, content string, err error) {
	ctx, cancel := context.WithTimeout(ctx, b.patience.untilStarted+b.patience.total)
	defer cancel()
	options := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.ExecPath(path),
		chromedp.StartTimeout(b.patience.untilStarted),
		chromedp.Flag("blink-settings", "imagesEnabled=false"),
		chromedp.Flag("host-rules", "MAP linkedin.com ~NOTFOUND, MAP *.linkedin.com ~NOTFOUND, MAP lnkd.in ~NOTFOUND"),
	)
	ctx, stop := chromedp.NewExecAllocator(ctx, append(options, b.options...)...)
	defer stop()
	silent := func(string, ...any) {}
	ctx, closeTab := chromedp.NewContext(ctx, chromedp.WithLogf(silent), chromedp.WithErrorf(silent))
	defer closeTab()

	if err := prepare(ctx); err != nil {
		return "", "", fmt.Errorf("%w: %w", errNoStart, err)
	}
	var t traffic
	if err := chromedp.Listen(ctx, t.note); err != nil {
		return "", "", err
	}
	went, err := chromedp.Call(ctx, page.Navigate, page.NavigateParams{URL: link})
	if err != nil {
		return "", "", err
	}
	if went.ErrorText != "" {
		return "", "", fmt.Errorf("the page didn't load: %s", went.ErrorText)
	}
	if err := b.patience.settle(ctx, &t); err != nil {
		return "", "", err
	}
	shown, err := chromedp.Run(ctx, chromedp.Evaluate[struct{ Address, Content string }](contentScript))
	return shown.Address, shown.Content, err
}

var (
	//go:embed glance.js
	glanceScript string
	//go:embed content.js
	contentScript string
)

const noDialogs = "window.alert = window.confirm = window.prompt = window.print = () => null"

func prepare(ctx context.Context) error {
	if _, err := chromedp.Call(ctx, page.AddScriptToEvaluateOnNewDocument, page.AddScriptToEvaluateOnNewDocumentParams{Source: noDialogs}); err != nil {
		return err
	}
	if err := refuseLinkedIn(ctx); err != nil {
		return err
	}
	_, err := chromedp.CallBrowser(ctx, cdpbrowser.SetDownloadBehavior, cdpbrowser.SetDownloadBehaviorParams{Behavior: cdpbrowser.SetDownloadBehaviorBehaviorDeny})
	return err
}

func refuseLinkedIn(ctx context.Context) error {
	refuse := func(event any) {
		if stopped, ok := event.(*fetch.EventRequestPaused); ok {
			go func() {
				_, _ = chromedp.CallBrowser(ctx, fetch.FailRequest, fetch.FailRequestParams{RequestID: stopped.RequestID, ErrorReason: network.ErrorReasonBlockedByClient})
			}()
		}
	}
	if err := chromedp.ListenBrowser(ctx, refuse); err != nil {
		return err
	}
	_, err := chromedp.CallBrowser(ctx, fetch.Enable, fetch.EnableParams{Patterns: []*fetch.RequestPattern{
		{URLPattern: "*://linkedin.com/*"}, {URLPattern: "*://*.linkedin.com/*"}, {URLPattern: "*://lnkd.in/*"},
	}})
	return err
}

// settle waits until the page has shown its text. A page that never rests is read
// as it stands when the time is up.
func (p patience) settle(ctx context.Context, t *traffic) error {
	start := time.Now()
	changed, last := start, -1
	tick := time.NewTicker(glance)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case now := <-tick.C:
			look, cancel := context.WithTimeout(ctx, p.untilNoiseIsIgnored)
			seen, err := chromedp.Run(look, chromedp.Evaluate[struct {
				Loaded bool
				Text   int
			}](glanceScript))
			cancel()
			if err != nil {
				seen.Loaded = false // the page is moving on to another address
			}
			if seen.Text != last {
				last, changed = seen.Text, now
			}
			still, spent := now.Sub(changed), now.Sub(start)
			calm := seen.Loaded && t.calm(now, p.quiet) || spent > p.untilNoiseIsIgnored
			wait := p.quiet
			if seen.Text < fewestLettersOfAPage {
				wait = p.quietWhenEmpty
			}
			if calm && still >= wait || spent > p.total {
				return nil
			}
		}
	}
}

// traffic follows the downloads that can bring text to the page.
type traffic struct {
	mu   sync.Mutex
	open map[network.RequestID]bool
	last time.Time
}

func (t *traffic) note(event any) {
	t.mu.Lock()
	defer t.mu.Unlock()
	switch e := event.(type) {
	case *network.EventRequestWillBeSent:
		switch e.Type {
		case network.ResourceTypeDocument, network.ResourceTypeScript, network.ResourceTypeXHR, network.ResourceTypeFetch:
			if t.open == nil {
				t.open = map[network.RequestID]bool{}
			}
			t.open[e.RequestID], t.last = true, time.Now()
		}
	case *network.EventLoadingFinished:
		t.done(e.RequestID)
	case *network.EventLoadingFailed:
		t.done(e.RequestID)
	}
}

func (t *traffic) done(id network.RequestID) {
	if t.open[id] {
		delete(t.open, id)
		t.last = time.Now()
	}
}

func (t *traffic) calm(now time.Time, quiet time.Duration) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.open) == 0 && now.Sub(t.last) >= quiet
}
