package burst

import (
	"bytes"
	"math"
	"math/rand"
	"testing"
)

func TestAudio(t *testing.T) {
	rng := rand.New(rand.NewSource(27))
	for mode := QPSK; mode <= QAM64; mode++ {
		data := make([]byte, mode.Capacity())
		rng.Read(data)
		samples, err := Transmit(Frame{mode, "n0call", data})
		if err != nil || len(samples) != 60000 {
			t.Fatal(err, len(samples))
		}
		for _, drift := range []float64{0, 0.0001, -0.0001} {
			pcm := samples
			if drift != 0 {
				pcm = make([]int16, 1427)
				// Late squelch, clock error, gain, phase inversion, echo and noise.
				for j := 1400; j < len(samples)-10; j++ {
					p := float64(j) * (1 + drift)
					i := int(p)
					a, b := float64(samples[i]), float64(samples[i+1])
					s := a + (b-a)*(p-float64(i)) + .16*float64(samples[i-5])
					pcm = append(pcm, int16(-.65*s+190*rng.NormFloat64()))
				}
			}
			out, err := Receive(pcm)
			if err != nil || out.Mode != mode || out.Call != "N0CALL" || !bytes.Equal(data, out.Payload) {
				t.Fatal(mode, drift, err)
			}
		}
	}
}

func TestReject(t *testing.T) {
	if _, err := Transmit(Frame{QPSK, "TEST", make([]byte, 1298)}); err == nil {
		t.Fatal("oversized packet")
	}
	if _, err := Receive(make([]int16, Samples)); err == nil {
		t.Fatal("silence")
	}
	x, _ := Transmit(Frame{QAM64, "TEST", []byte{1, 2, 3}})
	clear(x[15000:45000])
	if _, err := Receive(x); err == nil {
		t.Fatal("corrupt payload")
	}
}

func TestVoicePath(t *testing.T) {
	// Echo, decreasing gain and independent microphone noise.
	for _, tc := range []struct {
		delay       int
		echo, noise float64
	}{{9, .3, 1700}, {29, .65, 1400}} {
		rng := rand.New(rand.NewSource(42))
		payload := make([]byte, QAM64.Capacity())
		rng.Read(payload)
		pcm, err := Transmit(Frame{Mode: QAM64, Call: "TEST", Payload: payload})
		if err != nil {
			t.Fatal(err)
		}
		y := make([]int16, len(pcm))
		for i, s := range pcm {
			v := float64(s)
			if i >= tc.delay {
				v += tc.echo * float64(pcm[i-tc.delay])
			}
			v *= 1 - .35*float64(i)/float64(len(pcm))
			y[i] = int16(math.Round(max(-32768, min(32767, v+tc.noise*rng.NormFloat64()))))
		}
		got, err := Receive(y)
		if err != nil {
			t.Fatal(tc, err)
		}
		if got.Mode != QAM64 || got.Call != "TEST" || !bytes.Equal(got.Payload, payload) {
			t.Fatal("wrong frame")
		}
	}
}

func TestRecordingLimit(t *testing.T) {
	x := make([]int16, 30*Rate+1)
	if _, err := ReadWAV(WAV(x[:30*Rate])); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadWAV(WAV(x)); err != recordingTooLong {
		t.Fatal("WAV limit", err)
	}
	if _, err := ReadMicrophone(make([]byte, 4*(30*44100+1)), 44100); err != recordingTooLong {
		t.Fatal("microphone limit", err)
	}
	if _, err := Receive(x); err != recordingTooLong {
		t.Fatal("PCM limit", err)
	}
}
