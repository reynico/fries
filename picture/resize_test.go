//go:build !js

package picture

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
	"math/rand"
	"os/exec"
	"testing"

	"github.com/reynico/fries/burst"
)

func TestPhotoModes(t *testing.T) {
	for _, tc := range []struct {
		name    string
		profile burst.Profile
		size    image.Point
	}{
		{"robust", burst.QPSK, image.Pt(320, 240)},
		{"balanced", burst.QAM16, image.Pt(512, 384)},
		{"detailed", burst.QAM64, image.Pt(640, 480)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Full-size lossless is too large. CRF 30 fits exactly.
			limit := tc.profile.Capacity()
			p, err := Fit(640, 480, "TEST", tc.profile, func(w, h, crf int) ([]byte, error) {
				// Robust also tries full size with light compression.
				light := tc.profile == burst.QPSK && crf == 8 && w == 640
				if crf > 0 && image.Pt(w, h) != tc.size && !light {
					t.Fatal(w, h, crf)
				}
				return make([]byte, limit+30-crf), nil
			})
			if err != nil || p.Mode != tc.profile || len(p.Payload) != limit {
				t.Fatal(p.Mode, len(p.Payload), err)
			}
		})
	}
}

func TestPortraitBudget(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("needs FFmpeg")
	}
	img := image.NewRGBA(image.Rect(0, 0, 500, 800))
	rng := rand.New(rand.NewSource(29))
	for y := range 800 {
		for x := range 500 {
			v := byte(rng.Intn(256))
			img.SetRGBA(x, y, color.RGBA{v, v, v, 255})
		}
	}
	var input bytes.Buffer
	if err := jpeg.Encode(&input, img, nil); err != nil {
		t.Fatal(err)
	}
	limit := burst.QAM64.Capacity()
	p, err := Encode(t.Context(), input.Bytes(), "TEST", burst.QAM64)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := toPNG(t.Context(), p.Payload, "obu")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Height >= 480 || math.Abs(float64(cfg.Width)-.625*float64(cfg.Height)) > 1 || len(p.Payload) > limit {
		t.Fatal(len(p.Payload), err)
	}

	decoded, err := Decode(t.Context(), p)
	if err != nil {
		t.Fatal(err)
	}
	out, err := png.Decode(bytes.NewReader(decoded))
	if err != nil || out.Bounds() != image.Rect(0, 0, 640, 480) {
		t.Fatal(err)
	}
	// 300 pixels of image centered between two 170-pixel margins.
	for _, x := range []int{150, 490} {
		r, g, b, _ := out.At(x, 240).RGBA()
		if r+g+b > 3000 {
			t.Fatal("portrait was stretched")
		}
	}
}

func TestSimpleGraphic(t *testing.T) {
	// Lossless is one byte too large. Robust keeps full size up to CRF 8.
	for _, tc := range []struct {
		mode  burst.Profile
		width int
	}{{burst.QPSK, 640}, {burst.QAM16, 512}} {
		limit := tc.mode.Capacity()
		var last int
		p, err := Fit(640, 480, "TEST", tc.mode, func(w, h, crf int) ([]byte, error) {
			if crf > 0 {
				last = w
			}
			return make([]byte, limit+1-min(crf, 1)), nil
		})
		if err != nil || len(p.Payload) != limit || last != tc.width {
			t.Fatal(tc.mode, len(p.Payload), last, err)
		}
	}
}

func TestBusyPhoto(t *testing.T) {
	// Each mode reduces the size when its highest CRF is not enough.
	for _, tc := range []struct {
		mode burst.Profile
		crf  int
	}{{burst.QPSK, 60}, {burst.QAM16, 52}, {burst.QAM64, 52}} {
		limit := tc.mode.Capacity()
		var size image.Point
		p, err := Fit(640, 480, "TEST", tc.mode, func(w, h, crf int) ([]byte, error) {
			if crf > tc.crf {
				t.Fatal(tc.mode, crf)
			}
			if crf < tc.crf || w > 200 {
				return make([]byte, limit+1), nil
			}
			size = image.Pt(w, h)
			return make([]byte, limit), nil
		})
		if err != nil || len(p.Payload) != limit || size.X > 200 || size.X < 192 || size.Y != size.X*3/4 {
			t.Fatal(tc.mode, size, err)
		}
	}
}

func TestFitRejectsInvalidInput(t *testing.T) {
	unused := func(int, int, int) ([]byte, error) {
		t.Fatal("encoded invalid input")
		return nil, nil
	}
	for _, tc := range []struct {
		width, height int
		call          string
		mode          burst.Profile
	}{
		{640, 480, "TEST", 0}, {640, 480, "NO!", burst.QAM16}, {0, 480, "TEST", burst.QPSK}, {640, 481, "TEST", burst.QAM64},
	} {
		if _, err := Fit(tc.width, tc.height, tc.call, tc.mode, unused); err == nil {
			t.Error(tc)
		}
	}
}

func TestPhoneRotation(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("needs FFmpeg")
	}
	img := image.NewRGBA(image.Rect(0, 0, 640, 480))
	fill(img, 0, 0, 320, 480, gray(200))
	fill(img, 320, 0, 320, 480, gray(50))
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	// EXIF orientation 6 displays the left half at the top.
	exif := []byte{
		0xff, 0xe1, 0, 34, 'E', 'x', 'i', 'f', 0, 0,
		'M', 'M', 0, 42, 0, 0, 0, 8, 0, 1,
		0x01, 0x12, 0, 3, 0, 0, 0, 1, 0, 6, 0, 0, 0, 0, 0, 0,
	}
	src := append(append([]byte{0xff, 0xd8}, exif...), buf.Bytes()[2:]...)
	out := roundTrip(t, src, burst.QAM64)
	got, err := png.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	top, _, _, _ := got.At(320, 60).RGBA()
	bottom, _, _, _ := got.At(320, 420).RGBA()
	side, _, _, _ := got.At(100, 240).RGBA()
	if top < 40000 || bottom > 20000 || side > 1000 {
		t.Fatal("expected a clockwise portrait", top, bottom, side)
	}
}
