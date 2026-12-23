//go:build !js

package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/reynico/fries/burst"
	"github.com/reynico/fries/picture"
)

func TestBrowser(t *testing.T) {
	site := os.Getenv("FRIES_SITE")
	if site == "" {
		t.Skip("use the verified Docker target")
	}
	dir := t.TempDir()
	card, err := picture.ColorBars("N0CALL")
	if err != nil {
		t.Fatal(err)
	}
	sent, err := picture.Encode(t.Context(), card, "N0CALL", burst.QAM64)
	if err != nil {
		t.Fatal(err)
	}
	pcm, err := burst.Transmit(sent)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "native.wav"), burst.WAV(pcm), 0600); err != nil {
		t.Fatal(err)
	}

	files := http.FileServer(http.Dir(site))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Errorf("unexpected upload %s", r.URL)
		}
		files.ServeHTTP(w, r)
	}))
	defer server.Close()
	cmd := exec.CommandContext(t.Context(), "node", "browser.mjs", server.URL, dir)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, output)
	}

	for name, mode := range map[string]burst.Profile{
		"bars.wav":     burst.QPSK,
		"detailed.wav": burst.QAM64,
		"balanced.wav": burst.QAM16,
		"robust.wav":   burst.QPSK,
		"capture.wav":  burst.QAM64,
	} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		pcm, err := burst.ReadWAV(data)
		if err != nil || (name != "capture.wav" && len(pcm) != 5*burst.Rate) {
			t.Fatal(name, len(pcm), err)
		}
		frame, err := burst.Receive(pcm)
		if err != nil || frame.Mode != mode {
			t.Fatal(name, frame.Mode, err)
		}
		out, err := picture.Decode(t.Context(), frame)
		if err != nil {
			t.Fatal(name, err)
		}
		img, err := png.Decode(bytes.NewReader(out))
		if err != nil || img.Bounds() != image.Rect(0, 0, 640, 480) {
			t.Fatal(name, err)
		}
		if name == "bars.wav" {
			want, err := png.Decode(bytes.NewReader(card))
			if err != nil {
				t.Fatal(err)
			}
			for y := range 480 {
				for x := range 640 {
					if color.RGBAModel.Convert(img.At(x, y)) != want.At(x, y) {
						t.Fatal("native receiver lost RGB detail", x, y)
					}
				}
			}
		}
		if name != "bars.wav" && name != "capture.wav" {
			for _, x := range []int{150, 320, 490} {
				r, g, b, _ := img.At(x, 240).RGBA()
				if (r+g+b > 3000) != (x == 320) {
					t.Fatal("portrait scaling", x)
				}
			}
		}
	}
}
