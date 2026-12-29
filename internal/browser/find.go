package browser

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// runsWithoutSandbox is true for the administrator of a Linux or Mac computer, for
// whom these browsers only start without the wall between a page and the computer.
func runsWithoutSandbox() bool { return os.Geteuid() == 0 }

func installed() []string {
	var out []string
	for _, place := range places(runtime.GOOS, os.Getenv) {
		if path, err := exec.LookPath(place); err == nil {
			out = append(out, path)
		}
	}
	return out
}

func places(system string, env func(string) string) []string {
	var out []string
	switch system {
	case "windows":
		for _, program := range []string{`Google\Chrome\Application\chrome.exe`, `Microsoft\Edge\Application\msedge.exe`, `BraveSoftware\Brave-Browser\Application\brave.exe`, `Chromium\Application\chrome.exe`, `Vivaldi\Application\vivaldi.exe`} {
			for _, folder := range []string{"ProgramFiles", "ProgramFiles(x86)", "LocalAppData"} {
				if env(folder) != "" {
					out = append(out, env(folder)+`\`+program)
				}
			}
		}
	case "darwin":
		for _, name := range []string{"Google Chrome", "Microsoft Edge", "Brave Browser", "Chromium", "Vivaldi"} {
			program := filepath.Join("Applications", name+".app", "Contents", "MacOS", name)
			out = append(out, "/"+program)
			if env("HOME") != "" {
				out = append(out, filepath.Join(env("HOME"), program))
			}
		}
	default:
		out = []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "microsoft-edge", "microsoft-edge-stable", "brave-browser", "brave", "vivaldi", "vivaldi-stable"}
	}
	return out
}
