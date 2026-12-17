//go:build windows

// Package autostart registers the application to start with Windows, through
// the current user's Run key (no administrator rights needed).
package autostart

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"

	"universal-battery-icons/internal/config"
)

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

func command() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return `"` + exe + `"`, nil
}

// Enabled reports whether the Run entry points to this executable.
func Enabled() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	value, _, err := k.GetStringValue(config.AppName)
	if err != nil {
		return false
	}
	want, err := command()
	return err == nil && strings.EqualFold(value, want)
}

// Repair points an existing Run entry at this executable when the file it
// names is gone, i.e. the program was moved or renamed. An entry for another
// copy that still exists is left alone.
func Repair() error {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return nil
	}
	value, _, err := k.GetStringValue(config.AppName)
	k.Close()
	if err != nil || !missing(value) {
		return nil // no entry, or its target is still there
	}
	return Set(true)
}

// missing reports whether the executable named by a Run entry does not exist.
func missing(value string) bool {
	_, err := os.Stat(strings.Trim(value, `"`))
	return errors.Is(err, os.ErrNotExist)
}

// Set adds or removes the Run entry.
func Set(enable bool) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !enable {
		err := k.DeleteValue(config.AppName)
		if err == registry.ErrNotExist {
			return nil
		}
		return err
	}
	cmd, err := command()
	if err != nil {
		return err
	}
	return k.SetStringValue(config.AppName, cmd)
}
