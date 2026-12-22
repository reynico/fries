package picture

import (
	"bytes"
	"errors"
	"image"
	"image/draw"
	"image/png"
	"math"
)

// RenderTiles joins the received quadrants into a 640 × 480 PNG.
// Missing or undecodable quadrants stay black.
func RenderTiles(tiles [4][]byte, decode func([]byte) (image.Image, error)) ([]byte, error) {
	var src *image.RGBA
	for i, b := range tiles {
		if len(b) == 0 {
			continue
		}
		im, err := decode(b)
		if err != nil {
			continue
		}
		size := im.Bounds().Size()
		if size.X < 1 || size.Y < 1 || size.X > 320 || size.Y > 240 {
			continue
		}
		if src == nil {
			src = image.NewRGBA(image.Rectangle{Max: size.Mul(2)})
		}
		if size.Mul(2) != src.Rect.Max {
			return nil, errors.New("inconsistent tile dimensions")
		}
		at := image.Pt(i%2*size.X, i/2*size.Y)
		draw.Draw(src, image.Rectangle{Min: at, Max: at.Add(size)}, im, im.Bounds().Min, draw.Src)
	}
	if src == nil {
		return nil, errors.New("no decodable AV1 tiles")
	}
	// Full-size cards can be lossless. Keep their original pixels.
	if src.Rect.Dx() <= 360 && src.Rect.Dy() <= 270 {
		softenSeams(src)
	}
	var buf bytes.Buffer
	err := png.Encode(&buf, scaleTiles(src))
	return buf.Bytes(), err
}

// Ease small color jumps at joins. Stop at edges and missing quadrants.
func softenSeams(m *image.RGBA) {
	w, h := m.Rect.Dx(), m.Rect.Dy()
	smooth := func(k, step, radius int) {
		p := m.Pix
		if p[k+3] == 0 || p[k-step+3] == 0 {
			return
		}
		for c := range 3 {
			a, b := k-step+c, k+c
			d := int(p[b]) - int(p[a])
			if d > 60 || d < -60 {
				continue
			}
			taper := func(i, step, delta int) {
				base := int(p[i])
				for j := range radius {
					v := int(p[i])
					if v-base > 20 || base-v > 20 {
						break
					}
					p[i] = byte(min(255, max(0, v+delta*(radius-j)/(2*radius+1))))
					i += step
				}
			}
			taper(a, -step, d)
			taper(b, step, -d)
		}
	}
	for y := range h {
		smooth(m.PixOffset(w/2, y), 4, min(w/2, 8))
	}
	for x := range w {
		smooth(m.PixOffset(x, h/2), m.Stride, min(h/2, 8))
	}
}

// Bilinear interpolation ignores missing neighbors and never paints inside a gap.
func scaleTiles(src *image.RGBA) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, 640, 480))
	draw.Draw(dst, dst.Rect, image.Black, image.Point{}, draw.Src)
	w, h := src.Rect.Dx(), src.Rect.Dy()
	scale := min(640/float64(w), 480/float64(h))
	dw, dh := int(math.Round(scale*float64(w))), int(math.Round(scale*float64(h)))
	for y := range dh {
		fy := max(0, (float64(y)+.5)*float64(h)/float64(dh)-.5)
		for x := range dw {
			fx := max(0, (float64(x)+.5)*float64(w)/float64(dw)-.5)
			if src.Pix[src.PixOffset(int(fx+.5), int(fy+.5))+3] == 0 {
				continue
			}
			ix, iy := int(fx), int(fy)
			rx, ry := fx-float64(ix), fy-float64(iy)
			right, bottom := min(ix+1, w-1), min(iy+1, h-1)
			a, b := src.PixOffset(ix, iy), src.PixOffset(right, iy)
			c, d := src.PixOffset(ix, bottom), src.PixOffset(right, bottom)
			p := src.Pix
			value := func(k int) float64 {
				top := (1-rx)*float64(p[a+k]) + rx*float64(p[b+k])
				bot := (1-rx)*float64(p[c+k]) + rx*float64(p[d+k])
				return (1-ry)*top + ry*bot
			}
			alpha := value(3)
			offset := dst.PixOffset(x+(640-dw)/2, y+(480-dh)/2)
			for k := range 3 {
				dst.Pix[offset+k] = byte(value(k)*255/alpha + .5)
			}
		}
	}
	return dst
}
