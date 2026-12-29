package browser

import (
	"os"
	"os/exec"
	"path"
	"runtime"
	"slices"
)

// runsWithoutSandbox is true for the administrator of a Linux or Mac computer, for
// whom these browsers only start without the wall between a page and the computer.
func runsWithoutSandbox() bool { return os.Geteuid() == 0 }

type program struct{ name, path string }

func installed() []program {
	var out []program
	for _, p := range places(runtime.GOOS, os.Getenv) {
		if slices.ContainsFunc(out, func(q program) bool { return q.name == p.name }) {
			continue
		}
		if found, err := exec.LookPath(p.path); err == nil {
			out = append(out, program{p.name, found})
		}
	}
	return out
}

func places(system string, env func(string) string) []program {
	var out []program
	switch system {
	case "windows":
		for _, p := range []program{{"Chrome", `Google\Chrome\Application\chrome.exe`}, {"Edge", `Microsoft\Edge\Application\msedge.exe`}, {"Brave", `BraveSoftware\Brave-Browser\Application\brave.exe`}, {"Chromium", `Chromium\Application\chrome.exe`}, {"Vivaldi", `Vivaldi\Application\vivaldi.exe`}} {
			for _, folder := range []string{"ProgramFiles", "ProgramFiles(x86)", "LocalAppData"} {
				if env(folder) != "" {
					out = append(out, program{p.name, env(folder) + `\` + p.path})
				}
			}
		}
	case "darwin":
		for _, p := range []program{{"Chrome", "Google Chrome"}, {"Edge", "Microsoft Edge"}, {"Brave", "Brave Browser"}, {"Chromium", "Chromium"}, {"Vivaldi", "Vivaldi"}} {
			app := path.Join("Applications", p.path+".app", "Contents", "MacOS", p.path)
			out = append(out, program{p.name, "/" + app})
			if env("HOME") != "" {
				out = append(out, program{p.name, path.Join(env("HOME"), app)})
			}
		}
	default:
		out = []program{{"Chrome", "google-chrome"}, {"Chrome", "google-chrome-stable"}, {"Chromium", "chromium"}, {"Chromium", "chromium-browser"}, {"Edge", "microsoft-edge"}, {"Edge", "microsoft-edge-stable"}, {"Brave", "brave-browser"}, {"Brave", "brave"}, {"Vivaldi", "vivaldi"}, {"Vivaldi", "vivaldi-stable"}}
	}
	return out
}
