package battery

import (
	"errors"
	"testing"
	"time"
)

// fakeHandle is a fake that is also closable and counts its life cycle.
type fakeHandle struct {
	fakeDevice
	closed *int
}

func (f *fakeHandle) Close() error { *f.closed++; return nil }

func (f *fakeDevice) Close() error { return nil }

// hardware replaces enumeration and opening with a script for one test.
func hardware(t *testing.T, list []Device, open func(path string) (reportDevice, error)) {
	t.Helper()
	oldEnum, oldOpen := enumerateDevices, openDevice
	enumerateDevices = func() ([]Device, error) {
		out := make([]Device, len(list))
		for i, d := range list {
			d.Paths = append([]string(nil), d.Paths...)
			out[i] = d
		}
		return out, nil
	}
	openDevice = open
	t.Cleanup(func() { enumerateDevices, openDevice = oldEnum, oldOpen })
}

func m6Device() Device {
	return Device{ID: "3434:D026", Name: "Keychron M6", Kind: KindKeychronM6, Paths: []string{"a", "b"}}
}

// After sleep the first collection can fail to open while the next answers;
// the one that answered is tried first on the next poll.
func TestScanFallsBackToNextCollection(t *testing.T) {
	closed := 0
	hardware(t, []Device{m6Device()}, func(path string) (reportDevice, error) {
		if path == "a" {
			return nil, errors.New("ERROR_FILE_NOT_FOUND")
		}
		return &fakeHandle{fakeDevice: fakeDevice{inputs: [][]byte{m6Report(64)}}, closed: &closed}, nil
	})
	got, err := Scan()
	if err != nil || len(got) != 1 {
		t.Fatalf("Scan() = %v, %v", got, err)
	}
	if !got[0].Connected || got[0].Battery != 64 || got[0].Paths[0] != "b" {
		t.Errorf("got %+v", got[0])
	}
	if closed != 1 {
		t.Errorf("handle closed %d times, want 1", closed)
	}
}

// Receiver unplugged, then plugged back in, with the mouse asleep in between.
func TestUnplugAndReplug(t *testing.T) {
	var list []Device
	answer := byte(64)
	asleep := false
	old, oldOpen := enumerateDevices, openDevice
	t.Cleanup(func() { enumerateDevices, openDevice = old, oldOpen })
	enumerateDevices = func() ([]Device, error) { return append([]Device(nil), list...), nil }
	openDevice = func(string) (reportDevice, error) {
		if asleep {
			return &fakeDevice{inputs: [][]byte{m6Report(0)}}, nil // level 0: asleep
		}
		return &fakeDevice{inputs: [][]byte{m6Report(answer)}}, nil
	}

	list = []Device{m6Device()}
	devices, _ := Scan()
	devices = Merge(nil, devices)
	if !devices[0].Connected || devices[0].Battery != 64 {
		t.Fatalf("first scan: %+v", devices[0])
	}

	// Receiver unplugged: nothing is listed, the level stays as last known.
	list = nil
	found, err := Scan()
	if err != nil {
		t.Fatal(err)
	}
	devices = Merge(devices, found)
	if len(devices) != 1 || devices[0].Connected || !devices[0].Stale || devices[0].Battery != 64 {
		t.Fatalf("after unplug: %+v", devices)
	}
	if _, retry := RetryDelay(0, devices, nil); !retry {
		t.Error("no retry while the receiver is missing")
	}

	// Receiver back, mouse still asleep: stale, not connected.
	list, asleep = []Device{m6Device()}, true
	found, _ = Scan()
	devices = Merge(devices, found)
	if len(devices) != 1 || !devices[0].Stale || devices[0].Battery != 64 {
		t.Fatalf("receiver back, mouse asleep: %+v", devices)
	}

	// Mouse awake with a new level.
	asleep, answer = false, 61
	found, _ = Scan()
	devices = Merge(devices, found)
	if len(devices) != 1 || !devices[0].Connected || devices[0].Stale || devices[0].Battery != 61 {
		t.Fatalf("mouse back: %+v", devices)
	}
	if _, retry := RetryDelay(0, devices, nil); retry {
		t.Error("retry although everything answers")
	}
}

// Garbage, wrong reports and a silent device must end in an error, never in
// a made-up level or a hang.
func TestSimulatedBadAnswers(t *testing.T) {
	short := make([]byte, 5)
	short[0] = m6Response
	short[1] = m6Battery
	tests := []struct {
		name string
		dev  Device
		fake *fakeDevice
	}{
		{"M6 silent", m6Device(), &fakeDevice{}},
		{"M6 unrelated reports only", m6Device(), &fakeDevice{inputs: [][]byte{{1, 2, 3}, {0xFF, 0xFF}}}},
		{"M6 truncated report", m6Device(), &fakeDevice{inputs: [][]byte{short}}},
		{"M6 asleep (level 0)", m6Device(), &fakeDevice{inputs: [][]byte{m6Report(0)}}},
		{"M6 level above 100 in feature report", m6Device(), &fakeDevice{feature: m6Report(0x7F)}},
		{"Nova headset off", Device{Kind: KindSteelSeriesNova7}, &fakeDevice{inputs: [][]byte{{0xB0, 0x01, 0x50, 0x00}}}},
		{"Nova silent", Device{Kind: KindSteelSeriesNova7}, &fakeDevice{}},
		{"Nova truncated", Device{Kind: KindSteelSeriesNova7}, &fakeDevice{inputs: [][]byte{{0xB0, 0x03}}}},
		{"Nova level above 100", Device{Kind: KindSteelSeriesNova7}, &fakeDevice{inputs: [][]byte{{0xB0, 0x03, 0xC8, 0x00}}}},
		{"Nova step above 4", Device{Kind: KindSteelSeriesNova7, Approximate: true}, &fakeDevice{inputs: [][]byte{{0xB0, 0x03, 0x09, 0x00}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dev := tt.dev
			if rd, err := readFrom(&dev, tt.fake); err == nil {
				t.Errorf("got %+v, want an error", rd)
			}
		})
	}
}

// A request the device refuses (write error after wake-up) is an error too.
type failingDevice struct{ fakeDevice }

func (failingDevice) Write([]byte) (int, error) { return 0, errors.New("write failed") }
func (failingDevice) SendFeatureReport([]byte) (int, error) {
	return 0, errors.New("feature failed")
}

func TestRequestRefused(t *testing.T) {
	m6 := m6Device()
	if _, err := readFrom(&m6, &failingDevice{}); err == nil {
		t.Error("M6: want an error")
	}
	nova := Device{Kind: KindSteelSeriesNova7}
	if _, err := readFrom(&nova, &failingDevice{}); err == nil {
		t.Error("Nova: want an error")
	}
}

// A hard read error (device removed during the query) stops the read at once.
type removedDevice struct{ fakeDevice }

func (removedDevice) ReadWithTimeout([]byte, time.Duration) (int, error) {
	return 0, errors.New("The device is not connected")
}

func TestDeviceRemovedDuringRead(t *testing.T) {
	m6 := m6Device()
	start := time.Now()
	if _, err := readFrom(&m6, &removedDevice{}); err == nil {
		t.Error("want an error")
	}
	if time.Since(start) > 400*time.Millisecond {
		t.Error("kept waiting after a fatal read error")
	}
	nova := Device{Kind: KindSteelSeriesNova7}
	if _, err := readFrom(&nova, &removedDevice{}); err == nil {
		t.Error("Nova: want an error")
	}
}

// Old reports left in the queue before the answer are skipped.
func TestSkipsQueuedUnrelatedReports(t *testing.T) {
	m6 := m6Device()
	dev := &fakeDevice{inputs: [][]byte{{0x01}, {0x02, 0x03}, m6Report(33)}}
	rd, err := readFrom(&m6, dev)
	if err != nil || rd.level != 33 {
		t.Fatalf("got %+v, %v", rd, err)
	}
}

func TestMergeKeepsUnlistedDevice(t *testing.T) {
	seen := time.Now().Add(-time.Hour)
	prev := []Device{{ID: "a", Name: "A", Battery: 40, Connected: true, Charging: true, Remaining: time.Hour, Updated: seen, Paths: []string{"x"}}}
	got := Merge(prev, nil)
	if len(got) != 1 {
		t.Fatalf("got %+v", got)
	}
	d := got[0]
	if d.Connected || !d.Stale || d.Battery != 40 || d.Charging || d.Remaining != 0 || !d.Updated.Equal(seen) || d.Paths != nil {
		t.Errorf("got %+v", d)
	}

	// Forgotten after a week, and never-read devices are not kept.
	old := []Device{{ID: "a", Battery: 40, Connected: true, Updated: time.Now().Add(-8 * 24 * time.Hour)}, {ID: "b"}}
	if got := Merge(old, nil); len(got) != 0 {
		t.Errorf("got %+v, want none", got)
	}
}

func TestRetryDelay(t *testing.T) {
	ok := []Device{{Connected: true}}
	asleep := []Device{{Connected: true}, {Stale: true}}
	tests := []struct {
		name    string
		attempt int
		devs    []Device
		err     error
		want    bool
	}{
		{"all answer", 0, ok, nil, false},
		{"scan error", 0, nil, errors.New("x"), true},
		{"nothing found", 1, nil, nil, true},
		{"one device silent", 0, asleep, nil, true},
		{"gives up", len(retryDelays), nil, nil, false},
		{"negative", -1, nil, nil, false},
	}
	for _, tt := range tests {
		if _, got := RetryDelay(tt.attempt, tt.devs, tt.err); got != tt.want {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
	var total time.Duration
	for i := 0; ; i++ {
		d, again := RetryDelay(i, nil, nil)
		if !again {
			break
		}
		total += d
	}
	if total > time.Minute+30*time.Second {
		t.Errorf("retries go on for %v", total)
	}
}
