package picture

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"

	"github.com/reynico/fries/burst"
)

func gray(v byte) color.RGBA { return color.RGBA{v, v, v, 255} }

var barColors = []color.RGBA{
	gray(191), {191, 191, 0, 255}, {0, 191, 191, 255}, {0, 191, 0, 255},
	{191, 0, 191, 255}, {191, 0, 0, 255}, {0, 0, 191, 255},
}

func fill(m *image.RGBA, x, y, w, h int, c color.RGBA) {
	draw.Draw(m, image.Rect(x, y, x+w, y+h), image.NewUniform(c), image.Point{}, draw.Src)
}

// Five bits per row. The slashed zero distinguishes it from O.
var glyphs = map[string][7]byte{
	"A": {14, 17, 17, 31, 17, 17, 17},
	"B": {30, 17, 17, 30, 17, 17, 30},
	"C": {14, 17, 16, 16, 16, 17, 14},
	"D": {30, 17, 17, 17, 17, 17, 30},
	"E": {31, 16, 16, 30, 16, 16, 31},
	"F": {31, 16, 16, 30, 16, 16, 16},
	"G": {14, 17, 16, 23, 17, 17, 15},
	"H": {17, 17, 17, 31, 17, 17, 17},
	"I": {14, 4, 4, 4, 4, 4, 14},
	"J": {7, 2, 2, 2, 2, 18, 12},
	"K": {17, 18, 20, 24, 20, 18, 17},
	"L": {16, 16, 16, 16, 16, 16, 31},
	"M": {17, 27, 21, 21, 17, 17, 17},
	"N": {17, 25, 25, 21, 19, 19, 17},
	"O": {14, 17, 17, 17, 17, 17, 14},
	"P": {30, 17, 17, 30, 16, 16, 16},
	"Q": {14, 17, 17, 17, 21, 18, 13},
	"R": {30, 17, 17, 30, 20, 18, 17},
	"S": {15, 16, 16, 14, 1, 1, 30},
	"T": {31, 4, 4, 4, 4, 4, 4},
	"U": {17, 17, 17, 17, 17, 17, 14},
	"V": {17, 17, 17, 17, 17, 10, 4},
	"W": {17, 17, 17, 21, 21, 21, 10},
	"X": {17, 17, 10, 4, 10, 17, 17},
	"Y": {17, 17, 10, 4, 4, 4, 4},
	"Z": {31, 1, 2, 4, 8, 16, 31},
	"0": {14, 17, 19, 21, 25, 17, 14},
	"1": {4, 12, 4, 4, 4, 4, 14},
	"2": {14, 17, 1, 2, 4, 8, 31},
	"3": {30, 1, 1, 14, 1, 1, 30},
	"4": {2, 6, 10, 18, 31, 2, 2},
	"5": {31, 16, 16, 30, 1, 1, 30},
	"6": {14, 16, 16, 30, 17, 17, 14},
	"7": {31, 1, 2, 4, 8, 8, 8},
	"8": {14, 17, 17, 14, 17, 17, 14},
	"9": {14, 17, 17, 15, 1, 1, 14},
	"/": {1, 1, 2, 4, 8, 16, 16},
}

func label(m *image.RGBA, call string, cx, cy, scale int) {
	left := cx - (6*len(call)-1)*scale/2
	for i, ch := range call {
		for row, bits := range glyphs[string(ch)] {
			for col := range 5 {
				if bits&(16>>col) != 0 {
					fill(m, left+(6*i+col)*scale, cy-7*scale/2+row*scale, scale, scale, gray(255))
				}
			}
		}
	}
}

func testCard(call string) *image.RGBA {
	m := image.NewRGBA(image.Rect(0, 0, 640, 480))
	fill(m, 0, 0, 640, 480, gray(12))
	for i, c := range barColors {
		left, right := i*640/7, (i+1)*640/7
		fill(m, left, 0, right-left, 240, c)
		if i%2 == 0 {
			fill(m, left, 240, right-left, 32, barColors[6-i])
		}
	}
	scale := min(16, 608/max(1, 6*len(call)-1))
	label(m, call, 320, 344, scale)
	for i := range 16 {
		fill(m, i*40, 416, 40, 64, gray(byte(17*i)))
	}
	return m
}

// ColorBars returns a 640 × 480 PNG labeled with the station callsign.
func ColorBars(call string) ([]byte, error) {
	if call == "" {
		call = "N0CALL"
	}
	call, err := burst.NormalizeCallsign(call)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	err = png.Encode(&b, testCard(call))
	return b.Bytes(), err
}
