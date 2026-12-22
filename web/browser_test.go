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
)

func TestBrowser(t *testing.T) {
	site := os.Getenv("FRIES_SITE")
	if site == "" {
		t.Skip("use the verified Docker target")
	}
	dir := t.TempDir()
	card, err := bars("N0CALL")
	if err != nil {
		t.Fatal(err)
	}
	wav := post(t, "/encode?call=N0CALL", card.data, 200)
	if err := os.WriteFile(filepath.Join(dir, "native.wav"), wav.Body.Bytes(), 0600); err != nil {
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
