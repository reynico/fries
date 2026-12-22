package picture

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func TestPartialImage(t *testing.T) {
	// Two valid tiles, a lost one and an undecodable AV1 stream.
	tiles := [4][]byte{{1}, nil, {0}, {2}}
	data, err := RenderTiles(tiles, func(b []byte) (image.Image, error) {
		if b[0] == 0 {
			return nil, errors.New("bad tile")
		}
		im := image.NewRGBA(image.Rect(0, 0, 60, 80))
		fill(im, 0, 0, 60, 80, gray(100*b[0]))
		return im, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil || img.Bounds() != image.Rect(0, 0, 640, 480) {
		t.Fatal(err)
	}
	// A 3:4 portrait has 140-pixel margins. Nothing may bleed into a gap.
	for y := range 480 {
		for x := range 640 {
			if x >= 140 && x < 320 && y < 240 || x >= 320 && x < 500 && y >= 240 {
				continue
			}
			if color.RGBAModel.Convert(img.At(x, y)) != gray(0) {
				t.Fatal("nonblack gap", x, y)
			}
		}
	}
	if color.RGBAModel.Convert(img.At(200, 100)) != gray(100) || color.RGBAModel.Convert(img.At(440, 380)) != gray(200) {
		t.Fatal("wrong tile position")
	}
	if _, err := RenderTiles([4][]byte{}, nil); err == nil {
		t.Fatal("empty image")
	}
}

func TestSeams(t *testing.T) {
	m := image.NewRGBA(image.Rect(0, 0, 48, 32))
	fill(m, 0, 0, 24, 32, gray(100))
	fill(m, 24, 0, 24, 16, gray(120))
	fill(m, 24, 16, 24, 16, gray(255))
	softenSeams(m)
	if m.RGBAAt(23, 0).R <= 100 || m.RGBAAt(24, 0).R >= 120 {
		t.Fatal("visible step")
	}
	if m.RGBAAt(23, 31) != gray(100) || m.RGBAAt(24, 31) != gray(255) || m.RGBAAt(40, 0) != gray(120) {
		t.Fatal("changed hard edge or distant pixel")
	}
}
