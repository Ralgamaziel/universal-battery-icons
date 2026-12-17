//go:build windows

package widget

import (
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// dwmwaDarkTitleBar is DWMWA_USE_IMMERSIVE_DARK_MODE.
const dwmwaDarkTitleBar = 20

var procDwmSetWindowAttribute = windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")

// palette holds the widget's colors for one theme.
type palette struct {
	dark                             bool
	background, text, muted, offline uintptr
	track, charging, stale           uintptr
	low, medium, high                uintptr
}

var (
	darkPalette = palette{
		dark:       true,
		background: rgb(31, 33, 40), text: rgb(242, 243, 247), muted: rgb(150, 154, 166), offline: rgb(255, 150, 130),
		track: rgb(65, 68, 78), charging: rgb(64, 156, 255), stale: rgb(120, 124, 136),
		low: rgb(235, 87, 87), medium: rgb(242, 180, 65), high: rgb(116, 220, 115),
	}
	lightPalette = palette{
		background: rgb(249, 249, 251), text: rgb(28, 30, 36), muted: rgb(96, 100, 112), offline: rgb(180, 50, 30),
		track: rgb(222, 224, 230), charging: rgb(0, 112, 224), stale: rgb(160, 164, 174),
		low: rgb(208, 52, 52), medium: rgb(204, 132, 0), high: rgb(34, 150, 60),
	}
)

func (p palette) barColor(level int) uintptr {
	switch {
	case level <= 20:
		return p.low
	case level <= 40:
		return p.medium
	default:
		return p.high
	}
}

// lightApps reports whether Windows shows application windows in light
// colors. (The taskbar, which the tray icon follows, has its own setting.)
func lightApps() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return true
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("AppsUseLightTheme")
	return err != nil || v != 0
}

// applyTheme picks the palette, matches the title bar and repaints.
// Call it from the window thread.
func applyTheme(hwnd windows.Handle) {
	theme := darkPalette
	if lightApps() {
		theme = lightPalette
	}
	if theme == state.theme {
		return
	}
	state.theme = theme
	if procDwmSetWindowAttribute.Find() == nil {
		var dark int32
		if theme.dark {
			dark = 1
		}
		procDwmSetWindowAttribute.Call(uintptr(hwnd), dwmwaDarkTitleBar, uintptr(unsafe.Pointer(&dark)), unsafe.Sizeof(dark))
	}
	procInvalidateRect.Call(uintptr(hwnd), 0, 0)
}
