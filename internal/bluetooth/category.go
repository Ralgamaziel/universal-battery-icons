package bluetooth

// Category is the kind of device a Bluetooth device declares to be.
type Category int

const (
	Unknown Category = iota
	Keyboard
	Mouse
	// Combo is a keyboard with a pointing device; some mice with extra keys
	// declare it too.
	Combo
	Headset
)

// categoryOf reads the Low Energy appearance, or else the classic class of
// device. Both are 0 when unknown. The values come from the Bluetooth
// Assigned Numbers.
func categoryOf(cod, appearance uint32) Category {
	switch {
	case appearance == 0x03C1:
		return Keyboard
	case appearance == 0x03C2:
		return Mouse
	case appearance>>6 == 0x25: // wearable audio: earbuds, headset, headphones
		return Headset
	}
	major, minor := cod>>8&0x1F, cod>>2&0x3F
	switch major {
	case 0x05: // peripheral: the two high bits of minor say which
		switch minor >> 4 {
		case 1:
			return Keyboard
		case 2:
			return Mouse
		case 3:
			return Combo
		}
	case 0x04: // audio and video: headset, hands-free, headphones
		if minor == 1 || minor == 2 || minor == 6 {
			return Headset
		}
	}
	return Unknown
}
