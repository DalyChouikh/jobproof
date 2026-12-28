package main

import (
	"os"

	"golang.org/x/sys/windows"
)

// prepareConsole turns on colours and accents in the Windows console.
func prepareConsole() bool {
	_ = windows.SetConsoleOutputCP(65001) // UTF-8
	_ = windows.SetConsoleCP(65001)
	h := windows.Handle(os.Stdout.Fd())
	var mode uint32
	if windows.GetConsoleMode(h, &mode) != nil {
		return false
	}
	return windows.SetConsoleMode(h, mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING) == nil
}
