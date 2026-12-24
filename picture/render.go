package picture

import (
	"errors"
	"image"
	"image/draw"
	"math"

	"github.com/reynico/fries/burst"
)

// Render fits a decoded image into 640 × 480.
func Render(f burst.Frame, decode func([]byte) (image.Image, error)) (*image.RGBA, error) {
	if len(f.Payload) == 0 {
		return nil, errors.New("invalid AV1 image")
	}
	im, err := decode(f.Payload)
	if err != nil {
		return nil, err
	}
	size := im.Bounds().Size()
	if size.X < 1 || size.Y < 1 || size.X > 640 || size.Y > 480 {
		return nil, errors.New("invalid AV1 image")
	}
	src := image.NewRGBA(image.Rectangle{Max: size})
	draw.Draw(src, src.Rect, im, im.Bounds().Min, draw.Src)
	// Full-size cards can be lossless. Keep their original pixels.
	if size == image.Pt(640, 480) && src.Opaque() {
		return src, nil
	}
	return scaleImage(src), nil
}

// Bilinear interpolation onto a black canvas.
func scaleImage(src *image.RGBA) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, 640, 480))
	draw.Draw(dst, dst.Rect, image.Black, image.Point{}, draw.Src)
	w, h := src.Rect.Dx(), src.Rect.Dy()
	scale := min(640/float64(w), 480/float64(h))
	dw, dh := int(math.Round(scale*float64(w))), int(math.Round(scale*float64(h)))
	for y := range dh {
		fy := max(0, (float64(y)+.5)*float64(h)/float64(dh)-.5)
		for x := range dw {
			fx := max(0, (float64(x)+.5)*float64(w)/float64(dw)-.5)
			ix, iy := int(fx), int(fy)
			rx, ry := fx-float64(ix), fy-float64(iy)
			right, bottom := min(ix+1, w-1), min(iy+1, h-1)
			a, b := src.PixOffset(ix, iy), src.PixOffset(right, iy)
			c, d := src.PixOffset(ix, bottom), src.PixOffset(right, bottom)
			p := src.Pix
			offset := dst.PixOffset(x+(640-dw)/2, y+(480-dh)/2)
			for k := range 3 {
				top := (1-rx)*float64(p[a+k]) + rx*float64(p[b+k])
				bot := (1-rx)*float64(p[c+k]) + rx*float64(p[d+k])
				dst.Pix[offset+k] = byte((1-ry)*top + ry*bot + .5)
			}
		}
	}
	return dst
}
