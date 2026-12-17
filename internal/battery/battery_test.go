package battery

import (
	"errors"
	"testing"
	"time"

	"universal-battery-icons/internal/bluetooth"
	"universal-battery-icons/internal/hid"
)

// m6Report builds a B4 06 report whose battery byte is b.
func m6Report(b byte) []byte {
	r := make([]byte, 32)
	r[0], r[1] = m6Response, m6Battery
	r[m6BatteryOffset] = b
	return r
}

func TestMatchM6Report(t *testing.T) {
	report := m6Report(0x29)
	withZero := append([]byte{0x00}, report...)
	tests := []struct {
		name string
		data []byte
		ok   bool
	}{
		{"plain", report, true},
		{"leading zero report ID", withZero, true},
		{"other report", []byte{0xB4, 0x07, 0x01}, false},
		{"empty", nil, false},
		{"too short", []byte{0x00, 0xB4}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := matchM6Report(tt.data)
			if ok != tt.ok {
				t.Fatalf("ok = %v, want %v", ok, tt.ok)
			}
			if ok && (got[0] != m6Response || got[m6BatteryOffset] != 0x29) {
				t.Fatalf("report not aligned on B4: % X", got[:4])
			}
		})
	}
}

func TestParseM6Battery(t *testing.T) {
	tests := []struct {
		name     string
		report   []byte
		level    int
		charging bool
		wantErr  bool
	}{
		{"41 %", m6Report(0x29), 41, false, false},
		{"100 %", m6Report(100), 100, false, false},
		{"charging bit", m6Report(0x80 | 55), 55, true, false},
		{"asleep (0)", m6Report(0x00), 0, false, true},
		{"above 100", m6Report(101), 0, false, true},
		{"too short", []byte{0xB4, 0x06, 0x01}, 0, false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rd, err := parseM6Battery(tt.report)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if err == nil && (rd.level != tt.level || rd.charging != tt.charging) {
				t.Fatalf("got %+v, want level %d charging %v", rd, tt.level, tt.charging)
			}
		})
	}
}

func TestParseNova7Status(t *testing.T) {
	tests := []struct {
		name     string
		data     []byte
		raw      bool
		ok       bool
		level    int
		charging bool
		wantErr  bool
	}{
		{"2026 model, on battery", []byte{0xB0, 0x03, 0x60, 0x03}, true, true, 96, false, false},
		{"2026 model, charging", []byte{0xB0, 0x03, 0x32, 0x01}, true, true, 50, true, false},
		{"leading zero report ID", []byte{0x00, 0xB0, 0x03, 0x64, 0x00}, true, true, 100, false, false},
		{"original model, 3 steps", []byte{0xB0, 0x03, 0x03, 0x00}, false, true, 75, false, false},
		{"original model, invalid step", []byte{0xB0, 0x03, 0x05, 0x00}, false, true, 0, false, true},
		{"headset off", []byte{0xB0, 0x01, 0x00, 0x00}, true, true, 0, false, true},
		{"percentage above 100", []byte{0xB0, 0x03, 0x65, 0x00}, true, true, 0, false, true},
		{"unrelated report", []byte{0xB7, 0x03, 0x60, 0x00}, true, false, 0, false, false},
		{"too short", []byte{0xB0, 0x03}, true, false, 0, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rd, ok, err := parseNova7Status(tt.data, tt.raw)
			if ok != tt.ok || (err != nil) != tt.wantErr {
				t.Fatalf("ok = %v err = %v, want ok %v wantErr %v", ok, err, tt.ok, tt.wantErr)
			}
			if ok && err == nil && (rd.level != tt.level || rd.charging != tt.charging) {
				t.Fatalf("got %+v, want level %d charging %v", rd, tt.level, tt.charging)
			}
		})
	}
}

// fakeDevice answers from a list of input reports and an optional feature report.
type fakeDevice struct {
	featureErr error // error returned by SendFeatureReport
	writes     int   // output reports sent
	inputs     [][]byte
	feature    []byte // answer to GetFeatureReport
}

func (f *fakeDevice) Write(b []byte) (int, error) { f.writes++; return len(b), nil }

func (f *fakeDevice) ReadWithTimeout(p []byte, _ time.Duration) (int, error) {
	if len(f.inputs) == 0 {
		time.Sleep(time.Millisecond)
		return 0, hid.ErrTimeout
	}
	n := copy(p, f.inputs[0])
	f.inputs = f.inputs[1:]
	return n, nil
}

func (f *fakeDevice) SendFeatureReport(b []byte) (int, error) {
	if f.featureErr != nil {
		return 0, f.featureErr
	}
	return len(b), nil
}

func (f *fakeDevice) GetFeatureReport(p []byte) (int, error) {
	if f.feature == nil {
		return 0, errors.New("no feature report")
	}
	return copy(p, f.feature), nil
}

func TestReadM6(t *testing.T) {
	m6 := &Device{Kind: KindKeychronM6}

	t.Run("input report after unrelated ones", func(t *testing.T) {
		dev := &fakeDevice{inputs: [][]byte{{0x01, 0x02}, m6Report(45)}}
		rd, err := readFrom(m6, dev)
		if err != nil || rd.level != 45 {
			t.Fatalf("got %+v, %v", rd, err)
		}
		if dev.writes != 0 {
			t.Fatalf("output fallback used although the feature request worked")
		}
	})

	t.Run("output fallback and feature answer", func(t *testing.T) {
		dev := &fakeDevice{featureErr: errors.New("refused"), feature: m6Report(30)}
		rd, err := readFrom(m6, dev)
		if err != nil || rd.level != 30 {
			t.Fatalf("got %+v, %v", rd, err)
		}
		if dev.writes != 1 {
			t.Fatalf("writes = %d, want 1", dev.writes)
		}
	})

	t.Run("no answer", func(t *testing.T) {
		if _, err := readFrom(m6, &fakeDevice{}); err == nil {
			t.Fatal("expected a timeout error")
		}
	})
}

func TestReadNova7(t *testing.T) {
	nova := &Device{Kind: KindSteelSeriesNova7}
	dev := &fakeDevice{inputs: [][]byte{{0x07, 0x00}, {0xB0, 0x03, 0x61, 0x03}}}
	rd, err := readFrom(nova, dev)
	if err != nil || rd.level != 97 || rd.charging {
		t.Fatalf("got %+v, %v", rd, err)
	}
	if dev.writes != 1 {
		t.Fatalf("writes = %d, want 1", dev.writes)
	}

	original := &Device{Kind: KindSteelSeriesNova7, Approximate: true}
	rd, err = readFrom(original, &fakeDevice{inputs: [][]byte{{0xB0, 0x03, 0x02, 0x01}}})
	if err != nil || rd.level != 50 || !rd.charging {
		t.Fatalf("original model: got %+v, %v", rd, err)
	}
}

func TestMerge(t *testing.T) {
	seen := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	previous := []Device{
		{ID: "a", Battery: 40, Connected: true, Updated: seen},
		{ID: "b", Battery: 80, Connected: true},
	}
	current := []Device{
		{ID: "a"},                               // stopped answering
		{ID: "b", Battery: 79, Connected: true}, // fresh reading
		{ID: "c"},                               // new, never read
	}
	got := Merge(previous, current)

	if !got[0].Stale || got[0].Battery != 40 || !got[0].Updated.Equal(seen) {
		t.Errorf("a: got %+v, want stale 40 %%", got[0])
	}
	if got[1].Stale || got[1].Battery != 79 {
		t.Errorf("b: got %+v, want fresh 79 %%", got[1])
	}
	if got[2].HasLevel() {
		t.Errorf("c: got %+v, want no level", got[2])
	}

	// A stale value is carried over again on the next failed poll.
	again := Merge(got, []Device{{ID: "a"}})
	if !again[0].Stale || again[0].Battery != 40 {
		t.Errorf("second poll: got %+v", again[0])
	}
}

func TestLevelText(t *testing.T) {
	tests := []struct {
		d    Device
		want string
	}{
		{Device{}, "?"},
		{Device{Connected: true, Battery: 45}, "45 %"},
		{Device{Connected: true, Battery: 75, Approximate: true}, "~75 %"},
		{Device{Connected: true, Battery: 60, Charging: true}, "60 % ⚡"},
		{Device{Stale: true, Battery: 30}, "30 %"},
	}
	for _, tt := range tests {
		if got := tt.d.LevelText(); got != tt.want {
			t.Errorf("LevelText(%+v) = %q, want %q", tt.d, got, tt.want)
		}
	}
}

func TestDetail(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		d    Device
		want string
	}{
		{Device{Connected: true, Battery: 50}, ""},
		{Device{Connected: true, Battery: 50, Remaining: 70 * time.Hour}, "≈ 70 h d'utilisation"},
		{Device{Connected: true, Battery: 50, Remaining: 5 * time.Hour}, "≈ 5 h d'utilisation"},
		{Device{Connected: true, Battery: 50, Remaining: 20 * time.Minute}, "≈ 20 min d'utilisation"},
		{Device{Connected: true, Charging: true, Remaining: 5 * time.Hour}, ""},
		{Device{Stale: true, Battery: 40, Updated: now.Add(-2 * time.Hour)}, "hors ligne, il y a 2 h"},
		{Device{Stale: true, Battery: 40, Updated: now.Add(-20 * time.Second)}, "hors ligne, à l'instant"},
		{Device{Stale: true, Battery: 40}, "hors ligne"},
	}
	for _, tt := range tests {
		if got := tt.d.Detail(now); got != tt.want {
			t.Errorf("Detail(%+v) = %q, want %q", tt.d, got, tt.want)
		}
	}
}

func TestBlackSharkQuery(t *testing.T) {
	q := blackSharkQuery()
	if len(q) != 64 || q[10] != 0x21 || q[62] != 0xC7 {
		t.Fatalf("query = % X", q)
	}
}

func TestParseBlackShark(t *testing.T) {
	report := func(class, kind, level byte) []byte {
		r := make([]byte, 64)
		r[0], r[10], r[11], r[12], r[13] = 0x02, class, kind, 1, level
		return r
	}
	for _, tt := range []struct {
		data  []byte
		level int
		ok    bool
	}{
		{report(0x21, 0x01, 35), 35, true},
		{report(0x21, 0x02, 69), 69, true},
		{report(0x21, 0x01, 0xFF), 255, true},
		{report(0x5C, 0x01, 35), 0, false},
		{[]byte{0x02, 0x02}, 0, false},
	} {
		if level, ok := parseBlackShark(tt.data); level != tt.level || ok != tt.ok {
			t.Errorf("parseBlackShark = %d, %v; want %d, %v", level, ok, tt.level, tt.ok)
		}
	}
}

func TestBluetoothKind(t *testing.T) {
	for name, want := range map[string]Kind{
		"Akko 5075B Plus-1": KindBluetoothKeyboard,
		"UGREEN Mouse":      KindBluetoothMouse,
		"Arctis Nova 7":     KindBluetoothHeadset,
		"Telephone":         KindBluetoothOther,
	} {
		if got := bluetoothKind(name); got != want {
			t.Errorf("bluetoothKind(%q) = %v, want %v", name, got, want)
		}
	}
}

// What the device declares wins over its name, which is the fallback.
func TestDeclaredKind(t *testing.T) {
	for _, tt := range []struct {
		category bluetooth.Category
		name     string
		want     Kind
	}{
		{bluetooth.Keyboard, "MX Keys", KindBluetoothKeyboard},
		{bluetooth.Unknown, "Akko 5075B Plus", KindBluetoothKeyboard},
		{bluetooth.Unknown, "MX Keys", KindBluetoothOther},
		{bluetooth.Combo, "K400", KindBluetoothKeyboard},
		{bluetooth.Combo, "G502", KindBluetoothMouse},
		{bluetooth.Mouse, "Keychron K2", KindBluetoothMouse},
	} {
		if got := declaredKind(tt.category, tt.name); got != tt.want {
			t.Errorf("declaredKind(%v, %q) = %v, want %v", tt.category, tt.name, got, tt.want)
		}
	}
}
