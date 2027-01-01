package web

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// onThePage says what the page calls each thing that a key of the terminal app does. A new
// key needs a line here, and its button on the page.
var onThePage = map[string]string{
	"add a site":                 "Add a job site",
	"add to my jobs":             "Set status",
	"change status":              "Status",
	"check":                      "Check a job",
	"check a job":                "Check a job",
	"check again":                "Check again",
	"check it":                   "Saving…",
	"clear":                      "Clear",
	"clear search":               "Clear",
	"copy":                       "Copy the text",
	"copy subject":               "Copy the subject",
	"copy the install line":      "Copied",
	"copy the sign-in line":      "Copied",
	"edit":                       "Edit the text",
	"filter":                     "Filter",
	"find new jobs":              "Find jobs",
	"finish the setup":           "Answer the questions",
	"full check with AI":         "Full check with AI",
	"go through the setup again": "Go through the setup again",
	"its page":                   "More help",
	"job sites":                  "Job sites",
	"later":                      "Later",
	"look again":                 "Look again",
	"not for me":                 "Skip",
	"on or off":                  "Look in ",
	"open its page":              "Open the ad",
	"remove":                     "Remove",
	"resume and texts":           "Apply",
	"save and check":             "Saving…",
	"search":                     "Search your jobs",
	"search again":               "Search again",
	"show all":                   "Show all jobs",
	"sort by":                    "Sort and filter",
	"start again":                "Start again",
	"status":                     "Status",
	"stop":                       "Stop",
	"stop reading":               "Stop",
	"stop, answers stay saved":   "Later",
	"that's true":                "That’s true",
	"use the text instead":       "the whole text of the ad",
	"verdict":                    "Can apply",
	"where it's from":            "Where each sentence comes from",
	"Word and PDF":               "Word and PDF",
	"your profile":               "Profile",
}

// byItself is what a browser does, or a click on the thing itself.
var byItself = regexp.MustCompile("^(back|back to the text|change|choose|continue|enter|keep search|move|open|pick|quit|read|scroll)$")

func TestDoesWhatTheTerminalDoes(t *testing.T) {
	files, err := filepath.Glob("../tui/*.go")
	if err != nil {
		t.Fatal(err)
	}
	built, err := os.ReadFile("page/app.js")
	if err != nil {
		t.Fatal(err)
	}
	said := regexp.MustCompile(`bind\([^,]+, "([^"]+)"`)
	known := map[string]bool{}
	for _, file := range files {
		code, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, found := range said.FindAllStringSubmatch(string(code), -1) {
			known[found[1]] = true
		}
	}
	for does := range known {
		name, ok := onThePage[does]
		switch {
		case ok && !strings.Contains(string(built), name):
			t.Errorf("the page lost %q, which does %q", name, does)
		case !ok && !byItself.MatchString(does):
			t.Errorf("the terminal app has %q, and nothing says how the page does it", does)
		}
	}
	for does := range onThePage {
		if !known[does] {
			t.Errorf("the terminal app has no %q any more", does)
		}
	}
}
