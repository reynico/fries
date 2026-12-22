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
)

func TestBrowser(t *testing.T) {
	site := os.Getenv("FRIES_SITE")
	if site == "" {
		t.Skip("use the verified Docker target")
	}
	dir := t.TempDir()
	write := func(name string, data []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	card, err := bars("N0CALL")
	if err != nil {
		t.Fatal(err)
	}
	wav := post(t, "/encode?call=N0CALL", card.data, 200)
	write("native.wav", wav.Body.Bytes())
	jxl, err := ffmpeg(t.Context(), card.data, "png_pipe", "-c:v", "libjxl", "-distance", "0", "-f", "image2pipe")
	if err != nil {
		t.Fatal(err)
	}
	pcm, err := burst.Transmit(burst.Frame{Mode: burst.QPSK, Call: "JXL", Payload: jxl})
	if err != nil {
		t.Fatal(err)
	}
	write("legacy.wav", burst.WAV(pcm))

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

	for _, name := range []string{"bars.wav", "photo.wav", "capture.wav"} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		rx := post(t, "/decode", data, 200)
		img, err := png.Decode(bytes.NewReader(rx.Body.Bytes()))
		if err != nil || img.Bounds() != image.Rect(0, 0, 640, 480) {
			t.Fatal(name, err)
		}
		if name == "bars.wav" {
			want := testCard("N0CALL")
			for y := range 480 {
				for x := range 640 {
					if color.RGBAModel.Convert(img.At(x, y)) != want.At(x, y) {
						t.Fatal("native receiver lost RGB detail", x, y)
					}
				}
			}
		}
		if name == "photo.wav" {
			for _, x := range []int{150, 320, 490} {
				r, g, b, _ := img.At(x, 240).RGBA()
				if (r+g+b > 3000) != (x == 320) {
					t.Fatal("portrait scaling", x)
				}
			}
		}
	}
}
