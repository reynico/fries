package picture

import (
	"errors"
	"image"
	"testing"

	"github.com/reynico/fries/burst"
)

func TestRender(t *testing.T) {
	// The first byte selects the decoded width.
	decode := func(b []byte) (image.Image, error) {
		if b[0] == 0 {
			return nil, errors.New("bad stream")
		}
		w := 10 * int(b[0])
		im := image.NewRGBA(image.Rect(0, 0, w, 80))
		fill(im, 0, 0, w, 80, gray(100))
		return im, nil
	}
	img, err := Render(burst.Frame{Mode: burst.QPSK, Payload: []byte{6}}, decode)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds() != image.Rect(0, 0, 640, 480) {
		t.Fatal(img.Bounds())
	}
	// A 3:4 portrait has 140-pixel margins.
	for y := range 480 {
		for x := range 640 {
			want := gray(0)
			if x >= 140 && x < 500 {
				want = gray(100)
			}
			if img.RGBAAt(x, y) != want {
				t.Fatal("wrong pixel", x, y)
			}
		}
	}
	// No stream, an undecodable stream and an image wider than the canvas.
	for _, invalid := range [][]byte{nil, {0}, {65}} {
		if _, err := Render(burst.Frame{Mode: burst.QPSK, Payload: invalid}, decode); err == nil {
			t.Fatal("accepted", invalid)
		}
	}
}
