//go:build !windows

package tray

import "errors"

func openText(string) error { return errors.New("not supported") }

func openURL(string) error { return errors.New("not supported") }

func openFolder(string) error { return errors.New("not supported") }
