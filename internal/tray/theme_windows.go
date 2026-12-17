//go:build windows

package tray

import "golang.org/x/sys/windows/registry"

// lightTaskbar reports whether the taskbar uses the light theme
// (Settings > Personalization > Colors > "Choose your default Windows mode").
func lightTaskbar() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("SystemUsesLightTheme")
	return err == nil && v == 1
}
