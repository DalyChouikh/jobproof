//go:build !windows

package browser

func asAdministrator() bool { return false }
