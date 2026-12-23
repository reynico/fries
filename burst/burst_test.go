package burst

import (
	"bytes"
	"math"
	"math/rand"
	"reflect"
	"testing"
)

func fullFrame(mode Profile) Frame {
	rng := rand.New(rand.NewSource(27))
	f := Frame{Mode: mode, Call: "TEST"}
	if mode == QPSK {
		for i := range f.Tiles {
			f.Tiles[i] = make([]byte, TileCapacity)
			rng.Read(f.Tiles[i])
		}
	} else {
		f.Payload = make([]byte, mode.Capacity())
		rng.Read(f.Payload)
	}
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
	for _, mode := range []Profile{1, QPSK} {
		if _, err := Transmit(Frame{Mode: mode, Call: "TEST", Payload: []byte("image")}); err == nil {
			t.Fatal("accepted a single payload for profile", mode)
		}
	}
	if _, err := Transmit(Frame{Mode: QAM16, Call: "TEST", Payload: make([]byte, QAM16.Capacity()+1)}); err == nil {
		t.Fatal("oversized packet")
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

func TestTileLoss(t *testing.T) {
	sent := Frame{Mode: QPSK, Call: "////////////"}
	rng := rand.New(rand.NewSource(8))
	for i, n := range []int{1, 255, 256, TileCapacity} {
		sent.Tiles[i] = make([]byte, n)
		rng.Read(sent.Tiles[i])
	}
	pcm, err := Transmit(sent)
	if err != nil || len(pcm) != Samples {
		t.Fatal(err, len(pcm))
	}
	// Blank every combination of the four slots, keeping sync and trailer.
	const slot = groups * groupLen * step / 4
	for mask := range 16 {
		audio := append([]int16(nil), pcm...)
		for i := range sent.Tiles {
			if mask&(1<<i) != 0 {
				k := leader + startData*step + i*slot
				clear(audio[k : k+slot])
			}
		}
		got, err := Receive(audio)
		if mask == 15 {
			if err == nil {
				t.Fatal("accepted empty frame")
			}
			continue
		}
		if err != nil || got.Mode != sent.Mode || got.Call != sent.Call {
			t.Fatalf("mask %04b: %s %v", mask, got.Call, err)
		}
		for i, want := range sent.Tiles {
			if mask&(1<<i) != 0 {
				want = nil
			}
			if !bytes.Equal(got.Tiles[i], want) {
				t.Fatalf("mask %04b, tile %d", mask, i)
			}
		}
	}
	sent.Tiles[2] = nil
	if _, err := Transmit(sent); err == nil {
		t.Fatal("transmitted incomplete frame")
	}
	sent.Tiles[2] = make([]byte, TileCapacity+1)
	if _, err := Transmit(sent); err == nil {
		t.Fatal("transmitted oversized tile")
	}
}

func TestTileChecks(t *testing.T) {
	f := Frame{Mode: QPSK, Call: "TEST/P", Tiles: [4][]byte{{1}, {2}, {3}, {4}}}
	a, err := f.encode()
	if err != nil {
		t.Fatal(err)
	}
	f.Call = "OTHER"
	b, err := f.encode()
	if err != nil {
		t.Fatal(err)
	}
	n := len(a) / 4
	// Keep the first tile, swap two slots and splice a foreign fourth tile.
	for i := range n {
		a[n+i], a[2*n+i] = a[2*n+i], a[n+i]
	}
	copy(a[3*n:], b[3*n:])
	scores := make([]float64, len(a))
	for i, v := range a {
		scores[i] = 1 - 2*float64(v)
	}
	var partial Frame
	if _, err := partial.parse(QPSK, scores); err == nil || partial.Call != "TEST/P" || !bytes.Equal(partial.Tiles[0], []byte{1}) {
		t.Fatal("expected only first tile")
	}
	for _, tile := range partial.Tiles[1:] {
		if tile != nil {
			t.Fatal("accepted misplaced or foreign tile")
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

func TestTilePadding(t *testing.T) {
	f := fullFrame(QPSK)
	for i := range 4 {
		f.Tiles[i] = f.Tiles[i][:110+i*8]
	}
	bits, err := f.encode()
	if err != nil {
		t.Fatal(err)
	}
	r := rand.New(rand.NewSource(7))
	metrics := make([]float64, len(bits))
	for i, b := range bits {
		metrics[i] = 1 - 2*float64(b) + .82*r.NormFloat64()
	}
	var partial Frame
	if _, err := partial.parse(QPSK, append([]float64(nil), metrics...)); err == nil {
		t.Fatal("expected uncorrectable errors without padding")
	}
	useTilePadding(metrics)
	partial = Frame{}
	got, err := partial.parse(QPSK, metrics)
	if err != nil || !reflect.DeepEqual(got, f) {
		t.Fatal("lost padded tile", err)
	}
}
