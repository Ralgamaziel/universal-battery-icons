package alerts

import (
	"strings"
	"testing"
	"time"

	"universal-battery-icons/internal/battery"
)

func capture(t *testing.T) *[]string {
	t.Helper()
	var shown []string
	old := show
	show = func(title, body string) { shown = append(shown, title) }
	t.Cleanup(func() { show = old; Reset() })
	Reset()
	return &shown
}

func mouse(level int, connected, charging bool) []battery.Device {
	return []battery.Device{{ID: "m", Name: "Souris", Battery: level, Connected: connected, Charging: charging}}
}

var low15 = Options{LowThreshold: 15}

func TestAlertOncePerLowPeriod(t *testing.T) {
	shown := capture(t)

	Check(mouse(50, true, false), low15)
	Check(mouse(14, true, false), low15)
	Check(mouse(12, true, false), low15)
	if len(*shown) != 1 {
		t.Fatalf("got %d alerts, want 1", len(*shown))
	}

	// Mouse asleep, then back still low: no new alert.
	Check(mouse(0, false, false), low15)
	Check(mouse(11, true, false), low15)
	if len(*shown) != 1 {
		t.Fatalf("alert repeated after the device came back: %d", len(*shown))
	}

	// Charged above the threshold re-arms the alert.
	Check(mouse(40, true, false), low15)
	Check(mouse(15, true, false), low15)
	if len(*shown) != 2 {
		t.Fatalf("got %d alerts, want 2 after re-arming", len(*shown))
	}
}

func TestNoLowAlertWhileCharging(t *testing.T) {
	shown := capture(t)
	Check(mouse(5, true, true), low15)
	if len(*shown) != 0 {
		t.Fatalf("alerted while charging")
	}
	// Unplugged while still low: now it alerts.
	Check(mouse(6, true, false), low15)
	if len(*shown) != 1 {
		t.Fatalf("got %d alerts, want 1", len(*shown))
	}
}

func TestLowAlertsDisabled(t *testing.T) {
	shown := capture(t)
	Check(mouse(3, true, false), Options{})
	if len(*shown) != 0 {
		t.Fatalf("alerted with alerts disabled")
	}
}

func TestFullCharge(t *testing.T) {
	shown := capture(t)
	full := Options{ChargeLevel: 100}

	Check(mouse(98, true, true), full)
	Check(mouse(100, true, true), full)
	Check(mouse(100, true, true), full)
	if len(*shown) != 1 || !strings.HasPrefix((*shown)[0], "Batterie chargée") {
		t.Fatalf("got %v, want one full-charge alert", *shown)
	}

	// Unplugged then used: re-armed below 95 %.
	Check(mouse(100, true, false), full)
	Check(mouse(94, true, false), full)
	Check(mouse(99, true, true), full)
	// Reports 100 % and "not charging" once full: still notified.
	Check(mouse(100, true, false), full)
	if len(*shown) != 2 {
		t.Fatalf("got %d alerts, want 2", len(*shown))
	}
}

func TestFullChargeNeedsCharging(t *testing.T) {
	shown := capture(t)
	// At 100 % on battery (e.g. app started after charging): no alert.
	Check(mouse(100, true, false), Options{ChargeLevel: 100})
	// Disabled.
	Check(mouse(100, true, true), Options{})
	if len(*shown) != 0 {
		t.Fatalf("unexpected alerts: %v", *shown)
	}
}

func TestPerDeviceThreshold(t *testing.T) {
	shown := capture(t)
	opts := Options{LowThreshold: 15, PerDevice: map[string]int{"m": 30}}
	Check(mouse(25, true, false), opts)
	if len(*shown) != 1 {
		t.Fatalf("got %d alerts, want 1 at the device's own level", len(*shown))
	}

	ResetDevice("m")
	opts.PerDevice["m"] = 0 // off for this device only
	Check(mouse(5, true, false), opts)
	if len(*shown) != 1 {
		t.Fatalf("alerted although disabled for this device")
	}
}

func TestChargeLevel(t *testing.T) {
	shown := capture(t)
	at80 := Options{ChargeLevel: 80}
	Check(mouse(70, true, true), at80)
	Check(mouse(81, true, true), at80)
	Check(mouse(90, true, true), at80)
	if len(*shown) != 1 {
		t.Fatalf("got %d alerts, want 1 at 80 %%", len(*shown))
	}

	// Already above the level but not charging: nothing to say.
	Reset()
	Check(mouse(90, true, false), at80)
	if len(*shown) != 1 {
		t.Fatalf("alerted without charging")
	}
}

func TestLowReminder(t *testing.T) {
	shown := capture(t)
	clockAt := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	now = func() time.Time { return clockAt }
	t.Cleanup(func() { now = time.Now })
	opts := Options{LowThreshold: 15, Remind: true}
	after := func(d time.Duration, devs []battery.Device) int {
		clockAt = clockAt.Add(d)
		Check(devs, opts)
		return len(*shown)
	}
	off := mouse(8, false, false)
	off[0].Stale = true

	if n := after(0, mouse(10, true, false)); n != 1 {
		t.Fatalf("low alert: %d", n)
	}
	if n := after(23*time.Hour, mouse(9, true, false)); n != 1 {
		t.Fatalf("reminded too early: %d", n)
	}
	if n := after(time.Hour, off); n != 2 {
		t.Fatalf("no reminder for a device switched off low: %d", n)
	}
	// A short charge that leaves it low restarts the day.
	after(25*time.Hour, mouse(9, true, true))
	if n := after(time.Hour, mouse(12, true, false)); n != 2 {
		t.Fatalf("reminded right after a charge: %d", n)
	}
	if n := after(24*time.Hour, mouse(12, true, false)); n != 3 {
		t.Fatalf("no second reminder: %d", n)
	}
	// Recharged: over.
	after(time.Hour, mouse(80, true, false))
	if n := after(48*time.Hour, mouse(80, true, false)); n != 3 {
		t.Fatalf("reminded after a recharge: %d", n)
	}
}
