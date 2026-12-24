package burst

import (
	"bytes"
	"math"
	"math/rand"
	"reflect"
	"testing"
)

func fullFrame(mode Profile) Frame {
	f := Frame{Mode: mode, Call: "TEST", Payload: make([]byte, mode.Capacity())}
	rand.New(rand.NewSource(27)).Read(f.Payload)
	return f
}

func TestAudio(t *testing.T) {
	rng := rand.New(rand.NewSource(28))
	for _, mode := range profiles {
		sent := fullFrame(mode)
		sent.Call = "n0call"
		samples, err := Transmit(sent)
		sent.Call = "N0CALL"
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
			if err != nil || !reflect.DeepEqual(out, sent) {
				t.Fatal(mode, drift, err)
			}
		}
	}
}

func TestCallsignAlphabet(t *testing.T) {
	if call, err := NormalizeCallsign(" n0call/p "); err != nil || call != "N0CALL/P" {
		t.Fatal(call, err)
	}
	for _, call := range []string{"", "A B", "A-B", "A_1", "n0call", "Ñ", "1234567890123"} {
		if validCallsign(call) {
			t.Errorf("accepted %q in a frame", call)
		}
	}
}

func TestReject(t *testing.T) {
	for _, mode := range []Profile{-1, 0, 4} {
		if _, err := Transmit(Frame{Mode: mode, Call: "TEST", Payload: []byte("image")}); err == nil {
			t.Fatal("accepted profile", mode)
		}
	}
	for _, mode := range profiles {
		if _, err := Transmit(Frame{Mode: mode, Call: "TEST", Payload: make([]byte, mode.Capacity()+1)}); err == nil {
			t.Fatal("oversized packet")
		}
		if _, err := Transmit(Frame{Mode: mode, Call: "TEST"}); err == nil {
			t.Fatal("empty packet")
		}
	}
	if _, err := Receive(make([]int16, Samples)); err == nil {
		t.Fatal("silence")
	}
	x, _ := Transmit(Frame{Mode: QAM64, Call: "TEST", Payload: []byte{1, 2, 3}})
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
	if _, err := ReadWAV(WAV(x)); err != errRecordingTooLong {
		t.Fatal("WAV limit", err)
	}
	if _, err := ReadMicrophone(make([]byte, 4*(30*44100+1)), 44100); err != errRecordingTooLong {
		t.Fatal("microphone limit", err)
	}
	if _, err := Receive(x); err != errRecordingTooLong {
		t.Fatal("PCM limit", err)
	}
}

func TestLongFade(t *testing.T) {
	sent := fullFrame(QPSK)
	pcm, err := Transmit(sent)
	if err != nil {
		t.Fatal(err)
	}
	// Replace one second of the picture with noise, at four positions.
	const first, last = leader + startData*step, leader + endData*step - Rate
	rng := rand.New(rand.NewSource(5))
	for i := range 4 {
		audio := append([]int16(nil), pcm...)
		k := first + i*(last-first)/3
		for j := k; j < k+Rate; j++ {
			audio[j] = int16(rng.Intn(20001) - 10000)
		}
		got, err := Receive(audio)
		if err != nil || !reflect.DeepEqual(got, sent) {
			t.Fatalf("lost the frame with a gap at %d: %v", k, err)
		}
	}
}

func TestQuietMarker(t *testing.T) {
	for _, mode := range profiles {
		sent := fullFrame(mode)
		x, err := Transmit(sent)
		if err != nil {
			t.Fatal(err)
		}
		for i := leader + training*step; i < leader+startData*step; i++ {
			x[i] /= 3
		}
		got, err := Receive(x)
		if err != nil || !reflect.DeepEqual(got, sent) {
			t.Fatal(mode, "lost quiet marker", err)
		}
	}
}

func TestMovingSource(t *testing.T) {
	// Vary propagation delay by 3.5 samples and level by 8 dB every two seconds.
	payload := make([]byte, 720)
	rand.New(rand.NewSource(19)).Read(payload)
	x, err := Transmit(Frame{Mode: QAM64, Call: "TEST/P", Payload: payload})
	if err != nil {
		t.Fatal(err)
	}
	y := make([]int16, len(x))
	for i := range y {
		s := math.Sin(math.Pi * float64(i) / Rate)
		pos := float64(i) - 3.5*s
		k := int(pos)
		if k < 0 || k+1 >= len(x) {
			continue
		}
		v := float64(x[k]) + (float64(x[k+1])-float64(x[k]))*(pos-float64(k))
		y[i] = int16(v * math.Pow(10, -.2*(1+s)))
	}
	got, err := Receive(y)
	if err != nil || got.Mode != QAM64 || got.Call != "TEST/P" || !bytes.Equal(got.Payload, payload) {
		t.Fatal("lost moving source", err)
	}
}

func TestPaddingLimit(t *testing.T) {
	// Even if all trailing bytes are zero, a longer declared payload
	// cannot be accepted by the single-codeword fallback.
	x, err := Transmit(Frame{Mode: QAM64, Call: "TEST", Payload: make([]byte, QAM64.Capacity())})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decodePadded(downconvert(x)[leader:], 0); err == nil {
		t.Fatal("accepted a payload beyond the padding estimate")
	}
}
