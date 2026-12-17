package tray

import (
	"bytes"
	"image/color"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"universal-battery-icons/internal/battery"
	"universal-battery-icons/internal/i18n"
	"universal-battery-icons/internal/settings"
)

func TestFitTooltip(t *testing.T) {
	short := "Keychron M6 : 45 %\nSteelSeries Nova 7 : 97 %"
	if got := fitTooltip(short); got != short {
		t.Fatalf("short tooltip changed: %q", got)
	}

	long := strings.Repeat("é⚡", 100)
	got := fitTooltip(long)
	if n := len(utf16.Encode([]rune(got))); n > 127 {
		t.Fatalf("tooltip is %d UTF-16 units, max 127", n)
	}
	if !strings.HasSuffix(got, "…") {
		t.Fatalf("truncated tooltip should end with an ellipsis: %q", got)
	}
}

func TestLevelColor(t *testing.T) {
	if c := LevelColor(0); c.R != 255 || c.G != 0 {
		t.Errorf("0 %%: %+v, want red", c)
	}
	if c := LevelColor(50); c.R != 255 || c.G != 255 {
		t.Errorf("50 %%: %+v, want yellow", c)
	}
	if c := LevelColor(100); c.R != 0 || c.G != 255 {
		t.Errorf("100 %%: %+v, want green", c)
	}
	if c := LevelColor(150); c != LevelColor(100) {
		t.Errorf("values above 100 should be clamped")
	}
}

func TestIconContainsEverySize(t *testing.T) {
	r := newIconRenderer()
	want := 6
	for _, size := range iconSizes {
		want += 16 + 40 + size*size*4 + ((size+31)/32*4)*size
	}
	for _, k := range []iconKey{{level: 100}, {level: 7}, {level: -1}, {level: 45, charging: true}} {
		ico := r.icon(k)
		if len(ico) != want {
			t.Errorf("icon %+v: %d bytes, want %d", k, len(ico), want)
		}
		if n := int(ico[4]) | int(ico[5])<<8; n != len(iconSizes) {
			t.Errorf("icon %+v holds %d images, want %d", k, n, len(iconSizes))
		}
	}
}

func TestIconColors(t *testing.T) {
	white := color.RGBA{255, 255, 255, 255}
	tests := []struct {
		name string
		key  iconKey
		bg   func(color.RGBA) bool
	}{
		{"mono on dark taskbar is white", iconKey{level: 50, mono: true}, func(c color.RGBA) bool { return c == white }},
		{"mono on light taskbar is dark", iconKey{level: 50, mono: true, light: true}, func(c color.RGBA) bool { return c.R < 64 && c.G < 64 && c.B < 64 }},
		{"charging is blue", iconKey{level: 50, charging: true}, func(c color.RGBA) bool { return c.B > c.R && c.B > c.G }},
		{"unknown is gray", iconKey{level: -1, light: true}, func(c color.RGBA) bool { return c.R == c.G && c.G == c.B && c.R > 64 && c.R < 200 }},
		{"gradient", iconKey{level: 100}, func(c color.RGBA) bool { return c == LevelColor(100) }},
	}
	for _, tt := range tests {
		if bg, _ := tt.key.colors(); !tt.bg(bg) {
			t.Errorf("%s: background %+v", tt.name, bg)
		}
	}
}

func TestIconDevices(t *testing.T) {
	tests := []struct {
		name      string
		shown     []int
		active    int
		perDevice bool
		want      []int
	}{
		{"nothing plugged in", nil, -1, true, []int{-1}},
		{"single icon shows the chosen device", []int{0, 1}, 1, false, []int{1}},
		{"one icon per device, in scan order", []int{0, 1}, 1, true, []int{0, 1}},
		{"one device only", []int{0}, 0, true, []int{0}},
		{"a hidden device has no icon", []int{1, 2}, 1, true, []int{1, 2}},
	}
	for _, tt := range tests {
		if got := iconDevices(tt.shown, tt.active, tt.perDevice); !slices.Equal(got, tt.want) {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestIconStyles(t *testing.T) {
	styles := []string{settings.StyleDigits, settings.StyleMarker, settings.StyleDark, settings.StyleGauge}
	for _, size := range iconSizes {
		var seen [][]byte
		for _, style := range styles {
			pix := render(iconKey{style: style, level: 45, symbol: mouseSymbol}, size).Pix
			for _, other := range seen {
				if bytes.Equal(pix, other) {
					t.Errorf("%d px: style %s looks like another one", size, style)
				}
			}
			seen = append(seen, pix)

			headset := render(iconKey{style: style, level: 45, symbol: headsetSymbol}, size).Pix
			if told := !bytes.Equal(pix, headset); told != (style != settings.StyleDigits) {
				t.Errorf("%d px, style %s: devices told apart = %v", size, style, told)
			}
			if bytes.Equal(pix, render(iconKey{style: style, level: 90, symbol: mouseSymbol}, size).Pix) {
				t.Errorf("%d px, style %s: the level does not show", size, style)
			}
		}
	}
}

func TestNumberArt(t *testing.T) {
	for level := -1; level <= 100; level++ {
		for _, rows := range []int{11, 12} {
			art := numberArt(level, rows)
			if len(art) != rows {
				t.Fatalf("level %d: %d rows, want %d", level, len(art), rows)
			}
			for _, row := range art {
				if len(row) != len(art[0]) || len(row) > 16 {
					t.Fatalf("level %d: bad row %q", level, row)
				}
			}
		}
	}
}

func TestGaugeColor(t *testing.T) {
	red, orange, green := gaugeColor(0), gaugeColor(30), gaugeColor(100)
	if red == orange || orange == green {
		t.Fatal("the three steps must differ")
	}
	for level, want := range map[int]color.RGBA{20: red, 21: orange, 40: orange, 41: green} {
		if got := gaugeColor(level); got != want {
			t.Errorf("%d %%: %+v, want %+v", level, got, want)
		}
		// The bar of the icon uses that color.
		icon := render(iconKey{style: settings.StyleGauge, level: level, symbol: mouseSymbol}, 16)
		if got := icon.RGBAAt(1, 13); got != want {
			t.Errorf("%d %%: bar is %+v, want %+v", level, got, want)
		}
	}
}

func TestTransparentStyles(t *testing.T) {
	for _, style := range []string{settings.StyleDark, settings.StyleGauge} {
		for _, light := range []bool{false, true} {
			icon := render(iconKey{style: style, level: 90, symbol: headsetSymbol, light: light}, 16)
			if a := icon.RGBAAt(0, 0).A; a != 0 {
				t.Errorf("%s: the background has alpha %d", style, a)
			}
			opaque := 0
			for y := 0; y < 16; y++ {
				for x := 0; x < 16; x++ {
					c := icon.RGBAAt(x, y)
					if c.A != 255 {
						continue
					}
					opaque++
					// Nothing near white on a light bar, or near black on a dark one.
					sum := int(c.R) + int(c.G) + int(c.B)
					if light && sum > 600 || !light && sum < 200 {
						t.Fatalf("%s light=%v: unreadable pixel %+v", style, light, c)
					}
				}
			}
			if opaque < 30 {
				t.Errorf("%s: only %d pixels drawn", style, opaque)
			}
		}
	}
}

func TestLightIcon(t *testing.T) {
	if !lightIcon(settings.ThemeLight, false) || lightIcon(settings.ThemeDark, true) ||
		!lightIcon(settings.ThemeAuto, true) || lightIcon(settings.ThemeAuto, false) {
		t.Fatal("wrong theme resolution")
	}
}

func TestHideOffDevices(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	devs := []battery.Device{
		{ID: "a", Connected: true},
		{ID: "b", Stale: true, Updated: now.Add(-2 * time.Hour)},
		{ID: "c"}, // never answered
	}
	clear(offSince)
	defer clear(offSince)
	trackOffLocked(devs, now)

	if got := shownDevices(devs, offSince, true, now); !slices.Equal(got, []int{0, 2}) {
		t.Errorf("after the first scan: %v", got)
	}
	if got := shownDevices(devs, offSince, true, now.Add(hideAfter)); !slices.Equal(got, []int{0}) {
		t.Errorf("an hour later: %v", got)
	}
	if got := shownDevices(devs, offSince, false, now.Add(hideAfter)); len(got) != 3 {
		t.Errorf("option off: %v", got)
	}
	if got := activeIndex(devs, []int{0}, "b"); got != 0 {
		t.Errorf("a hidden chosen device gives way: %d", got)
	}
}

// The menu tables are translated on use, out of reach of the i18n test.
func TestMenuTablesAreTranslated(t *testing.T) {
	i18n.Init(i18n.English)
	defer i18n.Init(i18n.French)
	var texts []string
	for _, s := range iconStyles {
		texts = append(texts, s.label, s.hint)
	}
	for _, theme := range iconThemes {
		texts = append(texts, theme.label)
	}
	for _, text := range texts {
		if i18n.T(text) == text {
			t.Errorf("no English for %q", text)
		}
	}
}
