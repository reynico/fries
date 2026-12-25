package burst

import (
	"math"
	"math/rand"
	"reflect"
	"strings"
	"testing"
)

func TestFrameStart(t *testing.T) {
	noise := make([]int16, Rate*2)
	rng := rand.New(rand.NewSource(3))
	for i := range noise {
		noise[i] = int16(500 * rng.NormFloat64())
	}
	if _, ok := FrameStart(noise); ok {
		t.Fatal("locked on noise")
	}
	const hop = Rate / 5
	for _, m := range profiles {
		pcm, err := Transmit(fullFrame(m))
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := FrameStart(pcm[:leader+training*step/2]); ok {
			t.Fatal("locked on incomplete training")
		}
		for pad := 0; pad < hop; pad += 37 {
			signal := append(noise[:pad:pad], pcm...)
			found := false
			for i := 0; i <= leader+pad; i += hop {
				start, ok := FrameStart(signal[i : i+2*hop])
				if !ok {
					continue
				}
				if d := i + start - pad; d < -1 || d > 1 {
					t.Fatalf("mode %d: start %d away from expected", m, d)
				}
				found = true
				break
			}
			if !found {
				t.Fatalf("mode %d: missed start with %d samples of padding", m, pad)
			}
		}
	}
}

func TestFrameStartEcho(t *testing.T) {
	pcm, err := Transmit(fullFrame(QPSK))
	if err != nil {
		t.Fatal(err)
	}
	// The early copy is strong enough to trigger the short sync check.
	const delay = 43
	for i := len(pcm) - 1; i >= 0; i-- {
		v := int(pcm[i]) * 3 / 8
		if i >= delay {
			v += int(pcm[i-delay]) / 2
		}
		pcm[i] = int16(v)
	}
	if got, ok := FrameStart(pcm[:Rate/2]); !ok || got != delay {
		t.Fatalf("start %d, locked %v, want %d", got, ok, delay)
	}
}

func TestWeakTraining(t *testing.T) {
	sent := fullFrame(QPSK)
	pcm, err := Transmit(sent)
	if err != nil {
		t.Fatal(err)
	}
	// Fade just the training sequence. The picture itself is intact.
	rng := rand.New(rand.NewSource(24))
	for i := leader; i < leader+training*step; i++ {
		v := .3*float64(pcm[i]) + 7800*rng.NormFloat64()
		pcm[i] = int16(max(-32768, min(32767, v)))
	}
	if start, ok := FrameStart(pcm[:Rate/2]); !ok || start != 0 {
		t.Fatalf("start %d, locked %v", start, ok)
	}
	if got, err := Receive(pcm); err != nil || !reflect.DeepEqual(got, sent) {
		t.Fatalf("lost frame after weak training: %v", err)
	}
}

func TestScanTransients(t *testing.T) {
	// Starting or muting the microphone can produce isolated clicks at
	// the edges of a quiet section.
	pcm := make([]int16, Rate/2)
	for _, n := range []int{1, 4, 12, 30, 60, 150} {
		clear(pcm)
		for i := range n {
			pcm[Rate/4+i] = 12000
		}
		if start, ok := FrameStart(pcm); ok {
			t.Errorf("locked on %d-sample pulse at %d", n, start)
		}
	}
}

func TestScanNoiseBursts(t *testing.T) {
	rng := rand.New(rand.NewSource(36))
	pcm := make([]int16, Rate/2)
	for trial := range 64 {
		for i := range pcm {
			pcm[i] = int16(200 * rng.NormFloat64())
		}
		// A 1 ms impulse over the microphone noise floor.
		for i := range 12 {
			pcm[Rate/5+i] = int16(max(-32768, min(32767, 11500*rng.NormFloat64())))
		}
		if _, ok := FrameStart(pcm); ok {
			t.Fatalf("false start on noise burst %d", trial)
		}
	}
}

func TestDamagedMarkers(t *testing.T) {
	sent := fullFrame(QPSK)
	x, err := Transmit(sent)
	if err != nil {
		t.Fatal(err)
	}
	tests := map[string][]int16{
		"missing trailer":              x[:leader+endData*step],
		"muted trailer":                append([]int16(nil), x...),
		"muted first 35ms of training": append([]int16(nil), x...),
	}
	clear(tests["muted trailer"][leader+endData*step:])
	clear(tests["muted first 35ms of training"][leader : leader+70*step])
	for name, pcm := range tests {
		t.Run(name, func(t *testing.T) {
			for _, ppm := range []int{0, 140, -140} {
				y := make([]int16, 1807)
				for i := 0; ; i++ {
					pos := float64(i) * (1 + float64(ppm)/1e6)
					j := int(pos)
					if j+1 >= len(pcm) {
						break
					}
					y = append(y, int16(float64(pcm[j])+(float64(pcm[j+1])-float64(pcm[j]))*(pos-float64(j))))
				}
				f, err := Receive(y)
				if err != nil || !reflect.DeepEqual(f, sent) {
					t.Fatal(ppm, err)
				}
			}
		})
	}
}

// Two paths 1.5 ms apart trade strength as the playback rate changes.
// The strongest end marker belongs to a different path than the start.
func TestRobustClockDrift(t *testing.T) {
	sent := fullFrame(QPSK)
	pcm, err := Transmit(sent)
	if err != nil {
		t.Fatal(err)
	}
	const delay = 18
	for _, slip := range []float64{-128, 128} {
		y := make([]int16, 0, Samples)
		for i := 0; ; i++ {
			u := float64(i) / Samples
			pos := float64(i) + slip*u*(1.5-.5*u)
			j := int(pos)
			if j+1 >= len(pcm) {
				break
			}
			at := func(k int) float64 {
				if k < 0 {
					return 0
				}
				a, b := float64(pcm[k]), float64(pcm[k+1])
				return a + (pos-float64(j))*(b-a)
			}
			y = append(y, int16((.2+.8*u)*at(j)+(1-.8*u)*at(j-delay)))
		}
		got, err := Receive(y)
		if err != nil {
			t.Fatalf("clock error %g samples: %v", slip, err)
		}
		if !reflect.DeepEqual(got, sent) {
			t.Errorf("changed the frame with %g samples of clock error", slip)
		}
	}
}

func TestLostTrailerAndPilots(t *testing.T) {
	sent := fullFrame(QPSK)
	pcm, err := Transmit(sent)
	if err != nil {
		t.Fatal(err)
	}
	// A weak signal. Loud noise replaces the last fifth of the picture and
	// the end marker.
	for i := range pcm {
		pcm[i] /= 4
	}
	rng := rand.New(rand.NewSource(72))
	for i := leader + (startData+groups*groupLen*4/5)*step; i < len(pcm); i++ {
		pcm[i] = int16(rng.Intn(60001) - 30000)
	}
	got, err := Receive(pcm)
	if err != nil || !reflect.DeepEqual(got, sent) {
		t.Fatal("lost the frame:", err)
	}
}

func TestAcquisitionHints(t *testing.T) {
	x, err := Transmit(fullFrame(QPSK))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		pcm  []int16
		want string
	}{
		{x[:Rate*3], "3.00 s"},
		{make([]int16, Samples), "start marker"},
		{append(make([]int16, Rate*2), x[:Rate*4]...), "ended"},
	} {
		if _, err := Receive(c.pcm); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("want %q, got %v", c.want, err)
		}
	}
}

// Two paths trade strength several times while the frame is on air.
// The second delay falls halfway between symbol boundaries.
func TestDetailedFadingEcho(t *testing.T) {
	sent := fullFrame(QAM64)
	tx, err := Transmit(sent)
	if err != nil {
		t.Fatal(err)
	}
	for _, delay := range []int{12, 15, 24} {
		rng := rand.New(rand.NewSource(43))
		rx := make([]int16, len(tx))
		for i, s := range tx {
			phase := 2 * math.Pi * float64(i) / Rate
			v := (.45 + .25*math.Cos(.55*phase)) * float64(s)
			if i >= delay {
				v += (.45 - .25*math.Cos(.43*phase)) * float64(tx[i-delay])
			}
			rx[i] = int16(math.Round(v + 700*rng.NormFloat64()))
		}
		got, err := Receive(rx)
		if err != nil || !reflect.DeepEqual(got, sent) {
			t.Errorf("delay %d samples: %v", delay, err)
		}
	}
}

// A changing echo and a high-pass audio path skew the received spectrum.
func TestDetailedFilteredEcho(t *testing.T) {
	sent := fullFrame(QAM64)
	tx, err := Transmit(sent)
	if err != nil {
		t.Fatal(err)
	}
	rng := rand.New(rand.NewSource(1))
	rx := make([]int16, len(tx))
	var prev float64
	for i, s := range tx {
		phase := 2 * math.Pi * float64(i) / Rate
		v := (.45 + .21*math.Cos(.5*phase)) * float64(s)
		if i >= 19 {
			v += (.45 - .22*math.Cos(.4*phase)) * float64(tx[i-19])
		}
		v += 650 * rng.NormFloat64()
		rx[i] = int16(math.Round(.6 * (v - .8*prev)))
		prev = v
	}
	got, err := Receive(rx)
	if err != nil || !reflect.DeepEqual(got, sent) {
		t.Fatalf("filtered echo: %v", err)
	}
}
