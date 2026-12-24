//go:build !js

package picture

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"os"
	"os/exec"
	"reflect"
	"testing"

	"github.com/reynico/fries/burst"
)

func roundTrip(t *testing.T, src []byte, mode burst.Profile) []byte {
	t.Helper()
	sent, err := Encode(t.Context(), src, "n0call/p", mode)
	if err != nil {
		t.Fatal(err)
	}
	if sent.Mode != mode || sent.Call != "N0CALL/P" {
		t.Fatal(sent.Mode, sent.Call)
	}
	pcm, err := burst.Transmit(sent)
	if err != nil || len(pcm) != burst.Samples {
		t.Fatal(len(pcm), err)
	}
	audio, err := burst.ReadWAV(burst.WAV(pcm))
	if err != nil {
		t.Fatal(err)
	}
	frame, err := burst.Receive(audio)
	if err != nil || !reflect.DeepEqual(frame, sent) {
		t.Fatal("frame mismatch", err)
	}
	out, err := Decode(t.Context(), frame)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestWaveRoundTrip(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("needs FFmpeg")
	}
	card, err := ColorBars("N0CALL/P")
	if err != nil {
		t.Fatal(err)
	}
	out := roundTrip(t, card, burst.QAM64)
	got, err := png.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, testCard("N0CALL/P")) {
		t.Fatal("lossless pixel mismatch")
	}
}

func TestNativeCaption(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("needs FFmpeg")
	}
	card, err := ColorBars("TEST")
	if err != nil {
		t.Fatal(err)
	}
	c := Caption{"CQ: 'ñ', [50%] \\ ;", image.Rect(30, 25, 610, 80)}
	f, err := c.Encode(t.Context(), card, "TEST", burst.QPSK)
	if err != nil {
		t.Fatal(err)
	}
	f.Tiles[0], f.Tiles[1], f.Tiles[2] = nil, nil, nil
	out, err := Decode(t.Context(), f)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	// The entire top half is missing. Only the caption can be white.
	for y := c.Box.Min.Y; y < c.Box.Max.Y; y++ {
		for x := c.Box.Min.X; x < c.Box.Max.X; x++ {
			if r, _, _, _ := img.At(x, y).RGBA(); r > 60000 {
				return
			}
		}
	}
	t.Fatal("missing caption")
}

// Coffee by Rachel Michetti (CC0), https://scikit-image.org/docs/stable/api/skimage.data.html#skimage.data.coffee
func TestCoffee(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("needs FFmpeg")
	}
	src, err := os.ReadFile("testdata/coffee.png")
	if err != nil {
		t.Fatal(err)
	}
	ref, err := toPNG(t.Context(), src, "png_pipe", "-vf", fitCanvas)
	if err != nil {
		t.Fatal(err)
	}
	want, err := png.Decode(bytes.NewReader(ref))
	if err != nil {
		t.Fatal(err)
	}

	// Allow a few dB of variation between AV1 encoders.
	for _, tc := range []struct {
		name  string
		mode  burst.Profile
		floor float64
	}{
		{"robust", burst.QPSK, 22}, {"balanced", burst.QAM16, 23}, {"detailed", burst.QAM64, 25},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := roundTrip(t, src, tc.mode)
			got, err := png.Decode(bytes.NewReader(out))
			if err != nil {
				t.Fatal(err)
			}
			if got.Bounds() != image.Rect(0, 0, 640, 480) {
				t.Fatal(got.Bounds())
			}
			db := photoPSNR(want, got)
			t.Logf("%.1f dB PSNR", db)
			if db < tc.floor {
				t.Errorf("got %.1f dB, want at least %.1f dB", db, tc.floor)
			}
		})
	}
}

// Compare RGB values in the centered photo, excluding the black margins.
func photoPSNR(want, got image.Image) float64 {
	squaredError := func(a, b uint32) float64 {
		d := float64(a) - float64(b)
		return d * d
	}
	size := want.Bounds().Size()
	offset := got.Bounds().Size().Sub(size).Div(2)
	var sum float64
	for y := range size.Y {
		for x := range size.X {
			r, g, b, _ := want.At(x, y).RGBA()
			rr, gg, bb, _ := got.At(x+offset.X, y+offset.Y).RGBA()
			sum += squaredError(r, rr) + squaredError(g, gg) + squaredError(b, bb)
		}
	}
	return 10 * math.Log10(65535*65535*float64(3*size.X*size.Y)/sum)
}
