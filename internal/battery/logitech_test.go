package battery

import (
	"errors"
	"testing"
	"time"

	"universal-battery-icons/internal/hid"
)

func init() { replyTimeout = 20 * time.Millisecond }

// fakeHIDPP answers HID++ requests for one device index.
type fakeHIDPP struct {
	device   byte
	name     string
	features map[uint16]byte // feature identifier -> index
	battery  []byte          // answer of the battery feature
	queue    [][]byte
}

func (f *fakeHIDPP) reply(req []byte, params ...byte) {
	r := make([]byte, hidppLength)
	copy(r, req[:4])
	copy(r[4:], params)
	f.queue = append(f.queue, r)
}

func (f *fakeHIDPP) Write(req []byte) (int, error) {
	if req[1] != f.device {
		return len(req), nil // nothing paired there
	}
	// A notification, which must be skipped.
	f.queue = append(f.queue, []byte{0x11, f.device, 0x06, 0x00, 1, 2, 3})
	nameIndex := f.features[featureDeviceName]
	switch {
	case req[2] == rootIndex:
		f.reply(req, f.features[uint16(req[4])<<8|uint16(req[5])])
	case req[2] == nameIndex && req[3]>>4 == 0:
		f.reply(req, byte(len(f.name)))
	case req[2] == nameIndex:
		f.reply(req, []byte(f.name[req[4]:])...)
	default:
		f.reply(req, f.battery...)
	}
	return len(req), nil
}

func (f *fakeHIDPP) ReadWithTimeout(p []byte, d time.Duration) (int, error) {
	if len(f.queue) == 0 {
		time.Sleep(time.Millisecond)
		return 0, hid.ErrTimeout
	}
	n := copy(p, f.queue[0])
	f.queue = f.queue[1:]
	return n, nil
}

func mouseFake(device byte, name string, batteryFeature uint16, battery ...byte) *fakeHIDPP {
	return &fakeHIDPP{device: device, name: name, battery: battery,
		features: map[uint16]byte{featureDeviceName: 3, batteryFeature: 6}}
}

func (f *fakeHIDPP) Close() error                          { return nil }
func (f *fakeHIDPP) SendFeatureReport([]byte) (int, error) { return 0, errors.New("unsupported") }
func (f *fakeHIDPP) GetFeatureReport([]byte) (int, error)  { return 0, errors.New("unsupported") }

func TestReadMouse(t *testing.T) {
	mouse := &Device{Kind: KindLogitechG502}
	tests := []struct {
		name    string
		dev     *fakeHIDPP
		want    reading
		wantErr bool
	}{
		{"unified battery through the receiver", mouseFake(pairedDevice, "G502 X LIGHTSPEED", featureUnifiedBattery, 73, 4, 0, 0), reading{level: 73, name: "Logitech G502 X"}, false},
		{"long name, on the cable, charging", mouseFake(directDevice, "Logitech G502 X PLUS Gaming Mouse", featureUnifiedBattery, 40, 4, 1, 1), reading{level: 40, charging: true, name: "Logitech G502 X"}, false},
		{"voltage", mouseFake(pairedDevice, "G502 X", featureBatteryVoltage, 0x0F, 0x52, 0x00), reading{level: 70, approximate: true, name: "Logitech G502 X"}, false},
		{"percentage only", mouseFake(pairedDevice, "G502 LIGHTSPEED", featureBatteryStatus, 64, 50, 0), reading{level: 64, name: "Logitech G502"}, false},
		{"another mouse", mouseFake(pairedDevice, "G305", featureUnifiedBattery, 50, 4, 0, 0), reading{}, true},
		{"nothing answers", mouseFake(0x02, "G502 X", featureUnifiedBattery, 50), reading{}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rd, err := readFrom(mouse, tt.dev)
			if (err != nil) != tt.wantErr || rd != tt.want {
				t.Fatalf("got %+v, %v; want %+v", rd, err, tt.want)
			}
		})
	}
	_, err := readFrom(mouse, mouseFake(pairedDevice, "G305", featureUnifiedBattery, 50))
	if !errors.Is(err, errOtherDevice) {
		t.Fatalf("another mouse: %v", err)
	}
}

func TestParseUnifiedBatteryCoarse(t *testing.T) {
	rd, err := parseUnifiedBattery([]byte{0, 2, 0})
	if err != nil || rd.level != 20 || !rd.approximate {
		t.Fatalf("got %+v, %v", rd, err)
	}
	if _, err := parseUnifiedBattery([]byte{0, 0, 0}); err == nil {
		t.Fatal("expected an error without any level")
	}
}

func TestReadHeadset(t *testing.T) {
	headset := &Device{Kind: KindLogitechG733}
	tests := []struct {
		name    string
		battery []byte
		level   int
		charge  bool
		wantErr bool
	}{
		{"on battery", []byte{0x0F, 0x0A, 0x01}, 60, false, false}, // 3850 mV
		{"charging", []byte{0x10, 0x68, 0x03}, 100, true, false},   // 4200 mV
		{"off", []byte{0x0F, 0x0A, 0x00}, 0, false, true},
		{"absurd voltage", []byte{0x00, 0x10, 0x01}, 0, false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dev := &fakeHIDPP{device: directDevice, features: map[uint16]byte{featureADC: 8}, battery: tt.battery}
			rd, err := readFrom(headset, dev)
			if (err != nil) != tt.wantErr || rd.level != tt.level || rd.charging != tt.charge {
				t.Fatalf("got %+v, %v", rd, err)
			}
		})
	}
}

func TestPercent(t *testing.T) {
	for _, tt := range []struct{ mv, want int }{{4300, 100}, {4025, 90}, {3750, 40}, {3150, 0}, {2000, 0}} {
		if got := percent(tt.mv, headsetCurve); got != tt.want {
			t.Errorf("percent(%d) = %d, want %d", tt.mv, got, tt.want)
		}
	}
}

func TestCandidates(t *testing.T) {
	info := func(pid, page, usage uint16, path string) hid.DeviceInfo {
		return hid.DeviceInfo{VendorID: logitechVendorID, ProductID: pid, UsagePage: page, Usage: usage, Path: path}
	}
	got := logitechDevices([]hid.DeviceInfo{
		info(0xC547, mouseUsagePage, 0x0001, "short"),
		info(0xC547, mouseUsagePage, mouseUsage, "receiver"),
		info(0xC095, mouseUsagePage, mouseUsage, "cable"),
		info(0x0AB5, headsetUsagePage, headsetUsage, "headset"),
		info(0x0AB5, 0x000C, 0x0001, "volume keys"),
	})
	if len(got) != 2 || got[0].ID != mouseID || got[1].Kind != KindLogitechG733 {
		t.Fatalf("got %+v", got)
	}
	if len(got[0].Paths) != 2 || got[0].Paths[0] != "receiver" || len(got[1].Paths) != 1 {
		t.Fatalf("paths: %+v", got)
	}
	if only := logitechDevices([]hid.DeviceInfo{info(0xC095, mouseUsagePage, mouseUsage, "cable")}); len(only) != 1 || only[0].PID != 0 {
		t.Fatalf("cable only: %+v", only)
	}
}

func TestParseArctis7Status(t *testing.T) {
	for _, tt := range []struct {
		data  []byte
		level int
		ok    bool
	}{
		{[]byte{0x06, 0x18, 57}, 57, true},
		{[]byte{0x06, 0x18, 0}, 0, true}, // headset off: an error
		{[]byte{0x07, 0x01, 0x02}, 0, false},
		{[]byte{0x06}, 0, false},
	} {
		rd, ok, err := parseArctis7Status(tt.data)
		if ok != tt.ok || rd.level != tt.level || (ok && tt.level == 0) != (err != nil) {
			t.Errorf("parseArctis7Status(% X) = %+v, %v, %v", tt.data, rd, ok, err)
		}
	}
}

// A receiver holding another Logitech mouse must not list a G502.
func TestOtherMouseNotListed(t *testing.T) {
	hardware(t, []Device{{ID: mouseID, Kind: KindLogitechG502, PID: 0xC539, Paths: []string{"a"}}},
		func(string) (reportDevice, error) {
			return mouseFake(pairedDevice, "G305", featureUnifiedBattery), nil
		})
	if got, err := Scan(); err != nil || len(got) != 0 {
		t.Fatalf("Scan() = %+v, %v", got, err)
	}
}

// The charger raises the battery voltage: the level computed from it must not
// be shown while the mouse charges, unless the mouse says it is full.
func TestVoltageWhileCharging(t *testing.T) {
	// 4150 mV: 93 % on the curve, but the mouse charges (bit 7).
	rd, err := parseBatteryVoltage([]byte{0x10, 0x36, 0x80})
	if err != nil || !rd.charging || !rd.chargeSkewed {
		t.Fatalf("charging: %+v, %v", rd, err)
	}
	rd, err = parseBatteryVoltage([]byte{0x10, 0x36, 0x81}) // full
	if err != nil || !rd.charging || rd.chargeSkewed || rd.level != 100 {
		t.Fatalf("full: %+v, %v", rd, err)
	}
	rd, _ = parseBatteryVoltage([]byte{0x0F, 0x52, 0x00})
	if rd.charging || rd.chargeSkewed {
		t.Fatalf("on battery: %+v", rd)
	}
	if rd, _ := parseHeadsetBattery([]byte{0x10, 0x68, 0x03}); !rd.chargeSkewed {
		t.Fatalf("headset charging: %+v", rd)
	}
}

func TestMergeHoldsLevelWhileCharging(t *testing.T) {
	before := []Device{{ID: "m", Connected: true, Battery: 36, Approximate: true}}
	charging := func() []Device {
		return []Device{{ID: "m", Connected: true, Battery: 100, Approximate: true, Charging: true, LevelHeld: true}}
	}
	got := Merge(before, charging())
	if got[0].Battery != 36 || !got[0].Charging {
		t.Fatalf("level not held: %+v", got[0])
	}
	if text := got[0].Detail(time.Now()); text == "" {
		t.Fatal("no explanation for the held level")
	}
	// Still charging at the next scan: still the level from before.
	if again := Merge(got, charging()); again[0].Battery != 36 {
		t.Fatalf("second scan: %+v", again[0])
	}
	// Unplugged: the real level shows again.
	if after := Merge(got, []Device{{ID: "m", Connected: true, Battery: 55}}); after[0].Battery != 55 {
		t.Fatalf("after the charge: %+v", after[0])
	}
	// Started while charging: no claim of a full battery.
	if first := Merge(nil, charging()); first[0].Battery != heldCap {
		t.Fatalf("first scan: %+v", first[0])
	}
}
