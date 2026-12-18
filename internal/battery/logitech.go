package battery

import (
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"universal-battery-icons/internal/hid"
)

// HID++ 2.0, the protocol of Logitech devices. A request is a 20-byte long
// report [11, device, feature index, function|software id, parameters...] and
// the answer repeats the first four bytes. Feature indexes differ from one
// device to another: the root feature (index 0) gives the index of a feature
// identifier.
const (
	hidppLong    = 0x11
	hidppLength  = 20
	softwareID   = 0x0A
	hidppError   = 0xFF
	rootIndex    = 0x00
	directDevice = 0xFF // the device itself (cable, or headset receiver)
	pairedDevice = 0x01 // the device paired with a Lightspeed receiver

	featureDeviceName     = 0x0005
	featureBatteryStatus  = 0x1000
	featureBatteryVoltage = 0x1001
	featureUnifiedBattery = 0x1004
	featureADC            = 0x1F20

	// g733ADCIndex is used if the headset does not answer the root feature;
	// it is the index HeadsetControl sends.
	g733ADCIndex = 0x08
)

var replyTimeout = 500 * time.Millisecond

// call sends one request and returns the parameters of the answer.
func call(dev reportDevice, device, feature, function byte, params ...byte) ([]byte, error) {
	request := make([]byte, hidppLength)
	request[0], request[1], request[2], request[3] = hidppLong, device, feature, function<<4|softwareID
	copy(request[4:], params)
	if _, err := dev.Write(request); err != nil {
		return nil, fmt.Errorf("HID++ request: %w", err)
	}

	deadline := time.Now().Add(replyTimeout)
	buf := make([]byte, 64)
	for time.Now().Before(deadline) {
		n, err := dev.ReadWithTimeout(buf, 100*time.Millisecond)
		if err != nil {
			if errors.Is(err, hid.ErrTimeout) {
				continue
			}
			return nil, fmt.Errorf("HID++ answer: %w", err)
		}
		r := buf[:n]
		if len(r) < 7 || r[0] != hidppLong || r[1] != device {
			continue // notification or another device's report
		}
		if r[2] == hidppError && r[3] == feature && r[4] == request[3] {
			return nil, fmt.Errorf("HID++ error %02X", r[5])
		}
		if r[2] == feature && r[3] == request[3] {
			return append([]byte(nil), r[4:]...), nil
		}
	}
	return nil, errors.New("HID++ timeout (device off or asleep?)")
}

// featureIndex returns where the device put a feature, or 0 if it lacks it.
func featureIndex(dev reportDevice, device byte, id uint16) (byte, error) {
	r, err := call(dev, device, rootIndex, 0, byte(id>>8), byte(id))
	if err != nil {
		return 0, err
	}
	return r[0], nil
}

func deviceName(dev reportDevice, device byte) (string, error) {
	index, err := featureIndex(dev, device, featureDeviceName)
	if err != nil {
		return "", err
	}
	if index == 0 {
		return "", errors.New("device has no name")
	}
	r, err := call(dev, device, index, 0)
	if err != nil {
		return "", err
	}
	length := int(r[0])
	var name []byte
	for len(name) < length {
		chunk, err := call(dev, device, index, 1, byte(len(name)))
		if err != nil {
			return "", err
		}
		name = append(name, chunk[:min(len(chunk), length-len(name))]...)
	}
	return string(name), nil
}

// ---- G502 (Lightspeed and X) ----

// readMouseBattery looks for a G502 behind a receiver, then on the cable.
func readMouseBattery(dev reportDevice) (reading, error) {
	var lastErr error
	for _, device := range []byte{pairedDevice, directDevice} {
		name, err := deviceName(dev, device)
		if err != nil {
			lastErr = err
			continue
		}
		upper := strings.ToUpper(name)
		if !strings.Contains(upper, "G502") {
			log.Printf("Ignoring Logitech device %q", name)
			return reading{}, errOtherDevice
		}
		rd, err := readMouseFeature(dev, device)
		rd.name = "Logitech G502"
		if strings.Contains(upper, "G502 X") {
			rd.name = "Logitech G502 X"
		}
		return rd, err
	}
	return reading{}, lastErr
}

// readMouseFeature uses whichever of the three battery features the mouse has
// (the G502 Lightspeed is expected to use the voltage one).
func readMouseFeature(dev reportDevice, device byte) (reading, error) {
	index, err := featureIndex(dev, device, featureUnifiedBattery)
	if err != nil {
		return reading{}, err
	}
	if index != 0 {
		r, err := call(dev, device, index, 1) // get_status
		if err != nil {
			return reading{}, err
		}
		return parseUnifiedBattery(r)
	}
	index, err = featureIndex(dev, device, featureBatteryVoltage)
	if err != nil {
		return reading{}, err
	}
	if index != 0 {
		r, err := call(dev, device, index, 0)
		if err != nil {
			return reading{}, err
		}
		return parseBatteryVoltage(r)
	}

	index, err = featureIndex(dev, device, featureBatteryStatus)
	if err != nil {
		return reading{}, err
	}
	if index == 0 {
		return reading{}, errors.New("mouse reports no battery feature")
	}
	r, err := call(dev, device, index, 0) // get_battery_capacity
	if err != nil {
		return reading{}, err
	}
	return parseBatteryStatus(r)
}

// parseBatteryStatus decodes feature 0x1000: [percent, next level, status];
// the status is 1 (recharging), 2 (almost full), 3 (full) or 4 (slow
// recharge) while the battery charges.
func parseBatteryStatus(r []byte) (reading, error) {
	if len(r) < 3 {
		return reading{}, errors.New("battery answer too short")
	}
	log.Printf("G502 battery: % X", r[:3])
	if r[0] == 0 || r[0] > 100 {
		return reading{}, errors.New("mouse reported no battery level")
	}
	return reading{level: int(r[0]), charging: r[2] >= 1 && r[2] <= 4}, nil
}

// parseUnifiedBattery decodes feature 0x1004: [percent, level flags,
// charging status, external power].
func parseUnifiedBattery(r []byte) (reading, error) {
	if len(r) < 3 {
		return reading{}, errors.New("battery answer too short")
	}
	log.Printf("G502 battery: % X", r[:3])
	rd := reading{level: int(r[0])}
	switch r[2] {
	case 1, 2, 3, 4: // charging, almost full, complete, charging slowly
		rd.charging = true
	}
	if rd.level == 0 {
		// Some devices only give a coarse level.
		rd.approximate = true
		switch {
		case r[1]&8 != 0:
			rd.level = 100
		case r[1]&4 != 0:
			rd.level = 50
		case r[1]&2 != 0:
			rd.level = 20
		case r[1]&1 != 0:
			rd.level = 5
		default:
			return reading{}, errors.New("mouse reported no battery level")
		}
	}
	return rd, nil
}

// parseBatteryVoltage decodes feature 0x1001: [millivolts (2), flags]; bit 7
// of the flags is set while external power is connected, and then bits 0-1
// tell whether the battery is full (1). While it charges the voltage is
// pushed up by the charger, so the level computed from it is far too high:
// it is only used once the mouse says the battery is full.
func parseBatteryVoltage(r []byte) (reading, error) {
	if len(r) < 3 {
		return reading{}, errors.New("battery answer too short")
	}
	mv := int(r[0])<<8 | int(r[1])
	log.Printf("G502 battery: %d mV, flags %02X", mv, r[2])
	if mv == 0 {
		return reading{}, errors.New("mouse reported no voltage")
	}
	rd := reading{level: percent(mv, mouseCurve), charging: r[2]&0x80 != 0, approximate: true}
	if rd.charging {
		if r[2]&0x03 == 1 {
			rd.level = 100
		} else {
			rd.chargeSkewed = true
		}
	}
	return rd, nil
}

// ---- G733 ----

func readHeadsetBattery(dev reportDevice) (reading, error) {
	index, err := featureIndex(dev, directDevice, featureADC)
	if err != nil || index == 0 {
		index = g733ADCIndex
	}
	r, err := call(dev, directDevice, index, 0)
	if err != nil {
		return reading{}, err
	}
	return parseHeadsetBattery(r)
}

// parseHeadsetBattery decodes the ADC measurement: [millivolts (2), flags],
// with bit 0 set when the headset is on and bit 1 while it charges.
func parseHeadsetBattery(r []byte) (reading, error) {
	if len(r) < 3 {
		return reading{}, errors.New("battery answer too short")
	}
	mv := int(r[0])<<8 | int(r[1])
	log.Printf("G733 battery: %d mV, flags %02X", mv, r[2])
	if r[2]&0x01 == 0 || mv < headsetCurve[len(headsetCurve)-1].mv {
		return reading{}, errors.New("headset is off or out of range")
	}
	// The charger raises the voltage, which would read as a full battery.
	charging := r[2]&0x02 != 0
	return reading{level: percent(mv, headsetCurve), charging: charging, approximate: true, chargeSkewed: charging}, nil
}

// ---- Voltage curves ----

type point struct{ mv, percent int }

// mouseCurve is the Li-ion curve Solaar uses.
var mouseCurve = []point{
	{4186, 100}, {4067, 90}, {3989, 80}, {3922, 70}, {3859, 60}, {3811, 50}, {3778, 40},
	{3751, 30}, {3717, 20}, {3671, 10}, {3646, 5}, {3579, 2}, {3500, 0},
}

// headsetCurve is HeadsetControl's calibration for the G633/G733/G933.
var headsetCurve = []point{
	{4100, 100}, {3950, 80}, {3850, 60}, {3750, 40}, {3650, 20}, {3500, 10}, {3300, 5}, {3150, 0},
}

// percent interpolates a voltage on a curve sorted from full to empty.
func percent(mv int, curve []point) int {
	if mv >= curve[0].mv {
		return curve[0].percent
	}
	for i := 1; i < len(curve); i++ {
		high, low := curve[i-1], curve[i]
		if mv >= low.mv {
			return low.percent + ((high.percent-low.percent)*(mv-low.mv)+(high.mv-low.mv)/2)/(high.mv-low.mv)
		}
	}
	return 0
}

// ---- Finding the Logitech devices ----

const (
	logitechVendorID = 0x046D

	// HID++ long reports (0x11) use these vendor collections.
	mouseUsagePage   = 0xFF00
	mouseUsage       = 0x0002
	headsetUsagePage = 0xFF43
	headsetUsage     = 0x0202

	// The mouse keeps one identifier whether it talks through its receiver
	// or its cable.
	mouseID = "046D:G502"
)

// headsetPIDs are the G733 receivers.
var headsetPIDs = map[uint16]bool{0x0AB5: true, 0x0AFE: true, 0x0B1F: true}

// lightspeedPIDs are the Lightspeed receivers a G502 may be paired with.
// Seeing one is enough to list the mouse while it sleeps.
var lightspeedPIDs = map[uint16]bool{
	0xC539: true, 0xC53A: true, 0xC53D: true, 0xC53F: true,
	0xC541: true, 0xC545: true, 0xC547: true, 0xC54D: true,
}

// errOtherDevice means the collection belongs to another Logitech product.
var errOtherDevice = errors.New("not a G502")

// logitechDevices turns the Logitech HID collections into the devices to query.
func logitechDevices(found []hid.DeviceInfo) []Device {
	var mouse, headset *Device
	var others []string // collections that may or may not be the mouse
	for _, info := range found {
		switch {
		case headsetPIDs[info.ProductID]:
			if info.UsagePage != headsetUsagePage || info.Usage != headsetUsage {
				continue
			}
			if headset == nil {
				headset = &Device{
					ID:   fmt.Sprintf("%04X:%04X", logitechVendorID, info.ProductID),
					Name: "Logitech G733",
					Kind: KindLogitechG733,
					PID:  info.ProductID,
				}
			}
			headset.Paths = append(headset.Paths, info.Path)
		case info.UsagePage == mouseUsagePage && info.Usage == mouseUsage:
			if !lightspeedPIDs[info.ProductID] {
				others = append(others, info.Path)
				continue
			}
			if mouse == nil {
				mouse = &Device{PID: info.ProductID}
			}
			mouse.Paths = append(mouse.Paths, info.Path)
		}
	}
	if mouse == nil && len(others) > 0 {
		mouse = &Device{} // no receiver: listed only if one of them answers
	}
	var devices []Device
	if mouse != nil {
		mouse.ID, mouse.Name, mouse.Kind = mouseID, "Logitech G502", KindLogitechG502
		mouse.Paths = append(mouse.Paths, others...)
		devices = append(devices, *mouse)
	}
	if headset != nil {
		devices = append(devices, *headset)
	}
	return devices
}
