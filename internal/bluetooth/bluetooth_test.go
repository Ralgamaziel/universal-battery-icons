package bluetooth

import "testing"

func TestAddress(t *testing.T) {
	for id, want := range map[string]string{
		`BTHENUM\DEV_A1B2C3D4E5F6\7&1A2B&0&BLUETOOTHDEVICE_A1B2C3D4E5F6`:                                       "A1B2C3D4E5F6",
		`BTHENUM\{0000111E-0000-1000-8000-00805F9B34FB}_VID&00010075_PID&0100\7&2A&0&A1B2C3D4E5F6_C00000000`:   "A1B2C3D4E5F6",
		`BTHLEDEVICE\{0000180F-0000-1000-8000-00805F9B34FB}_DEV_VID&02046D_PID&B023_REV&0012_d4e5f6a1b2c3\8&1`: "D4E5F6A1B2C3",
		`BTHENUM\{00001200-0000-1000-8000-00805F9B34FB}_LOCALMFG&000F\7&1&0&000000000000_00000000`:             "",
	} {
		if got := address(id); got != want {
			t.Errorf("address(%q) = %q, want %q", id, got, want)
		}
	}
}

func TestGroup(t *testing.T) {
	nodes := []node{
		// A headset: the level is on its hands-free service.
		{`BTHENUM\DEV_A1B2C3D4E5F6\7&1`, "Arctis Nova 7", -1, true, 0x240404, 0},
		{`BTHENUM\{0000111E-0000-1000-8000-00805F9B34FB}_VID&1\7&2&0&A1B2C3D4E5F6_C00000000`, "Hands-Free", 80, false, 0, 0},
		// Switched off: Windows keeps its last level.
		{`BTHLE\DEV_112233445566\7&3`, "Souris", 40, false, 0, 0},
		// Connected, without a battery level.
		{`BTHLE\DEV_665544332211\7&4`, "Enceinte", -1, true, 0, 0},
	}
	got := group(nodes)
	want := Device{Address: "A1B2C3D4E5F6", Name: "Arctis Nova 7", Battery: 80, Category: Headset}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("group() = %+v, want [%+v]", got, want)
	}
}
