package main

import (
	"bytes"
	"encoding/binary"
	"image/color"
	"image/png"
	"math"
	"net/http/httptest"
	"os/exec"
	"strconv"
	"strings"
	"testing"

	"github.com/reynico/fries/burst"
)

func post(t *testing.T, url string, body []byte, status int) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	handler().ServeHTTP(w, httptest.NewRequest("POST", url, bytes.NewReader(body)))
	if w.Code != status {
		t.Fatalf("%s returned %d, want %d: %.250s", url, w.Code, status, w.Body.String())
	}
	return w
}

func TestWaveRoundTrip(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("needs FFmpeg")
	}
	const call = "N0CALL/P"
	img := testCard(call)
	var input bytes.Buffer
	if err := png.Encode(&input, img); err != nil {
		t.Fatal(err)
	}
	wav := post(t, "/encode?call="+call, input.Bytes(), 200)
	if wav.Body.Len() != 120044 {
		t.Fatal("unexpected WAV length", wav.Body.Len())
	}
	pcm, err := burst.ReadWAV(wav.Body.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	frame, err := burst.Receive(pcm)
	if err != nil || frame.Mode != burst.QAM64 {
		t.Fatal("expected 64-QAM", err)
	}
	if _, err := toPNG(t.Context(), frame.Payload, "obu"); err != nil {
		t.Fatal("expected AV1", err)
	}
	out := post(t, "/decode", wav.Body.Bytes(), 200)
	decoded, err := png.Decode(out.Body)
	if err != nil || decoded.Bounds() != img.Bounds() || out.Header().Get("X-Result") != call {
		t.Fatal(out.Header(), err)
	}
	if !strings.Contains(wav.Header().Get("X-Result"), "lossless") {
		t.Fatal("expected lossless color bars", wav.Header())
	}
	for y := range 480 {
		for x := range 640 {
			if color.RGBAModel.Convert(decoded.At(x, y)) != img.RGBAAt(x, y) {
				t.Fatal("lossless pixel mismatch", x, y)
			}
		}
	}
	// Previously transmitted WAVs can still arrive in any supported format.
	jxl, err := ffmpeg(t.Context(), input.Bytes(), "png_pipe", "-c:v", "libjxl", "-distance", "0", "-f", "image2pipe")
	if err != nil {
		t.Fatal(err)
	}
	for _, payload := range [][]byte{frame.Payload, jxl} {
		for m := burst.QPSK; m <= burst.QAM64; m++ {
			pcm, err := burst.Transmit(burst.Frame{Mode: m, Call: "TEST", Payload: payload})
			if err != nil {
				t.Fatal(err)
			}
			got := post(t, "/decode", burst.WAV(pcm), 200)
			if got.Header().Get("X-Result") != "TEST" {
				t.Fatal(got.Header())
			}
		}
	}
}

func TestExportRejectedInput(t *testing.T) {
	// Too short for a burst, but useful for diagnosing the recording.
	body := make([]byte, 4800*4)
	for i := range len(body) / 4 {
		binary.LittleEndian.PutUint32(body[4*i:], math.Float32bits(float32(i%32)/32))
	}
	post(t, "/decode?rate=48000", body, 400)
	w := post(t, "/capture?rate=48000", body, 200)
	want, err := burst.ReadMicrophone(body, 48000)
	if err != nil || w.Header().Get("Content-Type") != "audio/wav" || !bytes.Equal(w.Body.Bytes(), burst.WAV(want)) {
		t.Fatal("export differs from decoder input", w.Code, err)
	}
	post(t, "/capture?rate=0", body, 400)
}

func TestBars(t *testing.T) {
	srv := handler()
	for _, tc := range []struct{ path, call string }{
		{"/bars.png", "N0CALL"},
		{"/bars.png?call=n0call%2Fp", "N0CALL/P"},
		{"/bars.png?call=ABC123DEF456", "ABC123DEF456"},
	} {
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, httptest.NewRequest("GET", tc.path, nil))
		var want bytes.Buffer
		if err := png.Encode(&want, testCard(tc.call)); err != nil {
			t.Fatal(err)
		}
		if w.Code != 200 || w.Header().Get("Content-Type") != "image/png" || !bytes.Equal(w.Body.Bytes(), want.Bytes()) {
			t.Errorf("wrong card for %s", tc.path)
		}
	}
	for _, invalid := range []string{"NO!", "0123456789012"} {
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, httptest.NewRequest("GET", "/bars.png?call="+invalid, nil))
		if w.Code != 400 {
			t.Errorf("accepted %q", invalid)
		}
	}
}

func TestScan(t *testing.T) {
	pcm, err := burst.Transmit(burst.Frame{Mode: burst.QAM64, Call: "TEST", Payload: []byte("radio")})
	if err != nil {
		t.Fatal(err)
	}
	for _, rate := range []int{44100, 48000} {
		url := "/scan?rate=" + strconv.Itoa(rate)
		buf := make([]byte, 4*(rate*2/5))
		if w := post(t, url, buf, 200); w.Body.Len() != 0 {
			t.Fatal("expected idle scan", w.Code, w.Body.String())
		}
		for i := range len(buf) / 4 {
			// The window starts 100 ms into the leader.
			j := burst.Rate/10 + i*burst.Rate/rate
			binary.LittleEndian.PutUint32(buf[4*i:], math.Float32bits(float32(pcm[j])/32768))
		}
		w := post(t, url, buf, 200)
		offset, err := strconv.Atoi(w.Body.String())
		if err != nil || math.Abs(float64(offset+rate/10)) > 8 {
			t.Fatal(rate, w.Code, w.Body.String())
		}
		for _, bad := range [][]byte{buf[:7], make([]byte, 4*(rate+1))} {
			post(t, url, bad, 400)
		}
	}
}
