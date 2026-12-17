// Package alerts shows Windows notifications when a device's battery is low
// or has charged enough.
package alerts

import (
	"fmt"
	"log"
	"sync"
	"time"

	"universal-battery-icons/internal/battery"
	"universal-battery-icons/internal/i18n"
	"universal-battery-icons/internal/notify"
)

// show displays a notification and now reads the clock; replaced in tests.
var (
	show = notify.Show
	now  = time.Now
)

// remindAfter is how long a device stays low and uncharged before a reminder.
const remindAfter = 24 * time.Hour

// chargeRearm is how far below the chosen level a device must go before a
// new "charged" notification can be shown.
const chargeRearm = 5

// Options selects which alerts are shown.
type Options struct {
	LowThreshold int            // low-battery level in percent; 0 disables
	PerDevice    map[string]int // device ID -> its own level instead
	ChargeLevel  int            // notify when charging reaches this level; 0 disables
	Remind       bool           // repeat the low alert every day until charged
}

// threshold returns the low-battery level that applies to a device.
func (o Options) threshold(id string) int {
	if v, ok := o.PerDevice[id]; ok {
		return v
	}
	return o.LowThreshold
}

var (
	mu sync.Mutex
	// device ID -> when the low alert or its reminder was last shown
	lowNotified  = make(map[string]time.Time)
	fullNotified = make(map[string]bool) // device ID -> charge alert shown
	wasCharging  = make(map[string]bool) // device ID -> charging at the last check
)

// ResetDevice re-arms one device's alerts, e.g. after its threshold changed.
func ResetDevice(id string) {
	mu.Lock()
	delete(lowNotified, id)
	delete(fullNotified, id)
	delete(wasCharging, id)
	mu.Unlock()
}

// Reset re-arms every alert, e.g. after the threshold changed.
func Reset() {
	mu.Lock()
	lowNotified = make(map[string]time.Time)
	fullNotified = make(map[string]bool)
	wasCharging = make(map[string]bool)
	mu.Unlock()
}

type alert struct{ title, body string }

// Check sends at most one notification per device and period:
//   - low battery: re-armed only once a fresh reading is above the threshold,
//     so a device that drops off and comes back (mouse asleep) does not alert
//     again; never while charging;
//   - charge: when a device reaches the chosen level while charging (or right
//     after, as some devices stop reporting "charging" once full); re-armed
//     5 points below it.
func Check(devices []battery.Device, opts Options) {
	var pending []alert

	mu.Lock()
	for _, d := range devices {
		if !d.Connected {
			// Switched off while low, it is still waiting for a charge.
			if d.Stale && opts.Remind {
				if a, ok := remind(d, opts.threshold(d.ID)); ok {
					pending = append(pending, a)
				}
			}
			continue
		}
		if a, ok := checkLow(d, opts.threshold(d.ID)); ok {
			pending = append(pending, a)
		} else if a, ok := remind(d, opts.threshold(d.ID)); ok && opts.Remind {
			pending = append(pending, a)
		}
		if a, ok := checkCharge(d, opts.ChargeLevel); ok {
			pending = append(pending, a)
		}
		wasCharging[d.ID] = d.Charging
	}
	mu.Unlock()

	for _, a := range pending {
		log.Printf("Alert: %s", a.title)
		show(a.title, a.body)
	}
}

func checkLow(d battery.Device, threshold int) (alert, bool) {
	if threshold <= 0 {
		return alert{}, false
	}
	if d.Charging {
		// Plugged in: should it stay low, the reminder waits a day again.
		if _, ok := lowNotified[d.ID]; ok {
			lowNotified[d.ID] = clock()
		}
		return alert{}, false
	}
	if d.Battery > threshold {
		delete(lowNotified, d.ID)
		return alert{}, false
	}
	if _, ok := lowNotified[d.ID]; ok {
		return alert{}, false
	}
	lowNotified[d.ID] = clock()
	return alert{
		title: i18n.T("Batterie faible : ") + d.Name,
		body:  fmt.Sprintf(i18n.T("Niveau de batterie : %s (seuil : %d %%)."), d.LevelText(), threshold),
	}, true
}

// remind repeats the low alert of a device that was not charged since.
func remind(d battery.Device, threshold int) (alert, bool) {
	last, ok := lowNotified[d.ID]
	if !ok || d.Charging || threshold <= 0 || d.Battery > threshold || clock().Sub(last) < remindAfter {
		return alert{}, false
	}
	lowNotified[d.ID] = clock()
	return alert{
		title: i18n.T("Toujours à recharger : ") + d.Name,
		body:  fmt.Sprintf(i18n.T("Batterie encore faible et pas rechargée depuis au moins un jour (dernier niveau : %d %%)."), d.Battery),
	}, true
}

// clock is the wall-clock time: it keeps running while the PC sleeps.
func clock() time.Time { return now().Round(0) }

func checkCharge(d battery.Device, target int) (alert, bool) {
	if target <= 0 || d.Battery < target-chargeRearm {
		delete(fullNotified, d.ID)
		return alert{}, false
	}
	if d.Battery < target || fullNotified[d.ID] || !(d.Charging || wasCharging[d.ID]) {
		return alert{}, false
	}
	fullNotified[d.ID] = true
	body := i18n.T("La batterie est à 100 %. Vous pouvez débrancher le câble.")
	if target < 100 {
		body = fmt.Sprintf(i18n.T("Niveau de batterie : %s (objectif : %d %%). Vous pouvez débrancher le câble."), d.LevelText(), target)
	}
	return alert{title: i18n.T("Batterie chargée : ") + d.Name, body: body}, true
}
