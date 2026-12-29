package browser

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

const ad = "Join the team as an intern and build our software in Go. "

// everyBrowser runs a test in each browser of this computer, because they differ.
func everyBrowser(t *testing.T, test func(*testing.T, *Browser)) {
	t.Helper()
	programs := installed()
	if len(programs) == 0 {
		t.Skip("this computer has no browser to test with")
	}
	for _, p := range programs {
		t.Run(p.name, func(t *testing.T) { test(t, hurried(p)) })
	}
}

func hurried(programs ...program) *Browser {
	p := usual
	p.untilStarted, p.quietWhenEmpty, p.untilNoiseIsIgnored = time.Minute, time.Second, 3*time.Second
	return &Browser{programs: programs, patience: p}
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
		case "/slow-restless":
			time.Sleep(1500 * time.Millisecond)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte("<!doctype html>" + pages["/restless"]))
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

func TestOpen(t *testing.T) { everyBrowser(t, opens) }

func opens(t *testing.T, b *Browser) {
	srv := office(t)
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

func TestDownloadsAreRefused(t *testing.T) { everyBrowser(t, refusesDownloads) }

func refusesDownloads(t *testing.T, b *Browser) {
	srv, home := office(t), t.TempDir()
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

func TestLinkedInIsNeverReached(t *testing.T) { everyBrowser(t, neverReachesLinkedIn) }

func neverReachesLinkedIn(t *testing.T, b *Browser) {
	srv := office(t)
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

func TestOpenStopsWhenAsked(t *testing.T) { everyBrowser(t, stopsWhenAsked) }

func stopsWhenAsked(t *testing.T, b *Browser) {
	srv := office(t)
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

func TestNextBrowserWhenOneDoesNotStart(t *testing.T) { everyBrowser(t, helpsABrokenOne) }

func helpsABrokenOne(t *testing.T, b *Browser) {
	srv := office(t)
	broken := filepath.Join(t.TempDir(), "chrome")
	if err := os.WriteFile(broken, []byte("not a program"), 0o755); err != nil {
		t.Fatal(err)
	}
	b.programs = append([]program{{"Broken", broken}}, b.programs...)
	if _, content, err := b.Open(context.Background(), srv.URL+"/ad"); err != nil || !strings.Contains(content, ad) {
		t.Errorf("%v", err)
	}
	b.programs = b.programs[:1]
	if _, _, err := b.Open(context.Background(), srv.URL+"/ad"); err == nil || !strings.HasPrefix(err.Error(), "Broken didn't start (") {
		t.Errorf("a broken browser: %v", err)
	}
}

func TestCompatibilityModes(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("only Windows has them")
	}
	everyBrowser(t, opensInCompatibilityModes)
}

func opensInCompatibilityModes(t *testing.T, b *Browser) {
	srv, options := office(t), b.options
	for _, mode := range []string{"DetectorsAppHealth", "RunAsInvoker", "WIN8RTM"} {
		t.Run(mode, func(t *testing.T) {
			b.options = append(slices.Clip(options), chromedp.Env("__COMPAT_LAYER="+mode))
			if _, content, err := b.Open(context.Background(), srv.URL+"/ad"); err != nil || !strings.Contains(content, ad) {
				t.Errorf("got %q, %v", content, err)
			}
		})
	}
}

func TestSlowPages(t *testing.T) { everyBrowser(t, waitsForSlowPages) }

func waitsForSlowPages(t *testing.T, b *Browser) {
	srv := office(t)
	b.patience.total = 500 * time.Millisecond
	if _, content, err := b.Open(context.Background(), srv.URL+"/slow-restless"); err != nil || !strings.Contains(content, ad) {
		t.Errorf("a page that answers late and never rests is read as it stands: %v", err)
	}
	b.patience.untilAnswered = 200 * time.Millisecond
	if _, _, err := b.Open(context.Background(), srv.URL+"/slow-restless"); err == nil || !strings.HasSuffix(err.Error(), " took too long to show the page") {
		t.Errorf("a page that answers too late: %v", err)
	}
	b.patience.untilAnswered = time.Minute
	srv.Close()
	if _, _, err := b.Open(context.Background(), srv.URL+"/ad"); err == nil || !strings.Contains(err.Error(), "couldn't load the page (net::ERR_") {
		t.Errorf("a site that isn't there: %v", err)
	}
}

func TestABrowserThatClosesItself(t *testing.T) {
	silent := "closed itself right after it started, without a reason"
	if asAdministrator() {
		silent = "closed itself right after it started. That can happen when jobproof runs as administrator, so try it in a normal window"
	}
	for _, tt := range []struct{ prints, says string }{
		{"", silent},
		{"[12:12:1229/115618.304276:FATAL:host.cc:145] No usable sandbox!", "didn't start (No usable sandbox!)"},
	} {
		closing := filepath.Join(t.TempDir(), "chrome.bat")
		script := "#!/bin/sh\necho '" + tt.prints + "'\n"
		if runtime.GOOS == "windows" {
			script = "@echo." + tt.prints + "\r\n"
		}
		if err := os.WriteFile(closing, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		_, _, err := hurried(program{"Chrome", closing}).Open(context.Background(), "http://acme.example")
		if want := "Chrome " + tt.says; err == nil || err.Error() != want {
			t.Errorf("got %v, want %s", err, want)
		}
	}
}

func TestABrowserThatNeverAnswers(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("stopping a batch file there doesn't stop what it started")
	}
	hung := filepath.Join(t.TempDir(), "chrome")
	if err := os.WriteFile(hung, []byte("#!/bin/sh\nexec sleep 60\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	b := hurried(program{"Chrome", hung}, program{"Edge", hung})
	b.patience.untilStarted = 300 * time.Millisecond
	_, _, err := b.Open(context.Background(), "http://acme.example")
	if want := "Chrome took too long to start, and Edge took too long to start"; err == nil || err.Error() != want {
		t.Errorf("got %v, want %s", err, want)
	}
}

func TestPlaces(t *testing.T) {
	windows := places("windows", func(k string) string {
		return map[string]string{"ProgramFiles": `C:\Program Files`, "ProgramFiles(x86)": `C:\Program Files (x86)`}[k]
	})
	if !slices.Contains(windows, program{"Edge", `C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`}) || len(windows) != 10 {
		t.Errorf("%q", windows)
	}
	if mac := places("darwin", func(string) string { return "/Users/sam" }); !slices.Contains(mac, program{"Chrome", "/Users/sam/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"}) {
		t.Errorf("%q", mac)
	}
}
