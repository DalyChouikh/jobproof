// Package browser shows a page in the Chrome, Edge or similar browser that the user
// already has, out of sight and with an empty profile, and returns what it shows.
package browser

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"regexp"
	"strings"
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
	untilAnswered       time.Duration
	quiet               time.Duration
	quietWhenEmpty      time.Duration
	untilNoiseIsIgnored time.Duration
	untilRead           time.Duration
	total               time.Duration
}

var usual = patience{untilStarted: 30 * time.Second, untilAnswered: 20 * time.Second, quiet: 700 * time.Millisecond, quietWhenEmpty: 3 * time.Second, untilNoiseIsIgnored: 9 * time.Second, untilRead: 9 * time.Second, total: 25 * time.Second}

type Browser struct {
	programs []program
	patience patience
	options  []chromedp.ExecAllocatorOption
}

// Find returns nil when the computer has no browser that jobproof can use.
func Find() *Browser {
	if runsWithoutSandbox() {
		return nil
	}
	if programs := installed(); len(programs) > 0 {
		return &Browser{programs: programs, patience: usual}
	}
	return nil
}

// Open returns the address that the page ended up at, and its content as HTML. Its
// error says in plain words what each browser did.
func (b *Browser) Open(ctx context.Context, link string) (address, content string, err error) {
	var failures []string
	for _, p := range b.programs {
		address, content, err := b.open(ctx, p.path, link)
		if err == nil {
			return address, content, nil
		}
		if ctx.Err() != nil {
			return "", "", ctx.Err()
		}
		failures = append(failures, p.name+" "+inWords(err))
		if errors.Is(err, errPage) {
			break
		}
	}
	return "", "", errors.New(strings.Join(failures, ", and "))
}

var (
	errStart = errors.New("didn't start")
	errPage  = errors.New("couldn't load the page")
)

const longestDetail = 160

var logPrefix = regexp.MustCompile(`^\[[^\]]*\] ?`)

func inWords(err error) string {
	starting, late := errors.Is(err, errStart), errors.Is(err, chromedp.ErrStartTimeout) || errors.Is(err, context.DeadlineExceeded)
	switch {
	case starting && late:
		return "took too long to start"
	case late:
		return "took too long to show the page"
	case errors.Is(err, errPage):
		return err.Error()
	}
	said := strings.Join(strings.Fields(err.Error()), " ")
	if !starting {
		return "stopped while it opened the page (" + shortened(said) + ")"
	}
	said = strings.TrimPrefix(said, errStart.Error()+": ")
	if printed, exited := strings.CutPrefix(said, "chrome failed to start:"); exited {
		said = logPrefix.ReplaceAllString(strings.TrimSpace(printed), "")
	}
	switch {
	case said != "":
		return fmt.Sprintf("%s (%s)", errStart, shortened(said))
	case asAdministrator():
		return "closed itself right after it started. That can happen when jobproof runs as administrator, so try it in a normal window"
	}
	return "closed itself right after it started, without a reason"
}

func shortened(s string) string {
	if letters := []rune(s); len(letters) > longestDetail {
		return string(letters[:longestDetail]) + "…"
	}
	return s
}

// start opens an empty tab in a new browser. Stop closes both.
func (b *Browser) start(ctx context.Context, path string) (tab context.Context, stop func()) {
	options := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.ExecPath(path),
		chromedp.StartTimeout(b.patience.untilStarted),
		// Edge can restart itself on Windows, and jobproof has no connection to the new copy.
		chromedp.Flag("edge-skip-compat-layer-relaunch", true),
		chromedp.Flag("blink-settings", "imagesEnabled=false"),
		chromedp.Flag("host-rules", "MAP linkedin.com ~NOTFOUND, MAP *.linkedin.com ~NOTFOUND, MAP lnkd.in ~NOTFOUND"),
	)
	ctx, closeBrowser := chromedp.NewExecAllocator(ctx, append(options, b.options...)...)
	silent := func(string, ...any) {}
	ctx, closeTab := chromedp.NewContext(ctx, chromedp.WithLogf(silent), chromedp.WithErrorf(silent))
	return ctx, func() {
		closeTab()
		closeBrowser()
	}
}

func (b *Browser) open(ctx context.Context, path, link string) (address, content string, err error) {
	ctx, stop := b.start(ctx, path)
	defer stop()

	if err := prepare(ctx); err != nil {
		return "", "", fmt.Errorf("%w: %w", errStart, err)
	}
	var t traffic
	if err := chromedp.Listen(ctx, t.note); err != nil {
		return "", "", err
	}
	if err := navigate(ctx, link, b.patience.untilAnswered); err != nil {
		return "", "", err
	}
	if err := b.patience.settle(ctx, &t); err != nil {
		return "", "", err
	}
	reading, cancel := context.WithTimeout(ctx, b.patience.untilRead)
	defer cancel()
	shown, err := chromedp.Run(reading, chromedp.Evaluate[struct{ Address, Content string }](contentScript))
	return shown.Address, shown.Content, err
}

func navigate(ctx context.Context, link string, limit time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	went, err := chromedp.Call(ctx, page.Navigate, page.NavigateParams{URL: link})
	if err == nil && went.ErrorText != "" {
		err = fmt.Errorf("%w (%s)", errPage, went.ErrorText)
	}
	return err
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
			look, cancel := context.WithTimeout(ctx, p.untilRead)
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
