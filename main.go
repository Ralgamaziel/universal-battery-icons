//go:generate goversioninfo -64
package main

import (
	_ "embed"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/getlantern/systray"

	"universal-battery-icons/internal/autostart"
	"universal-battery-icons/internal/battery"
	"universal-battery-icons/internal/config"
	"universal-battery-icons/internal/history"
	"universal-battery-icons/internal/i18n"
	"universal-battery-icons/internal/logger"
	"universal-battery-icons/internal/notify"
	"universal-battery-icons/internal/settings"
	"universal-battery-icons/internal/tray"
	"universal-battery-icons/internal/widget"
)

//go:embed icon.ico
var appIcon []byte

//go:embed licenses.txt
var licenses string

// events wakes the poller up before its next scheduled scan.
type events struct {
	refresh        chan struct{} // "Actualiser" in the menu
	devicesChanged chan struct{} // a device was plugged in or removed
	resumed        chan struct{} // the PC woke up from sleep
}

// signal records an event without blocking; one pending event is enough.
func signal(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}

func main() {
	logger.Setup()
	defer logger.Close()

	release, ok := singleInstance()
	if !ok {
		log.Printf("Another instance is already running")
		return
	}
	// Deferred first to run last: a new version starts once this one has let
	// go of the receivers and of the single-instance lock.
	defer func() {
		release()
		if restart.Load() {
			startAgain()
		}
	}()

	i18n.Init(settings.Get().Language)
	tray.Init()
	tray.SetAbout(version, licenses)
	notify.Init(config.AppName, writeIcon(), func() { widget.SetVisible(true) })

	ev := events{
		refresh:        make(chan struct{}, 1),
		devicesChanged: make(chan struct{}, 1),
		resumed:        make(chan struct{}, 1),
	}
	hist := history.Open(filepath.Join(settings.Dir(), "history.json"))
	widget.Start(widget.Callbacks{
		Curve:          hist.Curve,
		Visibility:     tray.WidgetVisibilityChanged,
		DevicesChanged: func() { signal(ev.devicesChanged) },
		Resumed:        func() { signal(ev.resumed) },
		SettingChanged: tray.SettingChanged,
	})

	systray.Run(func() { onReady(ev, hist) }, widget.Close)
}

// writeIcon saves the application icon where Windows can show it in
// notifications, and returns its path ("" if it could not be written).
func writeIcon() string {
	path := filepath.Join(settings.Dir(), "icon.ico")
	if err := os.MkdirAll(settings.Dir(), 0o700); err != nil {
		return ""
	}
	if err := os.WriteFile(path, appIcon, 0o600); err != nil {
		return ""
	}
	return path
}

func onReady(ev events, hist *history.Store) {
	if err := autostart.Repair(); err != nil {
		log.Printf("Could not update the start with Windows entry: %v", err)
	}
	tray.Build(ev.refresh)
	go func() {
		<-tray.Quit()
		systray.Quit()
	}()
	go updates(systray.Quit)
	go func() {
		<-tray.RestartRequested()
		restart.Store(true)
		systray.Quit()
	}()
	go poll(ev, hist)
}

// poll is the only goroutine that talks to the HID devices. Each cycle
// rescans, so the device list always matches what is plugged in. A scan also
// runs right after a manual refresh, a device being plugged in or removed,
// or the PC waking up. After the last two, receivers are often not ready
// yet, so a few extra scans follow while a device does not answer.
func poll(ev events, hist *history.Store) {
	ticker := time.NewTicker(config.PollInterval)
	defer ticker.Stop()

	var devices []battery.Device
	bursting, attempt := false, 0
	for {
		found, err := safeScan()
		if err != nil {
			log.Printf("Scan failed: %v", err)
			tray.SetError(err)
		} else {
			devices = battery.Merge(devices, found)
			estimate(devices, hist, time.Now())
			tray.SetDevices(devices)
		}

		var retry <-chan time.Time
		if bursting {
			if delay, again := battery.RetryDelay(attempt, devices, err); again {
				retry = time.After(delay)
				attempt++
				log.Printf("A device did not answer, scanning again in %v", delay)
			} else {
				bursting = false
			}
		}

		select {
		case <-ticker.C:
			bursting, attempt = false, 0
		case <-ev.refresh:
			log.Printf("Manual refresh")
			bursting, attempt = false, 0
		case <-ev.devicesChanged:
			// Windows sends several messages while a receiver's collections
			// are set up: wait for them to settle, then scan once.
			debounce(ev.devicesChanged, config.DeviceSettleDelay)
			log.Printf("Devices changed")
			bursting, attempt = true, 0
		case <-ev.resumed:
			// Give the USB receivers time to come back after sleep.
			debounce(ev.resumed, config.ResumeDelay)
			log.Printf("Resumed from sleep")
			bursting, attempt = true, 0
		case <-retry:
		}
		ticker.Reset(config.PollInterval)
	}
}

// safeScan scans the devices; a panic while parsing an unexpected answer
// becomes an error, so one bad reading cannot stop the polling for good.
func safeScan() (devices []battery.Device, err error) {
	defer func() {
		if r := recover(); r != nil {
			devices, err = nil, fmt.Errorf("scan panicked: %v", r)
		}
	}()
	return battery.Scan()
}

// debounce waits until ch has been quiet for delay.
func debounce(ch <-chan struct{}, delay time.Duration) {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	for {
		select {
		case <-ch:
			timer.Reset(delay)
		case <-timer.C:
			return
		}
	}
}

// estimate records fresh readings and fills in the time left on battery.
func estimate(devices []battery.Device, hist *history.Store, now time.Time) {
	for i := range devices {
		d := &devices[i]
		d.Remaining = 0
		if !d.Connected {
			continue
		}
		hist.Record(d.ID, d.Battery, d.Charging, now)
		if !d.Charging {
			if left, ok := hist.Estimate(d.ID, d.Battery); ok {
				d.Remaining = left
			}
		}
	}
}
