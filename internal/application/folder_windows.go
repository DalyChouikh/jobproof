package application

import "golang.org/x/sys/windows"

func documents(string) string {
	path, err := windows.KnownFolderPath(windows.FOLDERID_Documents, windows.KF_FLAG_DEFAULT)
	if err != nil {
		return ""
	}
	return ifFolder(path)
}
