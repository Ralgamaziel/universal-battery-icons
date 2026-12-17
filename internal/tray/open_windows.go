//go:build windows

package tray

import "golang.org/x/sys/windows"

// openText opens a text file in Notepad.
func openText(path string) error {
	verb, _ := windows.UTF16PtrFromString("open")
	exe, _ := windows.UTF16PtrFromString("notepad.exe")
	args, err := windows.UTF16PtrFromString(`"` + path + `"`)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, exe, args, nil, windows.SW_SHOWNORMAL)
}

// openURL opens a web page in the default browser.
func openURL(url string) error { return shellOpen(url) }

// openFolder shows a folder in the Explorer.
func openFolder(path string) error { return shellOpen(path) }

func shellOpen(target string) error {
	verb, _ := windows.UTF16PtrFromString("open")
	file, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, file, nil, nil, windows.SW_SHOWNORMAL)
}
