package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
	"math/rand"
	"os/exec"
	"strings"
	"testing"

	"github.com/reynico/fries/burst"
)

func TestPhotoModes(t *testing.T) {
	for _, tc := range []struct {
		name    string
		profile burst.Profile
		size    string
	}{
		{"robust", burst.QPSK, "360 x 270"},
		{"balanced", burst.QAM16, "512 x 384"},
		{"fast", burst.QAM64, "640 x 480"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Full-size lossless is too large. CRF 30 fits exactly.
			limit := tc.profile.Capacity()
			p, err := fit(640, 480, tc.name, func(w, h, crf int) ([]byte, error) {
				return make([]byte, limit+30-crf), nil
			})
			if err != nil || p.mode != tc.profile || len(p.stream) != limit || p.setting != tc.size+" / CRF 30" {
				t.Fatal(p.mode, len(p.stream), p.setting, err)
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
	p, err := compress(t.Context(), input.Bytes(), "fast")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := toPNG(t.Context(), p.stream, "obu")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Height >= 480 || math.Abs(float64(cfg.Width)-.625*float64(cfg.Height)) > 1 || len(p.stream) > limit {
		t.Fatal(p.setting, len(p.stream), err)
	}
	if !strings.HasPrefix(p.setting, fmt.Sprintf("%d x %d / ", cfg.Width, cfg.Height)) {
		t.Fatal("wrong encoded size", p.setting)
	}
	decoded, err := decompress(t.Context(), burst.Frame{Mode: p.mode, Payload: p.stream})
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
