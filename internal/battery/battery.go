// Package battery finds the supported HID devices and reads their battery level.
//
// Only one goroutine may call Scan at a time: the HID handles are opened and
// closed inside each call and the receivers do not like concurrent requests.
package battery

import (
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"universal-battery-icons/internal/bluetooth"
	"universal-battery-icons/internal/hid"
	"universal-battery-icons/internal/i18n"
)

// Kind identifies the protocol used to talk to a device.
type Kind int

const (
	KindKeychronM6 Kind = iota + 1
	KindSteelSeriesNova7
	KindBlackSharkV3
	KindLogitechG502
	KindLogitechG733
	KindSteelSeriesArctis7
	// Bluetooth devices: Windows gives their level while listing them.
	KindBluetoothMouse
	KindBluetoothKeyboard
	KindBluetoothHeadset
	KindBluetoothOther
)

// Device is a snapshot of one supported device.
type Device struct {
	ID          string // stable identifier (VID:PID), used for settings and alerts
	Name        string // short display name
	Kind        Kind
	PID         uint16
	Paths       []string      // HID collections to try, in order
	Battery     int           // percent; meaningful when Connected or Stale
	Connected   bool          // the last query succeeded
	Stale       bool          // the last query failed; Battery is the last known value
	Approximate bool          // the level is estimated (steps or voltage)
	Charging    bool          // the device reported that it is charging
	// LevelHeld: the device is charging and cannot measure its level then
	// (its voltage reads high), so Battery is the one from before the charge.
	LevelHeld bool
	Remaining   time.Duration // estimated time of use left on battery; 0 = unknown
	Updated     time.Time
}

// fromWindows reports whether the level came with the device list, so there
// is nothing to ask the device.
func (d Device) fromWindows() bool { return d.Kind >= KindBluetoothMouse }

// HasLevel reports whether Battery holds a usable value (fresh or last known).
func (d Device) HasLevel() bool { return d.Connected || d.Stale }

// LevelText formats the battery level, e.g. "45 %", "~75 %" or "?".
func (d Device) LevelText() string {
	if !d.HasLevel() {
		return "?"
	}
	text := fmt.Sprintf("%d %%", d.Battery)
	if d.Approximate {
		text = "~" + text
	}
	if d.Charging {
		text += " ⚡"
	}
	return text
}

// Detail gives extra information for the level, or "": the age of a last
// known value ("hors ligne, il y a 2 h") or the estimated use left ("≈ 30 h
// d'utilisation").
func (d Device) Detail(now time.Time) string {
	switch {
	case d.Stale:
		if d.Updated.IsZero() {
			return i18n.T("hors ligne")
		}
		return i18n.T("hors ligne, ") + Ago(now.Sub(d.Updated))
	case d.Connected && d.Charging && d.LevelHeld:
		return i18n.T("niveau d'avant la charge")
	case d.Connected && !d.Charging && d.Remaining > 0:
		return fmt.Sprintf(i18n.T("≈ %s d'utilisation"), useDuration(d.Remaining))
	}
	return ""
}

// useDuration formats a time of use. It stays in hours: "3 j" of use would
// read as three calendar days.
func useDuration(d time.Duration) string {
	if d < time.Hour {
		return ShortDuration(d)
	}
	return fmt.Sprintf("%d h", int(d.Hours()+0.5))
}

// Ago formats an elapsed time: "à l'instant", "il y a 5 min", "il y a 2 h".
func Ago(d time.Duration) string {
	if d < time.Minute {
		return i18n.T("à l'instant")
	}
	return fmt.Sprintf(i18n.T("il y a %s"), ShortDuration(d))
}

// ShortDuration formats a duration coarsely: "45 min", "5 h", "3 j".
func ShortDuration(d time.Duration) string {
	switch {
	case d < time.Hour:
		return fmt.Sprintf("%d min", max(1, int(d.Minutes())))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d h", int(d.Hours()+0.5))
	default:
		return fmt.Sprintf(i18n.T("%d j"), int(d.Hours()/24+0.5))
	}
}

// reading is what a device answered to a battery query.
type reading struct {
	level       int
	charging    bool
	approximate bool   // computed from a voltage or a coarse level
	// chargeSkewed: the device charges and the level was computed from its
	// voltage, which the charger raises: the level is not to be trusted.
	chargeSkewed bool
	name        string // the model, when the device tells it
}

const (
	keychronVendorID = 0x3434
	keychronM6PID    = 0xD026
	m6UsagePage      = 0xFFC1
	m6Usage          = 0x0001

	steelSeriesVendorID        = 0x1038
	steelSeriesNova7PID        = 0x2202
	steelSeriesNova7Gen2PID    = 0x227E
	steelSeriesNova7RefreshPID = 0x22A1
	steelSeriesInterface       = 3
)

// The hardware, replaced by simulated answers in the tests.
var (
	enumerateDevices = enumerate
	listBluetooth    = bluetooth.List
	openDevice       = func(path string) (reportDevice, error) { return hid.OpenPath(path) }
)

// heldCap is the highest level shown for a charging device whose level cannot
// be measured and was not known before the charge.
const heldCap = 95

// forgetAfter is how long a device that is no longer listed (receiver
// unplugged) keeps showing its last known level.
const forgetAfter = 7 * 24 * time.Hour

// Scan enumerates the supported devices and queries each one.
func Scan() ([]Device, error) {
	found, err := enumerateDevices()
	if err != nil {
		return nil, err
	}
	devices := found[:0]
	for _, d := range found {
		if d.fromWindows() || query(&d) {
			devices = append(devices, d)
		}
	}
	return devices, nil
}

// Merge keeps the last known level of devices whose query failed this time,
// so a mouse that went to sleep keeps showing its last reading. A device that
// is no longer listed at all (its receiver was unplugged) stays too, as an
// offline device with its last level, until it has been gone for a week.
func Merge(previous, current []Device) []Device {
	last := make(map[string]Device, len(previous))
	for _, d := range previous {
		if d.HasLevel() {
			last[d.ID] = d
		}
	}
	for i, d := range current {
		if d.Connected {
			continue
		}
		if old, ok := last[d.ID]; ok {
			current[i].Battery = old.Battery
			current[i].Updated = old.Updated
			current[i].Name = old.Name // a sleeping mouse cannot tell its model
			current[i].Stale = true
		}
	}
	for i, d := range current {
		if !d.Connected || !d.LevelHeld {
			continue
		}
		if old, ok := last[d.ID]; ok {
			current[i].Battery, current[i].Approximate = old.Battery, old.Approximate
		} else {
			// Started while charging: never claim a full battery.
			current[i].Battery = min(d.Battery, heldCap)
		}
	}

	listed := make(map[string]bool, len(current))
	for _, d := range current {
		listed[d.ID] = true
	}
	for _, old := range previous {
		if listed[old.ID] || !old.HasLevel() {
			continue
		}
		if !old.Updated.IsZero() && time.Since(old.Updated) > forgetAfter {
			continue
		}
		old.Connected, old.Stale, old.Charging = false, true, false
		old.Remaining = 0
		old.Paths = nil
		current = append(current, old)
	}
	return current
}

func enumerate() ([]Device, error) {
	var devices []Device

	keychron, err := hid.Enumerate(keychronVendorID, keychronM6PID)
	if err != nil {
		return nil, fmt.Errorf("enumerate Keychron devices: %w", err)
	}
	var m6 *Device
	for _, info := range keychron {
		if info.UsagePage != m6UsagePage || info.Usage != m6Usage {
			continue
		}
		if m6 == nil {
			m6 = &Device{
				ID:   fmt.Sprintf("%04X:%04X", keychronVendorID, keychronM6PID),
				Name: "Keychron M6",
				Kind: KindKeychronM6,
				PID:  info.ProductID,
			}
		}
		m6.Paths = append(m6.Paths, info.Path)
	}
	if m6 != nil {
		devices = append(devices, *m6)
	}

	steelSeries, err := hid.Enumerate(steelSeriesVendorID, 0)
	if err != nil {
		return nil, fmt.Errorf("enumerate SteelSeries devices: %w", err)
	}
	seen := make(map[uint16]bool)
	for _, info := range steelSeries {
		if info.InterfaceNbr != steelSeriesInterface || seen[info.ProductID] {
			continue
		}
		var name string
		approximate := false
		switch info.ProductID {
		case steelSeriesNova7PID:
			name, approximate = "SteelSeries Nova 7", true
		case steelSeriesNova7RefreshPID:
			name = "SteelSeries Nova 7"
		case steelSeriesNova7Gen2PID:
			name = "SteelSeries Nova 7 Gen 2"
		default:
			continue
		}
		seen[info.ProductID] = true
		devices = append(devices, Device{
			ID:          fmt.Sprintf("%04X:%04X", steelSeriesVendorID, info.ProductID),
			Name:        name,
			Kind:        KindSteelSeriesNova7,
			PID:         info.ProductID,
			Paths:       []string{info.Path},
			Approximate: approximate,
		})
	}

	razer, err := hid.Enumerate(razerVendorID, blackSharkV3PID)
	if err != nil {
		return nil, fmt.Errorf("enumerate Razer devices: %w", err)
	}
	for _, info := range razer {
		if info.UsagePage != blackSharkUsagePage {
			continue
		}
		devices = append(devices, Device{
			ID:    fmt.Sprintf("%04X:%04X", razerVendorID, blackSharkV3PID),
			Name:  "Razer BlackShark V3",
			Kind:  KindBlackSharkV3,
			PID:   info.ProductID,
			Paths: []string{info.Path},
		})
		break
	}

	for _, info := range steelSeries {
		if !arctis7PIDs[info.ProductID] || info.UsagePage != arctis7UsagePage || info.Usage != arctis7Usage {
			continue
		}
		devices = append(devices, Device{
			ID:    fmt.Sprintf("%04X:%04X", steelSeriesVendorID, info.ProductID),
			Name:  "SteelSeries Arctis 7",
			Kind:  KindSteelSeriesArctis7,
			PID:   info.ProductID,
			Paths: []string{info.Path},
		})
		break
	}

	logitech, err := hid.Enumerate(logitechVendorID, 0)
	if err != nil {
		return nil, fmt.Errorf("enumerate Logitech devices: %w", err)
	}
	devices = append(devices, logitechDevices(logitech)...)

	wireless, err := listBluetooth()
	if err != nil {
		// The USB devices are still worth showing.
		log.Printf("Bluetooth scan failed: %v", err)
	}
	for _, b := range wireless {
		devices = append(devices, bluetoothDevice(b, time.Now()))
	}
	return devices, nil
}

func bluetoothDevice(b bluetooth.Device, now time.Time) Device {
	return Device{
		ID:        "BT:" + b.Address,
		Name:      b.Name + " (BT)",
		Kind:      declaredKind(b.Category, b.Name),
		Battery:   b.Battery,
		Connected: true,
		Updated:   now,
	}
}

// declaredKind is what a Bluetooth device says it is, or else what its name
// suggests.
func declaredKind(category bluetooth.Category, name string) Kind {
	switch category {
	case bluetooth.Keyboard:
		return KindBluetoothKeyboard
	case bluetooth.Mouse:
		return KindBluetoothMouse
	case bluetooth.Headset:
		return KindBluetoothHeadset
	case bluetooth.Combo:
		if bluetoothKind(name) == KindBluetoothMouse {
			return KindBluetoothMouse
		}
		return KindBluetoothKeyboard
	}
	return bluetoothKind(name)
}

// bluetoothKind guesses from its name what a device is, for its icon.
func bluetoothKind(name string) Kind {
	lower := strings.ToLower(name)
	for _, k := range []struct {
		kind  Kind
		words []string
	}{
		{KindBluetoothKeyboard, []string{"keyboard", "clavier", "akko", "5075", "keychron k", "keychron q", "keychron v"}},
		{KindBluetoothMouse, []string{"mouse", "souris", "ugreen", "g502", "keychron m", "mx master", "mx anywhere"}},
		{KindBluetoothHeadset, []string{"arctis", "nova", "g733", "blackshark", "headset", "headphone", "casque", "buds", "airpods", "wh-", "wf-"}},
	} {
		for _, word := range k.words {
			if strings.Contains(lower, word) {
				return k.kind
			}
		}
	}
	return KindBluetoothOther
}

// query reads the battery level, trying each HID collection in turn. The
// collection that answered is moved to the front for the next poll. It
// returns false when the device turns out not to be there.
func query(dev *Device) bool {
	var lastErr error
	for i, path := range dev.Paths {
		rd, err := readLevel(dev, path)
		if err != nil {
			// Keep the most telling error.
			if lastErr == nil || !errors.Is(err, errOtherDevice) {
				lastErr = err
			}
			continue
		}
		if i > 0 {
			dev.Paths[0], dev.Paths[i] = dev.Paths[i], dev.Paths[0]
		}
		dev.Battery = rd.level
		dev.Charging = rd.charging
		if dev.Kind == KindSteelSeriesArctis7 {
			dev.Charging = guessCharging(dev.ID, rd.level, time.Now())
		}
		dev.LevelHeld = rd.chargeSkewed
		if dev.Kind == KindLogitechG502 || dev.Kind == KindLogitechG733 {
			dev.Approximate = rd.approximate
		}
		if rd.name != "" {
			dev.Name = rd.name
		}
		dev.Connected = true
		dev.Updated = time.Now()
		log.Printf("%s: %s", dev.Name, dev.LevelText())
		return true
	}
	dev.Connected = false
	dev.Charging = false
	log.Printf("%s: no battery reading: %v", dev.Name, lastErr)
	// A mouse is listed without an answer only when its receiver is there
	// and did not turn out to hold another model.
	return dev.Kind != KindLogitechG502 || (dev.PID != 0 && !errors.Is(lastErr, errOtherDevice))
}

// reportDevice is the part of hid.Device the protocols use (and tests fake).
type reportDevice interface {
	Write([]byte) (int, error)
	ReadWithTimeout([]byte, time.Duration) (int, error)
	SendFeatureReport([]byte) (int, error)
	GetFeatureReport([]byte) (int, error)
	Close() error
}

func readLevel(dev *Device, path string) (reading, error) {
	h, err := openDevice(path)
	if err != nil {
		return reading{}, fmt.Errorf("open HID device: %w", err)
	}
	defer h.Close()
	return readFrom(dev, h)
}

func readFrom(dev *Device, h reportDevice) (reading, error) {
	var rd reading
	var err error
	switch dev.Kind {
	case KindKeychronM6:
		rd, err = readM6Battery(h)
	case KindSteelSeriesNova7:
		rd, err = readNova7Battery(h, !dev.Approximate)
	case KindBlackSharkV3:
		rd, err = readBlackShark(h, time.Now())
	case KindLogitechG502:
		rd, err = readMouseBattery(h)
	case KindLogitechG733:
		rd, err = readHeadsetBattery(h)
	case KindSteelSeriesArctis7:
		rd, err = readArctis7Battery(h)
	default:
		err = errors.New("unsupported device")
	}
	if err != nil {
		return reading{}, err
	}
	if rd.level < 0 || rd.level > 100 {
		return reading{}, fmt.Errorf("invalid battery level: %d", rd.level)
	}
	return rd, nil
}

// ---- Keychron M6 ----

const (
	m6Request  = 0xB3
	m6Response = 0xB4
	m6Battery  = 0x06
	// m6BatteryOffset is the battery byte's position in the B4 06 report.
	m6BatteryOffset = 20
)

func readM6Battery(dev reportDevice) (reading, error) {
	// Keychron's receiver expects a padded B3/06 request. Try the feature
	// report first, then fall back to an output report.
	command := make([]byte, 64)
	command[0], command[1] = m6Request, m6Battery
	if _, err := dev.SendFeatureReport(command); err != nil {
		if _, outputErr := dev.Write(command); outputErr != nil {
			return reading{}, fmt.Errorf("M6 request failed (feature: %v; output: %w)", err, outputErr)
		}
	}

	report, err := readM6Report(dev)
	if err != nil {
		return reading{}, fmt.Errorf("M6 battery response: %w", err)
	}
	return parseM6Battery(report)
}

func readM6Report(dev reportDevice) ([]byte, error) {
	// Listen for the receiver's input report first, then ask for the same
	// report as a feature report.
	deadline := time.Now().Add(500 * time.Millisecond)
	response := make([]byte, 65)
	for time.Now().Before(deadline) {
		n, err := dev.ReadWithTimeout(response, 100*time.Millisecond)
		if err != nil {
			if errors.Is(err, hid.ErrTimeout) {
				continue
			}
			return nil, err
		}
		if report, ok := matchM6Report(response[:n]); ok {
			return report, nil
		}
	}

	feature := make([]byte, 65)
	feature[0] = m6Response
	n, err := dev.GetFeatureReport(feature)
	if err == nil {
		if report, ok := matchM6Report(feature[:n]); ok {
			return report, nil
		}
	}
	return nil, fmt.Errorf("timeout waiting for %02X %02X report", m6Response, m6Battery)
}

// matchM6Report returns the B4 06 report (starting at B4) if data is one,
// with or without a leading zero report-ID byte.
func matchM6Report(data []byte) ([]byte, bool) {
	if len(data) >= 3 && data[0] == 0x00 && data[1] == m6Response && data[2] == m6Battery {
		return append([]byte(nil), data[1:]...), true
	}
	if len(data) >= 2 && data[0] == m6Response && data[1] == m6Battery {
		return append([]byte(nil), data...), true
	}
	return nil, false
}

// parseM6Battery decodes a B4 06 report. The battery byte holds the level in
// its low 7 bits; bit 7 is set while the mouse charges.
func parseM6Battery(report []byte) (reading, error) {
	if len(report) <= m6BatteryOffset {
		return reading{}, fmt.Errorf("M6 battery response too short: %d bytes", len(report))
	}
	b := report[m6BatteryOffset]
	log.Printf("M6 battery byte: %02X", b)
	level := int(b & 0x7F)
	if level < 1 {
		// 0 means the mouse is asleep or out of range.
		return reading{}, errors.New("M6 reported no battery level (mouse asleep?)")
	}
	if level > 100 {
		return reading{}, fmt.Errorf("invalid M6 battery level: %d", level)
	}
	return reading{level: level, charging: b&0x80 != 0}, nil
}

// ---- SteelSeries Arctis Nova 7 ----

const (
	nova7Status    = 0xB0
	nova7Connected = 0x03
	nova7Charging  = 0x01
)

func readNova7Battery(dev reportDevice, rawPercent bool) (reading, error) {
	if _, err := dev.Write([]byte{0x00, nova7Status}); err != nil {
		return reading{}, fmt.Errorf("Nova 7 battery query: %w", err)
	}

	deadline := time.Now().Add(750 * time.Millisecond)
	response := make([]byte, 65)
	for time.Now().Before(deadline) {
		n, err := dev.ReadWithTimeout(response, 100*time.Millisecond)
		if err != nil {
			if errors.Is(err, hid.ErrTimeout) {
				continue
			}
			return reading{}, fmt.Errorf("Nova 7 battery response: %w", err)
		}
		rd, ok, err := parseNova7Status(response[:n], rawPercent)
		if ok || err != nil {
			return rd, err
		}
		// Some other report: keep listening.
	}
	return reading{}, errors.New("timeout waiting for Nova 7 battery response")
}

// parseNova7Status decodes the reply to [00 B0]: [B0, connection, battery,
// charging], with or without a leading zero report-ID byte. ok is false when
// data is not a status report at all.
func parseNova7Status(data []byte, rawPercent bool) (rd reading, ok bool, err error) {
	if len(data) > 1 && data[0] == 0x00 && data[1] == nova7Status {
		data = data[1:]
	}
	if len(data) < 4 || data[0] != nova7Status {
		return reading{}, false, nil
	}
	log.Printf("Nova 7 status: % X", data[:4])
	if data[1] != nova7Connected {
		return reading{}, true, fmt.Errorf("Nova 7 headset is off or out of range (status %d)", data[1])
	}
	charging := data[3] == nova7Charging
	level := int(data[2])
	if !rawPercent {
		// The original model reports 0-4 (25 % steps).
		if level > 4 {
			return reading{}, true, fmt.Errorf("invalid Nova 7 battery step: %d", level)
		}
		level *= 25
	}
	if level > 100 {
		return reading{}, true, fmt.Errorf("invalid Nova 7 battery level: %d", level)
	}
	return reading{level: level, charging: charging}, true, nil
}

// ---- Razer BlackShark V3 (2.4 GHz dongle) ----

// The protocol is not documented by Razer. It comes from the community's
// captures: github.com/openrazer/openrazer/pull/2794 and
// github.com/DillanCidral/Joule/pull/36.
const (
	razerVendorID       = 0x1532
	blackSharkV3PID     = 0x057A
	blackSharkUsagePage = 0xFF14
	blackSharkReport    = 0x02
	blackSharkBattery   = 0x21
	blackSharkLength    = 64
	// Asking often is reported to restart the headset.
	blackSharkInterval = 5 * time.Minute
)

// blackSharkLast is the latest answer; only the scanning goroutine uses it.
var blackSharkLast struct {
	rd reading
	at time.Time
}

func blackSharkQuery() []byte {
	r := make([]byte, blackSharkLength)
	r[0], r[2], r[6], r[9], r[10] = blackSharkReport, 0x60, 0x04, 0x80, blackSharkBattery
	for _, b := range r[:62] {
		r[62] ^= b
	}
	return r
}

func readBlackShark(dev reportDevice, now time.Time) (reading, error) {
	if !blackSharkLast.at.IsZero() && now.Sub(blackSharkLast.at) < blackSharkInterval {
		return blackSharkLast.rd, nil
	}
	if _, err := dev.Write(blackSharkQuery()); err != nil {
		return reading{}, fmt.Errorf("BlackShark battery query: %w", err)
	}
	deadline := time.Now().Add(1500 * time.Millisecond)
	response := make([]byte, blackSharkLength)
	for time.Now().Before(deadline) {
		n, err := dev.ReadWithTimeout(response, 100*time.Millisecond)
		if err != nil {
			if errors.Is(err, hid.ErrTimeout) {
				continue
			}
			return reading{}, fmt.Errorf("BlackShark battery response: %w", err)
		}
		level, ok := parseBlackShark(response[:n])
		if !ok {
			continue // another report
		}
		if level > 100 {
			return reading{}, errors.New("BlackShark level unknown (headset off?)")
		}
		blackSharkLast.rd, blackSharkLast.at = reading{level: level}, now
		return blackSharkLast.rd, nil
	}
	return reading{}, errors.New("timeout waiting for BlackShark battery response")
}

// parseBlackShark decodes a class 0x21 reply (01) or notification (02); ok is
// false for any other report. A level above 100 means unknown.
func parseBlackShark(data []byte) (level int, ok bool) {
	if len(data) < 14 || data[0] != blackSharkReport || data[10] != blackSharkBattery ||
		(data[11] != 0x01 && data[11] != 0x02) || data[12] == 0 {
		return 0, false
	}
	log.Printf("BlackShark report: % X", data[:14])
	return int(data[13]), true
}

// ---- SteelSeries Arctis 7 ----

// The headset answers [06 18] on its vendor collection with an 8-byte report
// whose third byte is the battery level in percent (HeadsetControl). Nothing
// in it is known to say that the headset charges, so charging is deduced from
// the level rising (see charge.go); the whole report is logged in case a
// byte does. Reports starting with 07 are volume and chat-mix
// events.
// The receivers of the Arctis 7 (2017) and Arctis 7 (2019), and their vendor
// collection (interface 5).
var arctis7PIDs = map[uint16]bool{0x1260: true, 0x12AD: true}

const (
	arctis7UsagePage = 0xFF43
	arctis7Usage     = 0x0202

	arctis7Request = 0x06
	arctis7Battery = 0x18
	arctis7Event   = 0x07
)

func readArctis7Battery(dev reportDevice) (reading, error) {
	if _, err := dev.Write([]byte{arctis7Request, arctis7Battery}); err != nil {
		return reading{}, fmt.Errorf("Arctis 7 battery query: %w", err)
	}

	deadline := time.Now().Add(750 * time.Millisecond)
	response := make([]byte, 65)
	for time.Now().Before(deadline) {
		n, err := dev.ReadWithTimeout(response, 100*time.Millisecond)
		if err != nil {
			if errors.Is(err, hid.ErrTimeout) {
				continue
			}
			return reading{}, fmt.Errorf("Arctis 7 battery response: %w", err)
		}
		rd, ok, err := parseArctis7Status(response[:n])
		if ok || err != nil {
			return rd, err
		}
		// An event: keep listening.
	}
	return reading{}, errors.New("timeout waiting for Arctis 7 battery response (headset off?)")
}

// parseArctis7Status decodes the reply to [06 18]. ok is false when data is
// not a battery report (an event, or too short).
func parseArctis7Status(data []byte) (rd reading, ok bool, err error) {
	if len(data) < 3 || data[0] == arctis7Event {
		return reading{}, false, nil
	}
	log.Printf("Arctis 7 status: % X", data[:min(len(data), 8)])
	level := int(data[2])
	if level == 0 || level > 100 {
		return reading{}, true, fmt.Errorf("Arctis 7 reported no battery level (%d): headset off?", level)
	}
	return reading{level: level}, true, nil
}
