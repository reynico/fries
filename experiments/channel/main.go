// Command channel exercises the FRIES modem over seeded audio paths.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"math/rand"
	"os"

	"github.com/reynico/fries/burst"
)

type path struct {
	name                                            string
	snr, offset, sweep, ppm, tilt, echo, fade, clip float64
	dropout                                         int // milliseconds
}

var modes = [...]burst.Profile{burst.QPSK, burst.QAM16, burst.QAM64}

var suite = []path{
	{name: "clean"},
	{name: "noise", snr: 14},
	{name: "detuned", offset: 45},
	{name: "sweep", offset: -3, sweep: 6},
	{name: "clock", ppm: 320},
	{name: "tilt", tilt: .65},
	{name: "echo", echo: .42},
	{name: "gain", fade: .65},
	{name: "clip", clip: 9000},
	{name: "dropout", dropout: 40},
	{name: "room", snr: 24, ppm: 90, tilt: .25, echo: .32, fade: .5, clip: 15500},
	{name: "stress", snr: 16, offset: 10, sweep: 4, ppm: 180, tilt: .4, echo: .4, fade: .5, dropout: 20},
}

// Shift the audio spectrum without changing symbol timing. The imaginary
// component is a 97-tap windowed Hilbert transform with delay compensated.
func shift(x []float64, hz, sweep float64) []float64 {
	if hz == 0 && sweep == 0 {
		return x
	}
	const half = 48
	var h [half]float64
	for k := 1; k < half; k += 2 {
		h[k] = (1 + math.Cos(math.Pi*float64(k)/half)) / (math.Pi * float64(k))
	}
	out := make([]float64, len(x))
	for i, v := range x {
		var q float64
		for k := 1; k < half; k += 2 {
			if i >= k {
				q += h[k] * x[i-k]
			}
			if i+k < len(x) {
				q -= h[k] * x[i+k]
			}
		}
		t := float64(i) / burst.Rate
		phase := 2 * math.Pi * (hz*t + .5*sweep*t*t/5)
		out[i] = v*math.Cos(phase) - q*math.Sin(phase)
	}
	return out
}

func (p path) play(pcm []int16, seed int64) []int16 {
	// Keep the channel noise independent of the test payload.
	rng := rand.New(rand.NewSource(seed + 1000000))
	x := make([]float64, len(pcm))
	for i, v := range pcm {
		x[i] = float64(v)
	}
	x = shift(x, p.offset, p.sweep)
	// The clock offset changes both pitch and symbol rate.
	step := 1 + p.ppm/1e6
	delay := 13 + rng.Intn(66)
	start := burst.Rate + rng.Intn(3*burst.Rate)
	y := make([]float64, int(math.Ceil(float64(len(x))/step)))
	at := func(pos float64) float64 {
		if pos < 0 || pos >= float64(len(x)) {
			return 0
		}
		j := int(pos)
		return x[j] + (pos-float64(j))*(x[min(len(x)-1, j+1)]-x[j])
	}
	var energy, prev float64
	for i := range y {
		pos := float64(i) * step
		s := at(pos) + p.echo*at(pos-float64(delay))
		// One zero near DC attenuates low tones relative to high tones.
		v := s - p.tilt*prev
		prev = s
		v *= 1 - p.fade*float64(i)/float64(len(y))
		if p.clip > 0 {
			v = max(-p.clip, min(p.clip, v))
		}
		if i >= start && i < start+p.dropout*burst.Rate/1000 {
			v = 0
		}
		y[i] = v
		energy += v * v
	}
	std := 0.
	if p.snr != 0 {
		std = math.Sqrt(energy/float64(len(y))) * math.Pow(10, -p.snr/20)
	}
	prefix := rng.Intn(burst.Rate / 2)
	out := make([]int16, prefix+len(y)+burst.Rate/4)
	for i := range out {
		v := std * rng.NormFloat64()
		if j := i - prefix; j >= 0 && j < len(y) {
			v += y[j]
		}
		out[i] = int16(math.Round(min(32767., max(-32768., v))))
	}
	return out
}

func trial(mode burst.Profile, seed int64, p path) bool {
	data := make([]byte, mode.Capacity())
	rand.New(rand.NewSource(seed)).Read(data)
	sent := burst.Frame{Mode: mode, Call: "TEST", Payload: data}
	if mode == burst.QPSK {
		sent.Payload = nil
		for i := range sent.Tiles {
			sent.Tiles[i] = data[i*burst.TileCapacity : (i+1)*burst.TileCapacity]
		}
	}
	x, err := burst.Transmit(sent)
	if err != nil {
		log.Fatal(err)
	}
	return verify(sent, p.play(x, seed), p, seed)
}

func verify(sent burst.Frame, pcm []int16, p path, seed int64) bool {
	received, err := burst.Receive(pcm)
	if err != nil {
		return false
	}
	if received.Call != sent.Call || received.Mode != sent.Mode || !bytes.Equal(received.Payload, sent.Payload) {
		log.Fatalf("undetected corruption: %s mode %d seed %d", p.name, sent.Mode, seed)
	}
	complete := true
	for i, want := range sent.Tiles {
		if received.Tiles[i] == nil && want != nil {
			complete = false
		} else if !bytes.Equal(received.Tiles[i], want) {
			log.Fatalf("undetected corruption: %s tile %d seed %d", p.name, i, seed)
		}
	}
	return complete
}

// Write the simulated recording even when the receiver rejects it.
func replay(r io.Reader, w io.Writer, p path, seed int64) error {
	data, err := io.ReadAll(io.LimitReader(r, 2<<20))
	if err != nil {
		return err
	}
	x, err := burst.ReadWAV(data)
	if err != nil {
		return err
	}
	if len(x) != burst.Samples {
		return fmt.Errorf("use a five-second FRIES WAV")
	}
	sent, err := burst.Receive(x)
	if err != nil {
		return fmt.Errorf("source WAV: %w", err)
	}
	pcm := p.play(x, seed)
	if _, err := w.Write(burst.WAV(pcm)); err != nil {
		return err
	}
	if !verify(sent, pcm, p, seed) {
		return fmt.Errorf("could not recover the complete image")
	}
	size := len(sent.Payload)
	for _, tile := range sent.Tiles {
		size += len(tile)
	}
	fmt.Fprintf(os.Stderr, "%s / %d bytes recovered exactly\n", sent.Call, size)
	return nil
}

func main() {
	trials := flag.Int("trials", 3, "frames per profile and path")
	seed := flag.Int64("seed", 1, "first seed")
	name := flag.String("case", "", "run one path")
	snr := flag.Float64("snr", 0, "override broadband SNR in dB (0 disables noise)")
	sweep := flag.Float64("sweep", 0, "override the frequency change in Hz over five seconds")
	wav := flag.Bool("wav", false, "read a FRIES WAV from stdin and write the simulated recording to stdout")
	flag.Parse()
	if *trials < 1 {
		log.Fatal("trials must be positive")
	}
	if math.IsNaN(*snr) || math.IsInf(*snr, 0) || math.IsNaN(*sweep) || math.IsInf(*sweep, 0) {
		log.Fatal("SNR and sweep must be finite")
	}
	overrides := make(map[string]bool)
	flag.Visit(func(f *flag.Flag) { overrides[f.Name] = true })
	if *wav {
		if *name == "" || overrides["trials"] {
			log.Fatal("-wav needs one -case and no -trials")
		}
	} else {
		fmt.Printf("seed %d, %d trials per cell\n", *seed, *trials)
		fmt.Printf("%-12s %7s %8s %6s %6s %6s\n", "path", "SNR dB", "sweep Hz", "QPSK", "16-QAM", "64-QAM")
	}
	ran := false
	for _, p := range suite {
		if *name != "" && p.name != *name {
			continue
		}
		ran = true
		if overrides["snr"] {
			p.snr = *snr
		}
		if overrides["sweep"] {
			p.sweep = *sweep
		}
		if *wav {
			if err := replay(os.Stdin, os.Stdout, p, *seed); err != nil {
				log.Fatal(err)
			}
			return
		}
		noise := "off"
		if p.snr != 0 {
			noise = fmt.Sprintf("%g", p.snr)
		}
		fmt.Printf("%-12s %7s %8g", p.name, noise, p.sweep)
		for _, m := range modes {
			n := 0
			for i := range *trials {
				if trial(m, *seed+int64(i), p) {
					n++
				}
			}
			fmt.Printf(" %6d", n)
		}
		fmt.Println()
	}
	if !ran {
		log.Fatal("unknown case")
	}
}
