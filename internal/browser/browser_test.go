package browser

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

const ad = "Join the team as an intern and build our software in Go. "

func hurried(t *testing.T) *Browser {
	t.Helper()
	paths := installed()
	if len(paths) == 0 {
		t.Skip("this computer has no browser to test with")
	}
	p := usual
	p.untilStarted, p.quietWhenEmpty, p.untilNoiseIsIgnored = time.Minute, time.Second, 3*time.Second
	return &Browser{paths: paths, patience: p}
}

func office(t *testing.T) *httptest.Server {
	t.Helper()
	long := strings.Repeat(ad, 12)
	pages := map[string]string{
		"/late":     `<title>Careers</title><div id=root></div><script>setTimeout(() => fetch('/slow').then(r => r.text()).then(t => { document.title = 'Intern'; root.innerHTML = '<main>' + t + '</main>' }), 300)</script>`,
		"/parts":    `<job-ad><p>Slotted duty.</p></job-ad><script>customElements.define('job-ad', class extends HTMLElement { connectedCallback() { this.attachShadow({mode:'open'}).innerHTML = '<h1>Shadow title</h1><p>` + long + `</p><slot></slot>' } })</script>`,
		"/framed":   `<p>Our jobs</p><iframe src="/ad"></iframe>`,
		"/ad":       `<main>` + long + `</main>`,
		"/pushy":    `<script>alert('Subscribe!'); confirm('Sure?')</script><main>` + long + `</main>`,
		"/restless": `<main>` + long + `</main><script>setInterval(() => fetch('/slow?' + Math.random()), 50)</script>`,
		"/moves":    `<script>location.replace('/ad')</script>`,
		"/routes":   `<main id=m></main><script>if (location.hash === '#/job/7') m.textContent = 'Job seven. ` + long + `'</script>`,
		"/blank":    `<div id=root></div>`,
		"/drops":    `<main>` + long + `</main><script>const a = document.createElement('a'); a.href = '/file'; a.download = 'jobproof-test-download.txt'; a.click()</script>`,
	}
	pages["/shares"] = `<main>` + long + `</main><script src="https://platform.linkedin.com/in.js"></script><script src="https://other.example/x.js"></script>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/slow":
			time.Sleep(900 * time.Millisecond)
			_, _ = w.Write([]byte(long))
			return
		case "/file":
			w.Header().Set("Content-Disposition", "attachment")
			_, _ = w.Write([]byte("x"))
			return
		case "/linkedin":
			http.Redirect(w, r, "https://www.linkedin.com/jobs/view/1", http.StatusFound)
			return
		case "/short":
			http.Redirect(w, r, "https://lnkd.in/abc", http.StatusFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<!doctype html>" + pages[r.URL.Path]))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestOpen(t *testing.T) {
	b, srv := hurried(t), office(t)
	for _, tt := range []struct {
		page, address string
		shows         []string
	}{
		{"/late", "/late", []string{ad, "<title>Intern</title>"}},
		{"/parts", "/parts", []string{"Shadow title", ad, "Slotted duty."}},
		{"/framed", "/framed", []string{"Our jobs", ad}},
		{"/pushy", "/pushy", []string{ad}},
		{"/restless", "/restless", []string{ad}},
		{"/moves", "/ad", []string{ad}},
		{"/routes#/job/7", "/routes#/job/7", []string{"Job seven."}},
		{"/blank", "/blank", []string{`id="root"`}},
		{"/drops", "/drops", []string{ad}},
	} {
		t.Run(tt.page, func(t *testing.T) {
			t.Parallel()
			start := time.Now()
			address, content, err := b.Open(context.Background(), srv.URL+tt.page)
			if err != nil {
				t.Fatal(err)
			}
			t.Log(time.Since(start).Round(10 * time.Millisecond))
			if address != srv.URL+tt.address {
				t.Errorf("ended up at %s", address)
			}
			for _, s := range tt.shows {
				if !strings.Contains(content, s) {
					t.Errorf("%q is missing in\n%s", s, content)
				}
			}
		})
	}
}

func TestDownloadsAreRefused(t *testing.T) {
	b, srv, home := hurried(t), office(t), t.TempDir()
	b.options = append(b.options, chromedp.Env("HOME="+home))
	if _, _, err := b.Open(context.Background(), srv.URL+"/drops"); err != nil {
		t.Fatal(err)
	}
	_ = filepath.WalkDir(home, func(path string, _ os.DirEntry, _ error) error {
		if strings.Contains(path, "jobproof-test-download") {
			t.Errorf("the page saved %s", path)
		}
		return nil
	})
}

func TestLinkedInIsNeverReached(t *testing.T) {
	b, srv := hurried(t), office(t)
	var mu sync.Mutex
	var asked []string
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked = append(asked, r.Host)
		mu.Unlock()
		w.WriteHeader(http.StatusBadGateway)
	}))
	t.Cleanup(proxy.Close)
	b.options = append(b.options, chromedp.ProxyServer(proxy.URL))
	for _, page := range []string{"/linkedin", "/shares", "/short"} {
		address, _, err := b.Open(context.Background(), srv.URL+page)
		if page != "/shares" && err == nil {
			t.Errorf("%s opened %s", page, address)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if !slices.ContainsFunc(asked, func(host string) bool { return strings.HasPrefix(host, "other.example") }) {
		t.Errorf("the proxy wasn't used, so this test proves nothing: %q", asked)
	}
	for _, host := range asked {
		if strings.Contains(host, "linkedin") || strings.Contains(host, "lnkd") {
			t.Errorf("asked for %s", host)
		}
	}
}

func TestOpenStopsWhenAsked(t *testing.T) {
	b, srv := hurried(t), office(t)
	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, _, err := b.Open(ctx, srv.URL+"/blank"); err == nil {
		t.Error("no error")
	}
	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("stopped after %s", took)
	}
}

func TestNextBrowserWhenOneDoesNotStart(t *testing.T) {
	b, srv := hurried(t), office(t)
	broken := filepath.Join(t.TempDir(), "chrome")
	if err := os.WriteFile(broken, []byte("not a program"), 0o755); err != nil {
		t.Fatal(err)
	}
	b.paths = append([]string{broken}, b.paths...)
	if _, content, err := b.Open(context.Background(), srv.URL+"/ad"); err != nil || !strings.Contains(content, ad) {
		t.Errorf("%v", err)
	}
	b.paths = b.paths[:1]
	if _, _, err := b.Open(context.Background(), srv.URL+"/ad"); err == nil {
		t.Error("a broken browser opened a page")
	}
}

func TestPlaces(t *testing.T) {
	windows := places("windows", func(k string) string {
		return map[string]string{"ProgramFiles": `C:\Program Files`, "ProgramFiles(x86)": `C:\Program Files (x86)`}[k]
	})
	if !slices.Contains(windows, `C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`) || len(windows) != 10 {
		t.Errorf("%q", windows)
	}
	if mac := places("darwin", func(string) string { return "/Users/sam" }); !slices.Contains(mac, "/Users/sam/Applications/Google Chrome.app/Contents/MacOS/Google Chrome") {
		t.Errorf("%q", mac)
	}
}
