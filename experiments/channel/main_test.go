package main

import (
	"bytes"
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
			for m := burst.QPSK; m <= burst.TiledQPSK; m++ {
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
