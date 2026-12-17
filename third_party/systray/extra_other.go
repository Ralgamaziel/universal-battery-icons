//go:build !windows

package systray

// SetExtraIcon and RemoveExtraIcon are only implemented on Windows.
func SetExtraIcon(uint32, []byte, string) {}

func RemoveExtraIcon(uint32) {}

// SetOnLeftClick is only implemented on Windows.
func SetOnLeftClick(func()) {}
