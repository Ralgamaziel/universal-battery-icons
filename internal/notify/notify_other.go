//go:build !windows

package notify

func Init(appID, iconPath string, onClick func()) {}

func Show(title, body string) {}
