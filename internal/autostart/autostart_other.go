//go:build !windows

package autostart

import "errors"

func Enabled() bool { return false }

func Set(bool) error { return errors.New("start with the system is only supported on Windows") }

// Repair does nothing outside Windows.
func Repair() error { return nil }
