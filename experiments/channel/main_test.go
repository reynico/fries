package main

import (
	"bytes"
	"math/rand"
	"reflect"
	"testing"

	"github.com/reynico/fries/burst"
)

func channel(t *testing.T, name string) path {
	t.Helper()
	for _, p := range suite {
		if p.name == name {
			return p
		}
	}
	t.Fatalf("missing %s case", name)
	return path{}
}

func TestLoopback(t *testing.T) {
	for _, name := range []string{"clean", "echo", "room"} {
		t.Run(name, func(t *testing.T) {
			p := channel(t, name)
			for _, m := range modes {
				if !trial(m, 101, p) {
					t.Errorf("mode %d rejected the frame", m)
				}
			}
		})
	}
}

func TestFrequencySweep(t *testing.T) {
	p := channel(t, "stress")
	for _, sweep := range []float64{-6, 4, 14} {
		p.sweep = sweep
		if !trial(burst.QAM64, 6, p) {
			t.Errorf("lost 64-QAM frame with %g Hz sweep", sweep)
		}
	}
}

func TestNoisyFade(t *testing.T) {
	p := channel(t, "stress")
	p.snr = 13
	if !trial(burst.QAM64, 31, p) {
		t.Fatal("lost 64-QAM frame as signal power fell")
	}
}

func TestDetunedShortImage(t *testing.T) {
	// A single codeword carries the image. The other two contain padding.
	sent := burst.Frame{Mode: burst.QAM64, Call: "TEST", Payload: make([]byte, 860)}
	rand.New(rand.NewSource(27)).Read(sent.Payload)
	pcm, err := burst.Transmit(sent)
	if err != nil {
		t.Fatal(err)
	}
	for _, offset := range []float64{9, -15} {
		p := path{offset: offset, snr: 9, echo: .15}
		if got, err := burst.Receive(p.play(pcm, 27)); err != nil || !reflect.DeepEqual(got, sent) {
			t.Errorf("lost short 64-QAM image at %g Hz offset", offset)
		}
	}
}

func TestReplay(t *testing.T) {
	// Use the full payload so padding cannot repair the dropout below.
	x, err := burst.Transmit(burst.Frame{Mode: burst.QAM64, Call: "TEST", Payload: bytes.Repeat([]byte{0x53}, burst.QAM64.Capacity())})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	p := channel(t, "room")
	if err := replay(bytes.NewReader(burst.WAV(x)), &out, p, 31); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out.Bytes(), burst.WAV(p.play(x, 31))) {
		t.Fatal("unexpected recording")
	}
	out.Reset()
	p.dropout = 5000
	if err := replay(bytes.NewReader(burst.WAV(x)), &out, p, 31); err == nil || !bytes.Equal(out.Bytes(), burst.WAV(p.play(x, 31))) {
		t.Fatal("failed replay should still export the recording")
	}
	out.Reset()
	if err := replay(bytes.NewReader(burst.WAV(x[:1000])), &out, p, 31); err == nil || out.Len() != 0 {
		t.Fatal("accepted short input")
	}
}

func TestFadingEcho(t *testing.T) {
	testFadingEcho(t, 700, 17, 37)
	testFadingEcho(t, 3000, 17, 37)
	testFadingEcho(t, 3000, 22, 44)
}

func testFadingEcho(t *testing.T, noise float64, first, second int) {
	t.Helper()
	// Three arrivals. One drifts 0.7 Hz relative to the others.
	want := burst.Frame{Mode: burst.QPSK, Call: "TEST"}
	rng := rand.New(rand.NewSource(42))
	for i := range want.Tiles {
		want.Tiles[i] = make([]byte, burst.TileCapacity)
		rng.Read(want.Tiles[i])
	}
	pcm, err := burst.Transmit(want)
	if err != nil {
		t.Fatal(err)
	}
	x := make([]float64, len(pcm))
	for i, v := range pcm {
		x[i] = float64(v)
	}
	a, b := shift(x, 13, 0), shift(x, 13.7, 0)
	for i, v := range a {
		if i >= first {
			v += .95 * b[i-first]
		}
		if i >= second {
			v += .75 * a[i-second]
		}
		pcm[i] = int16(.43*v + noise*rng.NormFloat64())
	}
	// Any of the three paths can have the strongest training sequence.
	start, ok := burst.FrameStart(pcm[:burst.Rate/2])
	if !ok || (start != 0 && start != first && start != second) {
		t.Fatalf("frame start %d, locked %v", start, ok)
	}
	got, err := burst.Receive(pcm[start:])
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("lost or changed a quadrant at delays %d, %d with noise level %g", first, second, noise)
	}
}

func TestQAMFadingEcho(t *testing.T) {
	for _, tc := range []struct {
		mode               burst.Profile
		seed               int64
		delay              int // samples
		gain, drift, noise float64
		slip               float64 // accumulated clock error in samples
	}{
		{burst.QAM16, 720, 24, .5, .5, 1000, 0},
		{burst.QAM64, 720, 24, .5, .5, 550, 0},
		{burst.QAM64, 410, 24, .4, .2, 1050, 0},
		{burst.QAM16, 27, 24, .47, -.65, 1510, 54},
		{burst.QAM64, 27, 17, .34, -.75, 760, 40},
		{burst.QAM64, 94, 24, .41, .55, 720, -32},
	} {
		rng := rand.New(rand.NewSource(tc.seed))
		want := burst.Frame{Mode: tc.mode, Call: "TEST", Payload: make([]byte, tc.mode.Capacity())}
		rng.Read(want.Payload)
		pcm, err := burst.Transmit(want)
		if err != nil {
			t.Fatal(err)
		}
		x := make([]float64, len(pcm))
		for i, v := range pcm {
			x[i] = float64(v)
		}
		direct, echo := shift(x, 22, 0), shift(x, 22+tc.drift, 0)
		for i := tc.delay; i < len(direct); i++ {
			direct[i] += tc.gain * echo[i-tc.delay]
		}
		// Let the clock error per second fall to a third of its initial value.
		for i := range pcm {
			u := float64(i) / float64(len(pcm))
			pos := float64(i) + tc.slip*u*(1.5-.5*u)
			j := int(pos)
			var v float64
			if j < len(direct) {
				v = direct[j] + (pos-float64(j))*(direct[min(j+1, len(direct)-1)]-direct[j])
			}
			pcm[i] = int16(.55*v + tc.noise*rng.NormFloat64())
		}
		if got, err := burst.Receive(pcm); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("mode %d failed with %g Hz echo drift and %g samples of clock error: %v", tc.mode, tc.drift, tc.slip, err)
		}
	}
}
