//go:build !windows

package widget

import (
	"universal-battery-icons/internal/battery"
	"universal-battery-icons/internal/history"
)

type Callbacks struct {
	Visibility     func(bool)
	DevicesChanged func()
	Resumed        func()
	SettingChanged func()
	Curve          func(string) []history.Sample
}

func Start(Callbacks)         {}
func Update([]battery.Device) {}
func SetVisible(bool)         {}
func Toggle()                 {}
func Close()                  {}
