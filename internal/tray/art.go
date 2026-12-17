package tray

import (
	"image"
	"image/color"
	"image/draw"

	"universal-battery-icons/internal/battery"
)

// The icons are pixel art on a 16 px grid, scaled to the size Windows asks
// for: at 16 px font outlines turn thin and blurry, pixel shapes do not.

// symbol identifies the kind of device an icon stands for.
type symbol int

const (
	noSymbol symbol = iota
	mouseSymbol
	headsetSymbol
	keyboardSymbol
)

// symbolArt is the picture of the gauge style, above its bar.
var symbolArt = map[symbol][]string{
	mouseSymbol: {
		"..####..",
		".######.",
		"###..###",
		"###..###",
		"###..###",
		"########",
		"########",
		"########",
		".######.",
		"..####..",
	},
	keyboardSymbol: {
		"..............",
		"##############",
		"#............#",
		"#.##.##.##.#.#",
		"#............#",
		"#.#.##.##.##.#",
		"#............#",
		"#..########..#",
		"#............#",
		"##############",
	},
	headsetSymbol: {
		"...######...",
		".##########.",
		".##......##.",
		"##........##",
		"##........##",
		"####....####",
		"####....####",
		"####....####",
		"####....####",
		".##......##.",
	},
}

// digitArt holds the 7x12 digits.
var digitArt = [10][]string{
	{
		"..###..",
		".#####.",
		"##...##",
		"##...##",
		"##...##",
		"##...##",
		"##...##",
		"##...##",
		"##...##",
		"##...##",
		".#####.",
		"..###..",
	},
	{
		"...##..",
		"..###..",
		".####..",
		"...##..",
		"...##..",
		"...##..",
		"...##..",
		"...##..",
		"...##..",
		"...##..",
		".######",
		".######",
	},
	{
		".#####.",
		"#######",
		"##...##",
		".....##",
		".....##",
		"....##.",
		"...##..",
		"..##...",
		".##....",
		"##.....",
		"#######",
		"#######",
	},
	{
		".#####.",
		"#######",
		"##...##",
		".....##",
		".....##",
		"..####.",
		"..####.",
		".....##",
		".....##",
		"##...##",
		"#######",
		".#####.",
	},
	{
		"....##.",
		"...###.",
		"...###.",
		"..####.",
		"..#.##.",
		".##.##.",
		"##..##.",
		"#######",
		"#######",
		"....##.",
		"....##.",
		"....##.",
	},
	{
		"#######",
		"#######",
		"##.....",
		"##.....",
		"######.",
		"#######",
		".....##",
		".....##",
		".....##",
		"##...##",
		"#######",
		".#####.",
	},
	{
		"..####.",
		".#####.",
		"##.....",
		"##.....",
		"######.",
		"#######",
		"##...##",
		"##...##",
		"##...##",
		"##...##",
		"#######",
		".#####.",
	},
	{
		"#######",
		"#######",
		".....##",
		".....##",
		"....##.",
		"....##.",
		"...##..",
		"...##..",
		"..##...",
		"..##...",
		"..##...",
		"..##...",
	},
	{
		".#####.",
		"#######",
		"##...##",
		"##...##",
		"##...##",
		".#####.",
		".#####.",
		"##...##",
		"##...##",
		"##...##",
		"#######",
		".#####.",
	},
	{
		".#####.",
		"#######",
		"##...##",
		"##...##",
		"##...##",
		"#######",
		".######",
		".....##",
		".....##",
		".....##",
		".#####.",
		".####..",
	},
}

// The digits of "100" are narrower: three full-width ones do not fit.
var (
	narrowOne = []string{
		".##",
		"###",
		".##",
		".##",
		".##",
		".##",
		".##",
		".##",
		".##",
		".##",
		".##",
		".##",
	}
	narrowZero = []string{
		".###.",
		"#####",
		"##.##",
		"##.##",
		"##.##",
		"##.##",
		"##.##",
		"##.##",
		"##.##",
		"##.##",
		"#####",
		".###.",
	}
)

// unknownArt is the "?" of a device without a reading.
var unknownArt = []string{
	".#####.",
	"#######",
	"##...##",
	".....##",
	"....##.",
	"...##..",
	"...##..",
	"...##..",
	".......",
	".......",
	"...##..",
	"...##..",
}

func symbolFor(k battery.Kind) symbol {
	switch k {
	case battery.KindKeychronM6, battery.KindLogitechG502, battery.KindBluetoothMouse:
		return mouseSymbol
	case battery.KindSteelSeriesNova7, battery.KindBlackSharkV3, battery.KindLogitechG733,
		battery.KindSteelSeriesArctis7, battery.KindBluetoothHeadset:
		return headsetSymbol
	case battery.KindBluetoothKeyboard:
		return keyboardSymbol
	}
	return noSymbol
}

// numberArt returns the pixels of a level from 0 to 100, or of "?" when the
// level is unknown. rows is 12, or 11 to leave room for a marker.
func numberArt(level, rows int) []string {
	var parts [][]string
	switch {
	case level < 0:
		parts = [][]string{unknownArt}
	case level >= 100:
		parts = [][]string{narrowOne, narrowZero, narrowZero}
	case level < 10:
		parts = [][]string{digitArt[level]}
	default:
		parts = [][]string{digitArt[level/10], digitArt[level%10]}
	}
	art := make([]string, 0, len(parts[0]))
	for y := range parts[0] {
		if y == 3 && rows < len(parts[0]) {
			continue // every digit keeps its shape without its fourth row
		}
		line := parts[0][y]
		for _, p := range parts[1:] {
			line += "." + p[y]
		}
		art = append(art, line)
	}
	return art
}

// drawMarker paints the mark telling devices apart above the number: one
// bar for the mouse, two dots for the headset, three for the keyboard.
func drawMarker(img *image.RGBA, s symbol, row int, c color.RGBA) {
	switch s {
	case mouseSymbol:
		fillRect(img, 5, row, 11, row+2, c)
	case headsetSymbol:
		fillRect(img, 1, row, 5, row+2, c)
		fillRect(img, 11, row, 15, row+2, c)
	case keyboardSymbol:
		fillRect(img, 1, row, 4, row+2, c)
		fillRect(img, 6, row, 10, row+2, c)
		fillRect(img, 12, row, 15, row+2, c)
	}
}

// fillRect fills a rectangle given on the 16 px grid.
func fillRect(img *image.RGBA, x0, y0, x1, y1 int, c color.RGBA) {
	size := img.Bounds().Dx()
	px := func(v int) int { return (v*size + 8) / 16 }
	draw.Draw(img, image.Rect(px(x0), px(y0), px(x1), px(y1)), image.NewUniform(c), image.Point{}, draw.Src)
}

// drawArt paints art, centered horizontally, from the given row of the 16 px
// grid, scaled to the size of img.
func drawArt(img *image.RGBA, art []string, row int, fg color.RGBA) {
	const sub = 4 // samples per pixel side, to smooth fractional scales
	size := img.Bounds().Dx()
	scale := float64(size) / 16
	left := float64((16-len(art[0]))/2) * scale
	top := float64(row) * scale

	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			hits := 0
			for j := 0; j < sub; j++ {
				for i := 0; i < sub; i++ {
					u := (float64(x) + (float64(i)+0.5)/sub - left) / scale
					v := (float64(y) + (float64(j)+0.5)/sub - top) / scale
					if u >= 0 && v >= 0 && int(v) < len(art) && int(u) < len(art[0]) && art[int(v)][int(u)] == '#' {
						hits++
					}
				}
			}
			if hits == 0 {
				continue
			}
			bg := img.RGBAAt(x, y)
			mix := func(f, b uint8) uint8 {
				return uint8((int(f)*hits + int(b)*(sub*sub-hits)) / (sub * sub))
			}
			img.SetRGBA(x, y, color.RGBA{mix(fg.R, bg.R), mix(fg.G, bg.G), mix(fg.B, bg.B), mix(fg.A, bg.A)})
		}
	}
}
