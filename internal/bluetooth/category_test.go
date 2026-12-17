package bluetooth

import "testing"

func TestCategoryOf(t *testing.T) {
	for _, tt := range []struct {
		cod, appearance uint32
		want            Category
	}{
		{0, 0, Unknown},
		{0, 0x03C1, Keyboard}, // Low Energy keyboard
		{0, 0x03C2, Mouse},
		{0, 0x0941, Headset}, // earbud
		{0x002540, 0, Keyboard},
		{0x002580, 0, Mouse},
		{0x0025C0, 0, Combo},
		{0x240404, 0, Headset},
		{0x240418, 0, Headset}, // headphones
		{0x240414, 0, Unknown}, // loudspeaker
		{0x00010C, 0, Unknown}, // laptop
	} {
		if got := categoryOf(tt.cod, tt.appearance); got != tt.want {
			t.Errorf("categoryOf(%#x, %#x) = %v, want %v", tt.cod, tt.appearance, got, tt.want)
		}
	}
}
