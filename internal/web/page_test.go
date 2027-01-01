package web

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"image/png"
	"iter"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"

	"github.com/DalyChouikh/jobproof/internal/browser"
	"github.com/DalyChouikh/jobproof/internal/check"
	"github.com/DalyChouikh/jobproof/internal/pay"
	"github.com/DalyChouikh/jobproof/internal/profile"
)

//go:embed testdata/watcher.js
var watcher string

// failedCall is what the browser says about a refused call, and the watcher adds which one.
var failedCall = regexp.MustCompile("^(Failed to load resource|Refused /api/)")

const longestStep = time.Minute // on a slow computer

// window is a real browser with the page of a running jobproof.
type window struct {
	t    *testing.T
	ctx  context.Context
	done chan error // what Run returned
	stop context.CancelFunc

	mayFail, mayBreak atomic.Bool
}

type size struct {
	width, height int64
	touch         bool
}

func (s size) String() string { return fmt.Sprintf("%d×%d", s.width, s.height) }

func openWindow(t *testing.T, s size) *window {
	t.Helper()
	return openWith(t, s, invented(t, 0))
}

func openWith(t *testing.T, s size, env Env) *window {
	t.Helper()
	path := browser.Path()
	if path == "" {
		t.Skip("this computer has no browser to test with")
	}
	links, done := make(chan string, 1), make(chan error, 1)
	running, stop := context.WithCancel(t.Context())
	go func() { done <- Run(running, env, func(link string) { links <- link }) }()

	started, closeBrowser := chromedp.NewExecAllocator(t.Context(), append(chromedp.DefaultExecAllocatorOptions[:], chromedp.ExecPath(path), chromedp.StartTimeout(longestStep))...)
	ctx, closeTab := chromedp.NewContext(started)
	t.Cleanup(func() { closeTab(); closeBrowser() })
	w := &window{t: t, ctx: ctx, done: done, stop: stop}
	w.must(chromedp.Call(ctx, page.AddScriptToEvaluateOnNewDocument, page.AddScriptToEvaluateOnNewDocumentParams{Source: watcher}))
	go w.listen(chromedp.Console(ctx))
	options := []chromedp.EmulateViewportOption{}
	if s.touch {
		options = append(options, chromedp.EmulateTouch)
	}
	w.do(chromedp.EmulateViewport(s.width, s.height, options...))
	select {
	case link := <-links:
		w.do(chromedp.Navigate(link), chromedp.WaitVisible(chromedp.CSS("h1")))
	case err := <-done:
		t.Fatal(err)
	}
	return w
}

func (w *window) listen(said iter.Seq2[chromedp.ConsoleMessage, error]) {
	for message, err := range said {
		if err != nil {
			return
		}
		if w.mayBreak.Load() || w.mayFail.Load() && failedCall.MatchString(message.Text) {
			continue
		}
		if message.IsException() || message.Type == "error" {
			w.t.Errorf("the page complains: %s", message.Text)
		}
	}
}

func (w *window) must(_ any, err error) {
	w.t.Helper()
	if err != nil {
		w.t.Fatal(err)
	}
}

func (w *window) do(steps ...chromedp.Action[chromedp.Void]) {
	w.t.Helper()
	ctx, stop := context.WithTimeout(w.ctx, longestStep)
	defer stop()
	w.must(nil, chromedp.Do(ctx, steps...))
}

func asked[T any](w *window, question chromedp.Action[T]) T {
	w.t.Helper()
	ctx, stop := context.WithTimeout(w.ctx, longestStep)
	defer stop()
	answer, err := chromedp.Run(ctx, question)
	w.must(answer, err)
	return answer
}

func (w *window) settle() {
	w.t.Helper()
	w.do(chromedp.Evaluate[chromedp.Void]("watcher.still()", chromedp.EvalAwaitPromise))
}

// press clicks a button where the user sees it, which fails when something covers it.
func (w *window) press(name string) {
	w.t.Helper()
	w.settle()
	at := asked(w, chromedp.Evaluate[struct {
		X, Y    float64
		Problem string
	}](fmt.Sprintf("watcher.find(%q)", name), chromedp.EvalAwaitPromise))
	if at.Problem != "" {
		w.t.Fatal(at.Problem)
	}
	w.do(chromedp.MouseClickXY(at.X, at.Y))
	w.settle()
}

func (w *window) key(key string) {
	w.t.Helper()
	w.do(chromedp.KeyEvent(key))
	w.settle()
}

// shortcut presses a key that the page takes for itself, so it types nothing.
func (w *window) shortcut(key string) {
	w.t.Helper()
	w.must(chromedp.Call(w.ctx, input.DispatchKeyEvent, input.DispatchKeyEventParams{Type: input.DispatchKeyEventTypeRawKeyDown, Key: key}))
}

func (w *window) text(selector string) string {
	w.t.Helper()
	return strings.TrimSpace(asked(w, chromedp.Text(chromedp.CSS(selector))))
}

func (w *window) is(script string) bool {
	w.t.Helper()
	return asked(w, chromedp.Evaluate[bool](script))
}

// expect waits for a text in one place, and reads for a text anywhere.
func (w *window) expect(selector, text string) {
	w.t.Helper()
	ctx, stop := context.WithTimeout(w.ctx, longestStep)
	defer stop()
	if err := chromedp.Do(ctx, chromedp.Evaluate[chromedp.Void](fmt.Sprintf("watcher.reads(%q, %q)", text, selector), chromedp.EvalAwaitPromise)); err != nil {
		w.t.Fatalf("waits for %q: %v. %s says: %s", text, err, selector, w.text(selector))
	}
}

func (w *window) reads(text string) {
	w.t.Helper()
	w.expect("body", text)
}

// send types into the field that has the focus.
func (w *window) send(text string) {
	w.t.Helper()
	w.key(text)
	w.key(kb.Enter)
}

func (w *window) findJobs() {
	w.t.Helper()
	w.press("Find jobs")
	w.do(chromedp.WaitVisible(chromedp.CSS(".lead")))
	w.settle()
}

func TestFromTheSearchToTheStatus(t *testing.T) {
	t.Parallel()
	w := openWindow(t, size{1280, 800, false})
	w.findJobs()
	all := w.text("h1")

	w.press("Ask first")
	w.press("Platform Engineering Intern")
	w.expect(".paper h2", "Platform Engineering Intern")
	w.expect(".grade", "Ask them first")
	for section, holds := range map[string]string{"Ask them": "Do you hire people in this situation?", "Score": "Skills", "Details": "Dates", "Apply": "Cover letter"} {
		w.press(section)
		w.expect(".job > .page", holds)
		w.expect(".paper [aria-current]", section)
	}
	w.press("Right to work")
	w.expect(".paper [aria-current]", "The ad")
	w.expect(".ad mark[data-on]", "right to work in Germany")
	if !w.is(`(() => { const box = document.querySelector('.ad mark[data-on]').getBoundingClientRect(); return box.top > 64 && box.bottom < innerHeight })()`) {
		t.Error("the proof isn't in view")
	}
	w.key(kb.ArrowRight)
	w.expect(".paper h2", "DevOps Intern") // the next one in the same list
	w.key(kb.ArrowLeft)
	w.expect(".paper h2", "Platform Engineering Intern")

	w.press("Set status")
	w.press("Applied")
	w.expect(".notes", "Platform Engineering Intern: Applied")
	w.expect(".result .tools", "Applied")
	w.mayFail.Store(true)
	w.press("Undo")
	w.key(kb.Escape)
	w.do(chromedp.WaitNotPresent(chromedp.CSS(".paper")))
	w.expect("h1", all)

	w.press("Can apply")
	w.press("Select")
	w.press("Backend Engineering Intern")
	w.press("Go Developer Intern")
	w.expect("h1", "2 selected")
	w.press("Skip")
	w.expect(".notes", "2 jobs: Skipped")
	w.press("My jobs")
	w.expect(".heads", "Skipped 2")
	w.press("Go Developer Intern")
	w.press("Undo")
	w.do(chromedp.WaitNotPresent(chromedp.CSS(".paper")))
	w.expect(".empty", "No saved jobs yet")

	w.press("Search")
	for range 2 {
		w.press("Filter")
		if !w.is("getComputedStyle(document.querySelector('.sheet')).opacity === '1'") {
			t.Error("the sheet can't be seen")
		}
		w.key(kb.Escape)
	}
}

func TestNarrowsTheListDown(t *testing.T) {
	t.Parallel()
	w := openWindow(t, size{1280, 800, false})
	w.findJobs()
	w.expect("h1", "11 jobs")
	w.press("Spain")
	w.expect("h1", "2 of 11 jobs")
	w.press("France")
	w.expect("h1", "5 of 11 jobs")
	w.press("Spain")
	w.expect("h1", "3 of 11 jobs")
	w.press("Clear")
	w.expect("h1", "11 jobs")

	w.press("Filter")
	w.press("Last 7 days")
	w.press("Last 30 days")
	w.press("Germany Dev Jobs")
	w.press("Show")
	w.expect("h1", "5 of 11 jobs")
	w.press("Last 30 days")
	w.expect("h1", "6 of 11 jobs")
	w.press("Filter")
	w.press("Reset")
	w.press("Newest")
	w.key(kb.Escape)
	w.expect(".lead h2", "Full-Stack Developer Intern")
}

func TestKeepsTheButtonsInPlaceDuringASearch(t *testing.T) {
	for _, s := range []size{{1280, 800, false}, {390, 844, true}} {
		t.Run(s.String(), func(t *testing.T) {
			t.Parallel()
			w := openWindow(t, s)
			w.press("Profile")
			w.openPart("The job you want")
			w.press("Where")
			w.searchKeepsTheButtons("germ", "Germany")
		})
	}
}

// searchKeepsTheButtons leaves the search empty again.
func (w *window) searchKeepsTheButtons(words, match string) {
	w.t.Helper()
	w.settle()
	top := func() float64 {
		return asked(w, chromedp.Evaluate[float64]("document.querySelector('.turn > .ends').getBoundingClientRect().top"))
	}
	before := top()
	w.key(words)
	w.expect("[role=listbox]", match)
	w.settle()
	if now := top(); math.Abs(now-before) > 1 {
		w.t.Errorf("the buttons move from %.0f to %.0f", before, now)
	}
	w.key(kb.Escape)
}

func TestTurnsThePagesOfALongList(t *testing.T) {
	t.Parallel()
	env := invented(t, 0)
	c, err := check.New(env.Dir, env.Reader, env.Now)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 32 {
		ad := check.Pasted{Title: fmt.Sprintf("Go Intern %d", i+1), Company: "Acme", Location: "Berlin, Germany", Text: strings.Repeat("You write services in Go, and you speak English. ", 9)}
		if _, err := c.Text(ad); err != nil {
			t.Fatal(err)
		}
	}
	w := openWith(t, size{1280, 800, false}, env)
	w.press("My jobs")
	rows := "document.querySelectorAll('.shelf .row').length === "
	w.expect(".heads", "To apply 32")
	if !w.is(rows + "10") {
		t.Error("the first page doesn't hold ten jobs")
	}
	first := w.text(".shelf .row b")
	w.press("Page 4")
	if !w.is(rows + "2") {
		t.Error("the last page doesn't hold the last two jobs")
	}
	w.key(kb.ArrowLeft)
	w.expect(".pager [aria-current]", "3")
	w.press("Page 1")
	w.expect(".shelf .row b", first)
	w.press("Page 2")
	w.shortcut("/")
	w.key("go intern 7")
	w.expect(".heads", "To apply 3") // 7, 17 and 27
	w.expect(".shelf", "Go Intern 7")
}

// slowFrames scrolls the page as a slow computer would, until the glass gives up bending
// and the page had time to say so.
const slowFrames = `new Promise(done => {
  const scroller = document.querySelector('.scroll')
  let left = 120
  const draw = () => {
    for (const end = performance.now() + 32; performance.now() < end; );
    scroller.scrollBy(0, left % 2 ? 8 : -8)
    if (document.documentElement.dataset.glass === 'frosted' || !left--) setTimeout(done, 500)
    else requestAnimationFrame(draw)
  }
  draw()
})`

func TestNewsWaitsBehindTheAnswerToTheUser(t *testing.T) {
	t.Parallel()
	w := openWindow(t, size{1280, 800, false})
	w.findJobs()
	w.press("Save")
	w.expect(".notes", "Undo")
	at := asked(w, chromedp.Evaluate[struct{ X, Y float64 }]("document.querySelector('.note span').getBoundingClientRect().toJSON()"))
	if at.Y == 0 {
		t.Fatal("the message has no place on the page")
	}
	w.do(chromedp.MouseEvent(input.DispatchMouseEventTypeMouseMoved, at.X, at.Y), chromedp.Evaluate[chromedp.Void](slowFrames, chromedp.EvalAwaitPromise))
	if !w.is("document.documentElement.dataset.glass === 'frosted'") {
		t.Fatal("the glass still bends on a slow computer")
	}
	w.press("Undo")
	w.expect(".notes", "Liquid glass is slow on this computer")
}

func TestKeepsTrackOfMyJobs(t *testing.T) {
	t.Parallel()
	w := openWindow(t, size{1280, 800, false})
	w.findJobs()
	for _, job := range []struct{ shelf, name, status string }{
		{"Can apply", "Full-Stack Developer Intern", "Applied"}, {"Ask first", "Platform Engineering Intern", "To apply"}, {"Can apply", "Go Developer Intern", "Interview"},
	} {
		w.press(job.shelf)
		w.press("Select")
		w.press(job.name)
		w.press("Status")
		w.press(job.status)
	}
	w.press("My jobs")
	w.expect(".heads", "Interview 1")

	w.shortcut("/")
	w.key("go wingtip")
	w.expect(".heads", "Applied 0")
	w.expect(".shelf", "Go Developer Intern")
	w.key("zzz")
	w.expect(".empty", "No job fits")
	w.press("Show all jobs")
	w.expect(".heads", "Applied 1")
	w.press("Interview")
	w.press("Go Developer Intern")
	w.press("Details")
	w.press("Interview")
	w.press("Offer")
	w.press("Add a note")
	w.mayFail.Store(true)
	w.press("Save")
	w.expect(".sheet .trouble", "The note is empty.")
	w.press("What do you want to remember?")
	w.key("They call on Monday")
	w.press("Save")
	w.expect(".notes", "Note saved.")
	w.expect(".details", "They call on Monday")
	w.expect(".details", "Interview → Offer")
	w.press("Undo")
	if s := w.text(".details"); strings.Contains(s, "Monday") || !strings.Contains(s, "Offer") {
		t.Errorf("after taking the note back: %q", s)
	}

	w.do(chromedp.KeyEvent(kb.Escape))
	w.shortcut("/")
	w.key("go")
	if !w.is("document.activeElement.value === 'go'") {
		t.Error("the closing job takes the focus from the search")
	}
}

func TestClosesAJobBeforeTheBrowserWentBack(t *testing.T) {
	t.Parallel()
	w := openWindow(t, size{1280, 800, false})
	w.findJobs()
	w.press("Ask first")
	w.press("DevOps Intern")
	w.goBackLate()
	w.do(chromedp.KeyEvent(kb.Escape))
	w.shortcut("/")
	w.do(chromedp.KeyEvent("platform"))
	if !w.is("document.activeElement.value === 'platform'") {
		t.Error("loses what the user types")
	}
	w.do(chromedp.KeyEvent(kb.Enter))
	w.press("Platform Engineering Intern")
	w.expect(".paper h2", "Platform Engineering Intern")
	w.do(chromedp.Poll[chromedp.Void]("!location.hash.includes('DevOps') && history.state.startsWith('#/search')"))
	w.settle()
	w.expect(".paper h2", "Platform Engineering Intern")
	w.key(kb.Escape)
	w.do(chromedp.WaitNotPresent(chromedp.CSS(".paper")))
}

func TestChecksAJob(t *testing.T) {
	t.Parallel()
	w := openWindow(t, size{1280, 800, false})
	w.press("Check a job")
	w.send(newJob)
	w.reads("I don’t search " + newHost)
	w.expect(".paper h2", "Go Intern")
	w.expect(".grade", "You can apply")

	w.press("Full check with AI")
	w.expect(".sheet h3", "Full check with AI")
	w.press("Invented AI")
	w.press("Big 2")
	w.press("Small 1")
	w.press("Check this job")
	w.reads("Invented AI (Small 1) read the ad, and the rules decided again.")
	w.expect(".result", "Full check by Invented AI (Small 1)")
	w.press("Check again")
	w.reads("Checked again.")
	w.expect(".result", "Full check by Invented AI (Small 1)")
	w.key(kb.Escape)

	w.press("Check a job")
	w.send(emptyJob)
	w.reads("How do you want to go on?")
	w.press("Paste the text of the job")
	w.key("Platform Intern at Tailspin. " + strings.Repeat("You write Go, and you speak English. ", 12))
	w.press("Continue")
	w.mayFail.Store(true)
	w.press("I'm not sure")
	w.press("Check")
	w.expect(".sheet .trouble", "Type an answer first")
	w.press("Which company is it?")
	w.key("Tailspin")
	w.press("What is the job title?")
	w.key("Platform Intern")
	w.press("Check")
	w.expect(".paper h2", "Platform Intern")
	w.expect(".paper", "Tailspin")
	w.key(kb.Escape)

	w.press("My jobs")
	w.expect("h1", "My jobs")
	w.expect(".shelf", "Go Intern")
	w.expect(".shelf", "Platform Intern")
	w.press("Profile")
	w.press("AI")
	w.expect(part, "Small 1")
}

func TestAddsTheSiteOfAJob(t *testing.T) {
	t.Parallel()
	w := openWindow(t, size{390, 844, true})
	offered := "I don’t search " + newHost
	w.press("Check a job")
	w.send(newJob)
	w.reads(offered)
	w.press("Search it too")
	w.reads("What is this site?")
	w.expect(".sheet", "3 jobs are on "+newHost)
	w.press("A job board")
	w.reads("I look for jobs on " + newHost + " from now on.")
	w.key(kb.Escape)
	w.press("Check a job")
	w.send(newJob)
	w.expect(".paper h2", "Go Intern")
	if w.is(fmt.Sprintf("document.body.innerText.includes(%q)", offered)) {
		t.Error("offers a site that it searches already")
	}
}

// goBackLate makes the browser as slow as it can be on a busy computer.
func (w *window) goBackLate() {
	w.t.Helper()
	w.do(chromedp.Evaluate[chromedp.Void]("history.back = () => void setTimeout(() => History.prototype.back.call(history), 300)"))
}

const part = ".part" // of the profile

func (w *window) giveResume() {
	w.t.Helper()
	w.press("I'll show you the file")
	w.choose(resumeFile)
}

// choose gives a file to the question on the screen.
func (w *window) choose(file string) {
	w.t.Helper()
	path, err := filepath.Abs(file)
	w.must(nil, err)
	w.do(chromedp.SetUploadFiles(chromedp.CSS("input[type=file]"), []string{path}, chromedp.NodeReady))
	w.reads(filepath.Base(path))
	w.press("Continue")
}

func TestBeginsWithTheResume(t *testing.T) {
	t.Parallel()
	w := openWith(t, size{1280, 800, false}, newcomer(t, 0))
	w.expect(".asking h1", "Can I really apply?")
	w.press("Start")
	w.expect(".asking [aria-current=step]", "Your resume")
	w.giveResume()
	w.expect(".asking h2", "Here is what I found")
	w.expect(".asking [aria-current=step]", "Your resume")
	w.expect(".asking .list", "You speak Arabic (native), English (C1), French (B2) and German (A2).")

	w.press("Skills")
	w.key("Zig")
	w.shortcut(kb.Enter)
	w.expect(".sheet .tally", "16 chosen")
	w.press("Continue")
	w.expect(".notes", "Saved.")
	if w.is("document.querySelector('.asking .list').innerText.includes('Skills')") {
		t.Error("the skills still wait for a yes")
	}

	w.press("Let an AI read it too")
	w.press("Yes, Invented AI")
	w.press("Yes, go on")
	w.reads("Invented AI (Big 2) read it too.")
	w.press("Save")
	w.expect(".asking .field", "What are you looking for?")
	w.expect(".asking [aria-current=step]", "The job you want")
	w.press("An internship")
	w.press("Later")
	w.expect(".notes", "Your answers are saved.")
	w.expect(".empty", "Your profile comes first")
	w.press("Answer the questions")
	w.expect(".asking .field", "Which kinds of work do you want?")
	w.key(kb.Escape)
	w.press("Profile")
	w.expect(part, "An internship")
	w.press("Go on")
	w.expect(".asking .field", "Which kinds of work do you want?")
}

func TestGoesThroughTheSetupAgain(t *testing.T) {
	t.Parallel()
	w := openWindow(t, size{1280, 800, false})
	w.press("Profile")
	w.press("Go through the setup again")
	w.expect(".asking .ends", "Your answers are filled in already.")
	w.press("Start")
	w.expect(".asking .field", "Your resumes")
	w.press("Continue")
	w.expect(".asking .field", "What are you looking for?")
	w.press("A first job")
	w.expect(".asking .field", "Which kinds of work do you want?")
	w.press("Close")
	w.expect(part, "A first job")
}

func TestFindsJobsAfterTheLastQuestion(t *testing.T) {
	t.Parallel()
	w := openWith(t, size{1280, 800, false}, invented(t, 0, "never"))
	w.searchKeepsTheButtons("front", "Frontend jobs")
	w.press("Unpaid jobs")
	w.press("Continue")
	w.expect(".asking h3", "Should an AI read ads too?")
	w.press("Continue")
	w.expect(".asking .recap", "Unpaid jobs")
	w.expect(".asking h2", "I know what to look for now")
	w.press("Find jobs")
	w.do(chromedp.WaitVisible(chromedp.CSS(".lead")))
}

func TestLeadsWithAJobWithoutACatch(t *testing.T) {
	t.Parallel()
	env := invented(t, 0)
	u, err := profile.Load(env.Dir)
	if err != nil {
		t.Fatal(err)
	}
	u.Pay = &pay.Least{Amount: 1500, Currency: "EUR", Per: pay.Month}
	if err := u.Save(env.Dir); err != nil {
		t.Fatal(err)
	}
	w := openWith(t, size{1280, 800, false}, env)
	w.findJobs()
	if best := w.text(".lead h2"); best == "Backend Engineering Intern" {
		t.Errorf("%s pays less than the user wants", best)
	}
	w.expect(".shelf", "It pays less than the least you want.")
}

func TestReadsOldResumesAgain(t *testing.T) {
	t.Parallel()
	env := invented(t, 0)
	u, err := profile.Load(env.Dir)
	if err != nil {
		t.Fatal(err)
	}
	u.Resumes[0].Path = filepath.Join(env.Dir, "CV Backend.pdf")
	if err := errors.Join(os.WriteFile(u.Resumes[0].Path, resumeOf(t), 0o600), u.Save(env.Dir)); err != nil {
		t.Fatal(err)
	}
	w := openWith(t, size{1280, 800, false}, env)
	w.press("Later")
	w.press("Profile")
	w.expect("[aria-label=Open]", "I can find more in your resume files now.")
	w.press("Read them again")
	w.press("Yes")
	w.expect(".asking h2", "Here is what I found")
	w.press("Keep what I have")
	w.expect(".notes", "Nothing has changed.")
}

func TestChangesTheProfile(t *testing.T) {
	t.Parallel()
	w := openWindow(t, size{1280, 800, false})
	w.press("Profile")
	w.press("About you")
	w.press("Name and contact")
	w.press("What is your name?")
	w.key(kb.End + " Junior")
	w.press("Continue")
	w.expect(".sheet", "How can they reach you?")
	w.press("Continue")
	w.expect(".notes", "Saved.")
	w.expect(part, "Sami Ben Ali Junior")

	w.press("Job sites")
	w.press("Look in Arbeitnow")
	w.do(chromedp.WaitVisible(chromedp.CSS("[aria-label='Look in Arbeitnow'][aria-checked=false]")))
	w.settle()
	w.do(chromedp.Evaluate[chromedp.Void](`{
		const { fetch } = window
		const waits = new Promise(goOn => (window.goOn = goOn))
		window.fetch = async (...request) => (await waits, fetch(...request))
		document.querySelector("[aria-label='Look in Arbeitnow']").click()
	}`), chromedp.WaitVisible(chromedp.CSS("[aria-label='Look in Arbeitnow'][aria-checked=true]")), chromedp.Evaluate[chromedp.Void]("goOn()"))
	w.press("Add a job site")
	w.send(newJob)
	w.reads("What is this site?")
	w.press("A job board")
	w.reads("I look for jobs on " + newHost + " from now on.")
	w.press("Remove " + newHost)
	w.press("Undo")
	w.expect("[aria-label='Job sites']", newHost)
}

func TestKeepsTheResumesInOneList(t *testing.T) {
	t.Parallel()
	w := openWindow(t, size{1280, 800, false})
	w.press("Profile")
	w.press("Resumes and letters")
	w.press("Resumes3 files")
	w.expect(".sheet .field", "Your resumes")
	w.press("CV.pdf")
	w.expect(".sheet .field", "Which kind of work is CV.pdf for?")
	w.press("Data")
	w.expect(".sheet .options", "CV.pdf Data")
	w.press("CV Backend.pdf")
	w.press("Remove")
	w.expect(".sheet .field", "Your own file stays where it is.")
	w.press("No, keep it")
	w.press("CV Backend.pdf")
	w.press("Remove")
	w.press("Yes, remove it")
	w.expect(".sheet .field", "Your resumes")
	if w.is("document.querySelector('.sheet .options').innerText.includes('CV Backend.pdf')") {
		t.Error("the removed resume is still in the list")
	}
	w.press("Close")
	w.expect(part, "2 files")
	w.press("Resumes2 files")
	w.press("Done")
	w.do(chromedp.WaitNotPresent(chromedp.CSS(".sheet")))
	if w.is("document.querySelector('.notes').innerText.includes('Saved.')") {
		t.Error("says that it saved something, and nothing was changed")
	}
	w.press("Resumes2 files")
	w.press("Add a file")
	w.choose(resumeFile)
	w.expect(".asking h2", "Here is what I found")
	w.goBackLate()
	w.press("Keep what I have")
	w.expect(part, "3 files")
}

func TestTheHighlightStaysOnItsRow(t *testing.T) {
	t.Parallel()
	w := openWindow(t, size{1280, 420, false})
	w.press("Profile")
	w.hover("Days in the office")
	w.do(chromedp.Evaluate[chromedp.Void]("document.querySelector('.scroll').scrollBy(0, 70)"))
	w.settle()
	if off := asked(w, chromedp.Evaluate[string]("watcher.astray()")); off != "" {
		t.Error(off)
	}
}

func TestSaysWhenThePageBreaks(t *testing.T) {
	t.Parallel()
	w := openWindow(t, size{1280, 800, false})
	w.mayBreak.Store(true)
	w.do(chromedp.Evaluate[chromedp.Void](`{
		const { fetch } = window
		window.fetch = (...request) => request[0] === '/api/places' ? Promise.resolve(Response.json({})) : fetch(...request)
	}`))
	w.press("Profile")
	w.press("Job sites")
	w.expect("h1", "Something broke on this page")
	w.press("Load the page again")
	w.do(chromedp.WaitVisible(chromedp.CSS(".tabs")))
}

func TestTakesBackAModelThatIsNotSaved(t *testing.T) {
	t.Parallel()
	w := openWindow(t, size{1280, 800, false})
	w.press("Profile")
	w.press("AI")
	w.press("Invented AI")
	w.expect(".chosen", "Big 2")
	w.do(chromedp.Evaluate[chromedp.Void](`{
		const { fetch } = window
		window.fetch = (...request) => request[0] === '/api/chooseAI' ? Promise.resolve(Response.json({ error: 'The disk is full.' }, { status: 400 })) : fetch(...request)
	}`))
	w.press("Big 2")
	w.press("Small 1")
	w.expect(".notes", "The disk is full.")
	w.expect(".chosen", "Big 2")
}

func TestPicksAnAI(t *testing.T) {
	t.Parallel()
	w := openWindow(t, size{1280, 800, false})
	w.press("Profile")
	w.press("AI")
	w.expect(part, "Not signed in")
	w.press("Invented AI")
	w.press("Big 2")
	rows := "document.querySelectorAll('[role=option]').length === "
	if !w.is(rows + "6") {
		t.Error("the first page doesn't hold six models")
	}
	bottom := "document.querySelector('.turn > .ends').offsetTop - document.querySelector('.turn').offsetTop"
	before := asked(w, chromedp.Evaluate[float64](bottom))
	w.press("Page 2")
	if now := asked(w, chromedp.Evaluate[float64](bottom)); !w.is(rows+"3") || math.Abs(now-before) > 1 {
		t.Errorf("the last page moves the buttons from %.0f to %.0f", before, now)
	}
	w.do(chromedp.Focus(chromedp.CSS("[role=combobox]")))
	w.searchKeepsTheButtons("big 1", "Big 1.9")
	w.press("Small 1")
	w.press("After every check")
	w.press("Test it")
	w.expect(part, "Invented AI (Small 1) works.")
	w.press("Second AI")
	w.expect(part, "Sign in to Second AI")
	w.press("Back")
	w.press("Third AI")
	w.expect(part, "Set up Third AI")
	w.press("Look again")
	w.expect(".part .trouble", "I can’t find Third AI on this computer yet.")
	w.press("Back")
	w.press("No AI, only quick checks")
	w.do(chromedp.WaitNotPresent(chromedp.CSS(".chosen")))
}

const (
	editor   = ".editor textarea"
	question = ".asking .about label"
)

func (w *window) openJob() {
	w.t.Helper()
	w.press("Check a job")
	w.send(newJob)
	w.expect(".paper h2", "Go Intern")
}

// letAIWrite goes through the questions for a letter, and leaves all but the reason as they are.
func (w *window) letAIWrite() {
	w.t.Helper()
	w.expect(question, "Why do you want this job?")
	w.key("I like tools that other people build on.")
	w.press("Continue")
	w.expect(question, "What do you want to talk about?")
	w.press("Continue")
	w.expect(question, "What should they know")
	w.press("Skip")
	w.expect(question, "Who reads it?")
	w.press("I don't know a name")
	w.expect(question, "Who writes the first draft?")
	w.press("Invented AI")
	w.expect(".text h2", "Cover letter")
}

func TestWritesALetter(t *testing.T) {
	t.Parallel()
	env := invented(t, 0)
	opened := make(chan string, 1)
	env.Show = func(path string) error {
		opened <- filepath.Base(path)
		return nil
	}
	w := openWith(t, size{1280, 800, false}, env)
	w.openJob()
	w.press("Apply")
	w.press("Cover letter")
	w.key("Half a reason")
	w.key(kb.Escape)
	w.expect(".paper h2", "Go Intern")
	w.press("Cover letter")
	w.expect(question, "Why do you want this job?")
	if !w.is(`document.querySelector(".asking textarea").value === "Half a reason"`) {
		t.Error("forgets what wasn't sent yet")
	}
	w.do(chromedp.Evaluate[chromedp.Void](`document.querySelector(".asking textarea").select()`))
	w.letAIWrite()

	w.expect(".text .margin h3", "1 thing to fix")
	w.expect(".editor u", "Terraform")
	w.press("Terraform")
	if !w.is(`getSelection().toString() === "Terraform"`) {
		t.Error("doesn't show the words of a remark")
	}
	w.press("That’s true")
	w.expect(".text .margin h3", "Nothing to fix")
	w.do(chromedp.Focus(chromedp.CSS(editor)))
	w.key("I am passionate about buses. ")
	w.expect(".text .margin", "It's a set phrase")
	w.press("Copy the text")
	w.reads("Copied the text.")
	w.press("Copy the subject")
	w.reads("Copied the subject.")

	w.press("Word and PDF")
	w.expect(".made h2", "Your letter is ready.")
	w.press("Change it in Word")
	if file := <-opened; file != "Sami Ben Ali - Cover letter - Wingtip.docx" {
		t.Errorf("opens %q", file)
	}
	w.press("Done")
	w.expect(".text .margin", "As a file: Sami Ben Ali - Cover letter - Wingtip.docx")
	w.expect(".editor", "passionate about")

	w.press("Start again")
	w.expect(question, "Why do you want this job?")
	w.press("Back")
	w.expect(".text h2", "Cover letter")
	w.press("Remove")
	w.expect(".sheet", "Remove this text?")
	w.key(kb.Escape)
	w.expect(".text h2", "Cover letter")
	w.press("Remove")
	w.press("Yes, remove it")
	w.reads("Removed")
	w.expect(".paper h2", "Go Intern")
	w.press("Cover letter")
	w.expect(question, "Why do you want this job?")
	w.do(chromedp.Evaluate[chromedp.Void]("history.back()"))
	w.settle()
	if w.is(`!!document.querySelector(".asking")`) {
		t.Error("the browser's own back button doesn't lead to the job")
	}
}

func TestMakesAResume(t *testing.T) {
	t.Parallel()
	w := openWith(t, size{390, 844, true}, invented(t, time.Second))
	w.findJobs()
	w.press("Ask first")
	w.press("DevOps Intern")
	w.press("Apply")
	w.press("Resume to send")
	w.expect(question, "Make a resume for this job?")
	w.press("Yes, from the lines")
	w.expect(question, "What goes in?")
	w.press("Continue")
	w.expect(question, "Which skills do you show?")
	w.press("Continue")
	w.press("Two pages at most")
	w.expect(question, "What stands on top?")
	w.press("Invented AI")
	w.expect(".busy", "Invented AI")
	w.press("Back")
	w.key(kb.Escape)
	w.expect("h1", "10 jobs")
	w.reads("are ready to look at.")
	w.press("Open")
	w.expect(".made h2", "Software engineering student, Go and Docker")
	w.press("Yes, use it")
	w.expect(".made h2", "Your resume for this job is ready.")
	w.press("Done")
	w.expect("[data-need=resume]", "Made ")
}

// tabTo moves with the keyboard to a button, and presses it.
func (w *window) tabTo(name string) {
	w.t.Helper()
	w.settle()
	for range 90 {
		if w.is(fmt.Sprintf("watcher.reached(%q)", name)) {
			w.key(kb.Enter)
			return
		}
		w.do(chromedp.KeyEvent(kb.Tab))
	}
	w.t.Fatalf("the keyboard never reaches %q", name)
}

func TestWorksWithTheKeyboardAlone(t *testing.T) {
	t.Parallel()
	w := openWindow(t, size{1280, 800, false})
	w.tabTo("Find jobs")
	w.do(chromedp.WaitVisible(chromedp.CSS(".lead")))
	w.tabTo("Go Developer Intern")
	w.expect(".paper h2", "Go Developer Intern")
	w.tabTo("Set status")
	w.expect(".sheet h3", "Status")
	for range 20 {
		w.do(chromedp.KeyEvent(kb.Tab))
		if w.is("!!document.activeElement.closest('.behind')") {
			t.Fatal("the focus goes under a sheet, to " + w.text(":focus"))
		}
	}
	w.key(kb.Escape)
	if !w.is(`watcher.reached("Set status")`) {
		t.Error("a closed sheet doesn't give the focus back")
	}
	w.tabTo("Set status")
	w.tabTo("To apply")
	w.expect(".result .tools", "To apply")
	w.key(kb.Escape)
	w.expect("h1", "jobs")
	w.tabTo("My jobs")
	w.expect(".shelf", "Go Developer Intern")
}

func TestStopsWithItsWindow(t *testing.T) {
	t.Parallel()
	w := openWindow(t, size{1280, 800, false})
	w.must(chromedp.Call(w.ctx, page.Close, cdp.Empty{}))
	select {
	case err := <-w.done:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(longestStep):
		t.Error("jobproof still runs without a window")
	}
}

func TestSaysThatItStopped(t *testing.T) {
	t.Parallel()
	w := openWindow(t, size{1280, 800, false})
	w.mayFail.Store(true)
	w.stop()
	w.do(chromedp.WaitVisible(chromedp.CSS(".empty h1")))
	w.expect("h1", "jobproof has stopped")
}

// openPart opens a part of the profile. On a phone the list of them is one step back.
func (w *window) openPart(name string) {
	w.t.Helper()
	if w.is("!document.querySelector('.sections')") {
		w.press("Profile")
	}
	w.press(name)
}

// checkRules finds what breaks a rule of the design on the screen, in light and in dark.
func (w *window) checkRules(screen string, touch bool) {
	w.t.Helper()
	for _, theme := range []string{"light", "dark"} {
		w.must(chromedp.Call(w.ctx, emulation.SetEmulatedMedia, emulation.SetEmulatedMediaParams{Features: []*emulation.MediaFeature{{Name: "prefers-color-scheme", Value: theme}, {Name: "prefers-reduced-motion", Value: "reduce"}}}))
		w.settle()
		for _, x := range asked(w, chromedp.Evaluate[[]string](fmt.Sprintf("watcher.rules(%v)", touch))) {
			w.t.Errorf("%s, %s: %s", screen, theme, x)
		}
	}
}

func (w *window) hover(name string) (words page.Viewport) {
	w.t.Helper()
	w.settle()
	at := asked(w, chromedp.Evaluate[struct {
		Left, Top, Width, Height float64
		Problem                  string
	}](fmt.Sprintf("watcher.words(%q)", name), chromedp.EvalAwaitPromise))
	if at.Problem != "" {
		w.t.Fatal(at.Problem)
	}
	w.must(chromedp.Call(w.ctx, input.DispatchMouseEvent, input.DispatchMouseEventParams{Type: input.DispatchMouseEventTypeMouseMoved, X: at.Left + at.Width/2, Y: at.Top + at.Height/2}))
	w.settle()
	return page.Viewport{X: at.Left, Y: at.Top, Width: at.Width, Height: at.Height, Scale: 2}
}

// contrast is between the darkest and the lightest spot of a part of the window.
func (w *window) contrast(of page.Viewport) float64 {
	w.t.Helper()
	photo, err := chromedp.Call(w.ctx, page.CaptureScreenshot, page.CaptureScreenshotParams{Clip: &of})
	w.must(photo, err)
	picture, err := png.Decode(bytes.NewReader(photo.Data))
	w.must(picture, err)
	linear := func(c uint32) float64 {
		if v := float64(c) / 0xffff; v > 0.04045 {
			return math.Pow((v+0.055)/1.055, 2.4)
		} else {
			return v / 12.92
		}
	}
	darkest, lightest := 1.0, 0.0
	for y := picture.Bounds().Min.Y; y < picture.Bounds().Max.Y; y++ {
		for x := picture.Bounds().Min.X; x < picture.Bounds().Max.X; x++ {
			r, g, b, _ := picture.At(x, y).RGBA()
			light := 0.2126*linear(r) + 0.7152*linear(g) + 0.0722*linear(b)
			darkest, lightest = min(darkest, light), max(lightest, light)
		}
	}
	return (lightest + 0.05) / (darkest + 0.05)
}

func TestWordsStayReadableUnderThePointer(t *testing.T) {
	t.Parallel()
	w := openWindow(t, size{1280, 800, false})
	w.findJobs()
	check := func(names ...string) {
		t.Helper()
		for _, theme := range []string{"light", "dark"} {
			for _, glass := range []string{"liquid", "solid"} {
				w.do(chromedp.Evaluate[chromedp.Void](fmt.Sprintf("Object.assign(document.documentElement.dataset, { theme: %q, glass: %q })", theme, glass)))
				for _, name := range names {
					if got := w.contrast(w.hover(name)); got < 4.5 {
						t.Errorf("%s in %s with %s glass has a contrast of %.1f", name, theme, glass, got)
					}
				}
			}
		}
	}
	check("Check a job", "My jobs", "Search", "Filter", "See why", "Germany", "Go Developer Intern")
	w.press("Ask first")
	check("DevOps Intern")
	w.press("DevOps Intern")
	check("Open the ad", "Skip", "Ask them", "Right to work")
}

func TestDesignRulesOfTheSetup(t *testing.T) {
	for _, s := range []size{{320, 568, true}, {844, 390, true}, {1280, 800, false}} {
		t.Run(s.String(), func(t *testing.T) {
			t.Parallel()
			w := openWith(t, s, newcomer(t, 0))
			check := func(screen string) {
				t.Helper()
				w.checkRules(screen, s.touch)
			}
			check("welcome")
			w.press("Start")
			check("first question")
			w.press("I'll show you the file")
			check("choose a file")
			w.press("Back")
			w.giveResume()
			check("what it found")
			w.press("Skills")
			check("a long list")
			w.do(chromedp.Evaluate[chromedp.Void]("document.querySelector('.sheet .long').scrollTo(0, 200)"))
			check("the middle of a long list")
			w.press("Close")
			w.press("Let an AI read it too")
			check("may an AI read it")
			w.press("No, keep")
			w.press("Save")
			check("a few answers")
			w.press("An internship")
			check("several answers")
			w.press("Backend")
			w.press("Continue")
			check("a search for answers")
			w.press("Later")
			w.press("Close")
			w.press("Profile")
			check("profile with open questions")
			w.openPart("Resumes and letters")
			check("resumes and letters")
			w.press("Saved in")
			check("which folder")
			w.press("Another folder")
			check("folders")
			w.key(kb.Escape)
			w.openPart("Job sites")
			check("job sites")
			w.press("Add a job site")
			check("which site")
		})
	}
}

func TestDesignRulesOfTheEndOfTheSetup(t *testing.T) {
	for _, s := range []size{{320, 568, true}, {1280, 800, false}} {
		t.Run(s.String(), func(t *testing.T) {
			t.Parallel()
			w := openWith(t, s, invented(t, 0, "never"))
			w.press("Unpaid jobs")
			w.press("Continue")
			w.checkRules("should an AI read", s.touch)
			w.press("Continue")
			w.checkRules("ready", s.touch)
		})
	}
}

func TestDesignRulesOfTheTexts(t *testing.T) {
	for _, s := range []size{{320, 568, true}, {744, 1133, true}, {1280, 800, false}} {
		t.Run(s.String(), func(t *testing.T) {
			t.Parallel()
			w := openWindow(t, s)
			check := func(screen string) {
				t.Helper()
				w.checkRules(screen, s.touch)
			}
			w.openJob()
			w.press("Apply")
			check("what the application needs")
			w.press("Cover letter")
			check("a question for the letter")
			w.letAIWrite()
			check("a draft")
			w.press("Terraform")
			check("a remark")
			w.press("Remove")
			check("remove a text")
			w.key(kb.Escape)
			w.press("Word and PDF")
			w.expect(".made h2", "Your letter is ready.")
			check("the files of a letter")
			w.press("Done")
			w.key(kb.Escape)
			check("a written text")
			w.press("Resume to send")
			w.press("Yes, from the lines")
			check("what goes into a resume")
			w.press("Continue")
			w.press("Continue")
			w.press("Two pages at most")
			w.press("Invented AI")
			w.expect(".made h2", "Software engineering student")
			check("the top of a resume")
		})
	}
}

func TestDesignRulesOfTheProfile(t *testing.T) {
	for _, s := range []size{{320, 568, true}, {744, 1133, true}, {1280, 800, false}} {
		t.Run(s.String(), func(t *testing.T) {
			t.Parallel()
			w := openWindow(t, s)
			w.press("Profile")
			for _, part := range []string{"About you", "This app", "AI"} {
				w.openPart(part)
				w.checkRules(part, s.touch)
			}
			w.press("Invented AI")
			w.checkRules("the chosen AI", s.touch)
			w.press("Big 2")
			w.checkRules("its models", s.touch)
			w.press("Back")
			w.press("Third AI")
			w.checkRules("how to add an AI", s.touch)
			w.openPart("Resumes and letters")
			w.press("Resumes3 files")
			w.checkRules("the resumes", s.touch)
			w.press("CV.pdf")
			w.checkRules("one resume", s.touch)
			w.press("Remove")
			w.checkRules("a resume goes", s.touch)
			w.press("Close")
			w.openPart("The job you want")
			w.press("Kinds of work")
			w.checkRules("kinds of work", s.touch)
		})
	}
}

func TestDesignRules(t *testing.T) {
	for _, s := range []size{{320, 568, true}, {390, 844, true}, {844, 390, true}, {744, 1133, true}, {1024, 768, true}, {1280, 800, false}, {1920, 1080, false}, {640, 400, false}} {
		t.Run(s.String(), func(t *testing.T) {
			t.Parallel()
			w := openWindow(t, s)
			check := func(screen string) {
				t.Helper()
				w.checkRules(screen, s.touch)
			}
			check("before a search")
			w.press("Check a job")
			check("ask for a job")
			w.send(slowJob)
			check("reading a job")
			w.press("Stop")
			w.key(kb.Escape)
			w.press("Check a job")
			w.send(emptyJob)
			w.reads("How do you want to go on?")
			check("a page that can't be read")
			w.press("Paste the text of the job")
			w.key(strings.Repeat("You write Go, and you speak English. ", 12))
			w.press("Continue")
			w.expect(".sheet", "Does it still take applications?")
			check("details of a job")
			w.press("I'm not sure")
			w.press("Which company is it?")
			w.key("Tailspin")
			w.press("What is the job title?")
			w.key("Platform Intern")
			w.press("Check")
			w.expect(".paper h2", "Platform Intern")
			check("a short ad")
			w.key(kb.Escape)
			w.press("Check a job")
			w.send(newJob)
			w.reads("I don’t search")
			check("a new site")
			w.press("Search it too")
			w.reads("What is this site?")
			check("what the site is")
			w.press("Don't add it")
			w.press("Full check with AI")
			check("which AI")
			w.press("Invented AI")
			check("an AI is chosen")
			w.press("Big 2")
			check("which model")
			w.key(kb.Escape)
			w.key(kb.Escape)
			w.findJobs()
			check("search")
			w.press("Filter")
			check("filter")
			w.key(kb.Escape)
			w.press("Ask first")
			w.press("DevOps Intern")
			check("job")
			for _, section := range []string{"Apply", "Ask them", "Details"} {
				w.press(section)
				check(section)
			}
			if s.width < 744 {
				w.press("Answer")
			} else {
				w.press("Score")
				check("score")
			}
			w.press("Right to work")
			check("proof")
			w.do(chromedp.Evaluate[chromedp.Void]("document.querySelector('.paper .scroll').scrollTo(0, 1e6)"))
			check("end of the ad")
			w.key(kb.Escape)
			w.key(kb.Escape)
			w.press("Can apply")
			w.press("Select")
			w.press("Go Developer Intern")
			check("select")
			w.press("Status")
			check("status")
			w.press("To apply")
			w.press("Add a note")
			check("note")
			w.key(kb.Escape)
			w.press("My jobs")
			check("my jobs")
			w.press("Filter")
			check("filter of my jobs")
			w.key(kb.Escape)
			w.shortcut("/")
			w.key("nothing like this")
			check("no job fits")
			w.press("Show all jobs")
			w.press("Profile")
			check("profile")
		})
	}
}
