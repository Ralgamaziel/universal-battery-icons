package tray

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/draw"
	"sync"

	"universal-battery-icons/internal/settings"
)

type iconKey struct {
	style    string // one of the settings.Style values
	level    int    // -1 = unknown
	stale    bool
	charging bool
	mono     bool // single color instead of the level gradient
	light    bool // the taskbar uses the light theme
	symbol   symbol
}

// iconSizes are the images put in each .ico: the notification area uses
// 16 px at 100 % scaling, 20 at 125 %, 24 at 150 %, 32 at 200 %...
var iconSizes = []int{16, 20, 24, 28, 32, 40, 48, 64}

// iconRenderer draws the tray icons on demand and caches them.
type iconRenderer struct {
	mu    sync.Mutex
	cache map[iconKey][]byte
}

func newIconRenderer() *iconRenderer {
	return &iconRenderer{cache: make(map[iconKey][]byte)}
}

func (r *iconRenderer) icon(k iconKey) []byte {
	r.mu.Lock()
	defer r.mu.Unlock()
	if data, ok := r.cache[k]; ok {
		return data
	}
	images := make([]*image.RGBA, 0, len(iconSizes))
	for _, size := range iconSizes {
		images = append(images, render(k, size))
	}
	data := encodeICO(images)
	r.cache[k] = data
	return data
}

// colors returns the background and text colors of an icon.
func (k iconKey) colors() (bg, fg color.RGBA) {
	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	black := color.RGBA{A: 255}
	gray := color.RGBA{R: 128, G: 128, B: 128, A: 255}
	switch {
	case k.level < 0, k.stale:
		// Unknown or last known value.
		return gray, white
	case k.charging:
		return color.RGBA{R: 64, G: 156, B: 255, A: 255}, white
	case k.mono && k.light:
		// A white icon would vanish on a light taskbar.
		return color.RGBA{R: 32, G: 32, B: 32, A: 255}, white
	case k.mono:
		return white, black
	default:
		return LevelColor(k.level), black
	}
}

// ink is the color of shapes drawn straight on the taskbar.
func (k iconKey) ink() color.RGBA {
	if k.light {
		return color.RGBA{R: 24, G: 24, B: 24, A: 255}
	}
	return color.RGBA{R: 255, G: 255, B: 255, A: 255}
}

// onTaskbar adapts a state color to a transparent icon: single-color icons
// use the ink, and on a light taskbar the bright colors are darkened to
// "percent" of their brightness.
func (k iconKey) onTaskbar(c color.RGBA, percent int) color.RGBA {
	if k.mono && !k.charging && !k.stale && k.level >= 0 {
		return k.ink()
	}
	if k.light {
		dim := func(v uint8) uint8 { return uint8(int(v) * percent / 100) }
		return color.RGBA{R: dim(c.R), G: dim(c.G), B: dim(c.B), A: c.A}
	}
	return c
}

// render draws one image of an icon in the chosen style.
func render(k iconKey, size int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	bg, fg := k.colors()
	// The transparent styles draw straight on the taskbar: the symbol takes
	// the color of its text, and the state color goes on the digits or the bar.
	accent := bg
	transparent := k.style == settings.StyleDark || k.style == settings.StyleGauge
	if transparent {
		fg = k.ink()
		// Digits are thin: they are darkened more than the gauge bar.
		accent = k.onTaskbar(accent, 65)
	} else {
		draw.Draw(img, img.Bounds(), &image.Uniform{C: bg}, image.Point{}, draw.Src)
		roundCorners(img, size/8)
	}

	switch k.style {
	case settings.StyleMarker:
		if k.symbol == noSymbol {
			drawArt(img, numberArt(k.level, 12), 2, fg)
			break
		}
		drawMarker(img, k.symbol, 1, fg)
		drawArt(img, numberArt(k.level, 11), 4, fg)
	case settings.StyleDark:
		if k.symbol == noSymbol {
			drawArt(img, numberArt(k.level, 12), 2, accent)
			break
		}
		drawMarker(img, k.symbol, 0, fg)
		drawArt(img, numberArt(k.level, 12), 3, accent)
	case settings.StyleGauge:
		if art := symbolArt[k.symbol]; art != nil {
			drawArt(img, art, 0, fg)
		} else {
			drawArt(img, numberArt(-1, 11), 0, fg)
		}
		track := color.RGBA{R: 90, G: 90, B: 90, A: 255}
		if k.light {
			track = color.RGBA{R: 180, G: 180, B: 180, A: 255}
		}
		fillRect(img, 1, 12, 15, 16, track)
		// Charging and offline bars are darkened like the others, less than text.
		if k.level >= 0 && (k.charging || k.stale) {
			accent = k.onTaskbar(bg, 85)
		}
		if k.level >= 0 {
			// The bar uses three flat colors instead of the gradient.
			if !k.mono && !k.charging && !k.stale {
				accent = k.onTaskbar(gaugeColor(k.level), 85)
			}
			// At least one pixel, so an almost empty battery still shows.
			fillRect(img, 1, 12, 1+(14*max(k.level, 7)+50)/100, 16, accent)
		}
	default: // settings.StyleDigits
		drawArt(img, numberArt(k.level, 12), 2, fg)
	}
	return img
}

// gaugeColor is the bar color of the gauge style: red from 20 % down, orange
// from 40 % down, green above.
func gaugeColor(level int) color.RGBA {
	switch {
	case level <= 20:
		return color.RGBA{R: 255, G: 70, B: 50, A: 255}
	case level <= 40:
		return color.RGBA{R: 255, G: 170, A: 255}
	}
	return color.RGBA{R: 50, G: 215, B: 90, A: 255}
}

// LevelColor goes from red (0 %) through yellow (50 %) to green (100 %).
func LevelColor(level int) color.RGBA {
	if level < 0 {
		level = 0
	}
	if level > 100 {
		level = 100
	}
	if level >= 50 {
		return color.RGBA{R: uint8((100 - level) * 255 / 50), G: 255, A: 255}
	}
	return color.RGBA{R: 255, G: uint8(level * 255 / 50), A: 255}
}

// roundCorners makes the pixels outside the rounded rectangle transparent.
func roundCorners(img *image.RGBA, radius int) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	r2 := radius * radius
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var cx, cy int
			switch {
			case x < radius && y < radius:
				cx, cy = radius-1, radius-1
			case x >= w-radius && y < radius:
				cx, cy = w-radius, radius-1
			case x < radius && y >= h-radius:
				cx, cy = radius-1, h-radius
			case x >= w-radius && y >= h-radius:
				cx, cy = w-radius, h-radius
			default:
				continue
			}
			if dx, dy := x-cx, y-cy; dx*dx+dy*dy > r2 {
				img.SetRGBA(x, y, color.RGBA{})
			}
		}
	}
}

// encodeICO builds a .ico file holding one 32-bit image per size.
func encodeICO(images []*image.RGBA) []byte {
	le := binary.LittleEndian
	var dir, data bytes.Buffer
	binary.Write(&dir, le, []uint16{0, 1, uint16(len(images))})
	offset := 6 + 16*len(images)
	for _, img := range images {
		bmp := encodeDIB(img)
		w, h := img.Bounds().Dx(), img.Bounds().Dy()
		// Width/height 0 means 256.
		dir.Write([]byte{byte(w), byte(h), 0, 0})
		binary.Write(&dir, le, []uint16{1, 32})
		binary.Write(&dir, le, []uint32{uint32(len(bmp)), uint32(offset)})
		offset += len(bmp)
		data.Write(bmp)
	}
	dir.Write(data.Bytes())
	return dir.Bytes()
}

// encodeDIB encodes one icon image: BITMAPINFOHEADER, BGRA pixels
// bottom-up, then an all-zero AND mask (the alpha channel does the work).
func encodeDIB(img *image.RGBA) []byte {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	maskSize := ((w + 31) / 32 * 4) * h
	buf := new(bytes.Buffer)
	le := binary.LittleEndian
	// Height is doubled to include the AND mask.
	binary.Write(buf, le, []uint32{40, uint32(w), uint32(h * 2)})
	binary.Write(buf, le, []uint16{1, 32})
	binary.Write(buf, le, []uint32{0, uint32(w*h*4 + maskSize), 0, 0, 0, 0})
	for y := h - 1; y >= 0; y-- {
		for x := 0; x < w; x++ {
			// Icons want straight alpha, image.RGBA holds premultiplied colors.
			p := color.NRGBAModel.Convert(img.RGBAAt(x, y)).(color.NRGBA)
			buf.Write([]byte{p.B, p.G, p.R, p.A})
		}
	}
	buf.Write(make([]byte, maskSize))
	return buf.Bytes()
}
