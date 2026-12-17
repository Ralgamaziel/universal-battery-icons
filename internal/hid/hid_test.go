package hid

import "testing"

func TestInterfaceNumber(t *testing.T) {
	tests := map[string]int{
		`\\?\HID#VID_1038&PID_22A1&MI_03#8&2d3eacdd&0&0000#{4d1e55b2-f16f-11cf-88cb-001111000030}`:       3,
		`\\?\HID#VID_3434&PID_D026&MI_01&Col02#9&385f03aa&0&0001#{4d1e55b2-f16f-11cf-88cb-001111000030}`: 1,
		`\\?\hid#vid_046d&pid_c52b&mi_0a#7&1&0&0000`:                                                     10,
		`\\?\HID#VID_045E&PID_0800#7&1&0&0000#{4d1e55b2-f16f-11cf-88cb-001111000030}`:                    -1,
		`\\?\HID#VID_045E&PID_0800&MI_`:                                                                  -1,
	}
	for path, want := range tests {
		if got := InterfaceNumber(path); got != want {
			t.Errorf("InterfaceNumber(%q) = %d, want %d", path, got, want)
		}
	}
}
