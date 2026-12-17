//go:build windows

package i18n

import "golang.org/x/sys/windows"

// windowsLanguages returns the user's display languages, preferred first.
func windowsLanguages() []string {
	languages, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	if err != nil {
		return nil
	}
	return languages
}
