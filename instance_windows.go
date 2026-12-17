//go:build windows

package main

import (
	"errors"

	"golang.org/x/sys/windows"
)

// instanceName can be changed at link time to run a test build alongside.
var instanceName = `Local\UniversalBatteryIcons`

// singleInstance holds a named mutex so that a second copy (e.g. started both
// from the Run key and by hand) exits instead of fighting over the receivers.
func singleInstance() (release func(), ok bool) {
	name, _ := windows.UTF16PtrFromString(instanceName)
	h, err := windows.CreateMutex(nil, false, name)
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		if h != 0 {
			windows.CloseHandle(h)
		}
		return nil, false
	}
	if err != nil {
		// Could not check: run anyway.
		return func() {}, true
	}
	return func() { windows.CloseHandle(h) }, true
}
