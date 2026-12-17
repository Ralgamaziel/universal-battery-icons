//go:build !windows

package tray

func lightTaskbar() bool { return false }
