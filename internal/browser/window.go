package browser

import (
	"os/exec"
	"strconv"
)

const windowWidth, windowHeight = 1240, 860

// Path names the browser that windows open in, or is empty when none is installed.
func Path() string {
	programs := installed()
	if len(programs) == 0 {
		return ""
	}
	return programs[0].path
}

// Window opens a page in a window of its own, without tabs and an address bar, when a
// browser that can do that is installed. Otherwise it's a page of the user's usual browser.
func Window(link string) error {
	path := Path()
	if path == "" {
		return Show(link)
	}
	size := strconv.Itoa(windowWidth) + "," + strconv.Itoa(windowHeight)
	return leaveOpen(exec.Command(path, "--app="+link, "--window-size="+size, "--no-first-run", "--no-default-browser-check"))
}
