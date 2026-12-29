package browser

import "golang.org/x/sys/windows"

func asAdministrator() bool { return windows.GetCurrentProcessToken().IsElevated() }
