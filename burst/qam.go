package burst

import (
	"math"

	"github.com/reynico/fries/burst/internal/fec"
)

const (
	whiteningSeed = 0x1234

	Rate       = 12000
	Samples    = 5 * Rate
	step       = 6 // 2000 symbols/s
	span       = step * 8
	leader     = 480 * step
	training   = 320
	profileLen = 100
	groupLen   = 10
	groups     = 900
	startData  = training + profileLen
	endData    = startData + groups*groupLen
	trailer    = 80
	count      = endData + trailer
)

var (
	bitOrder                [TiledQPSK + 1][]uint16 // At most 48,600 coded bits.
	pulse                   [2*span + 1]float64
	carrier                 [8]complex128
	syncSeq, pilots, ending []complex128
)

func init() {
	for m := QPSK; m <= QAM64; m++ {
		bitOrder[m] = interleaver(int(m) * fec.Bits)
	}
	// Interleave each tile within its own 225 pilot groups.
	order := interleaver(fec.TileBits)
	for i := range 4 {
		for _, j := range order {
			bitOrder[TiledQPSK] = append(bitOrder[TiledQPSK], uint16(i*fec.TileBits)+j)
		}
	}
	for i := range carrier {
		theta := math.Pi * float64(i) / 4
		carrier[i] = complex(math.Cos(theta), math.Sin(theta))
	}
	syncSeq = known(1, training)
	pilots = known(2, groups)
	ending = known(3, trailer)
	// Root raised cosine. The poles at +/-1.25 fall between samples.
	for j := range pulse {
		t := float64(j-span) / step
		if t == 0 {
			pulse[j] = .8 + .8/math.Pi
			continue
		}
		a := math.Pi * t
		pulse[j] = (math.Sin(.8*a) + .8*t*math.Cos(1.2*a)) / (a * (1 - .64*t*t))
	}
}

func known(seed sequence, n int) []complex128 {
	z := make([]complex128, n)
	for i := range z {
		z[i] = carrier[2*(seed.next()%4)+1]
	}
	return z
}

func marker(m Profile) []complex128 { return known(sequence(m)+90, profileLen) }

func (m Profile) bitsPerAxis() int {
	if m == TiledQPSK {
		return 1
	}
	return int(m)
}

// Gray labels on each axis. Scale each constellation to unit mean power.
func (m Profile) axis(level int) float64 {
	n := 1 << m.bitsPerAxis()
	return float64(2*level+1-n) / math.Sqrt(float64(2*(n*n-1))/3)
}

func referenceSymbols(mode Profile) []complex128 {
	ref := make([]complex128, count)
	copy(ref, syncSeq)
	copy(ref[training:], marker(mode))
	copy(ref[endData:], ending)
	for i, p := range pilots {
		ref[startData+groupLen*i] = p
	}
	return ref
}

func symbols(m Profile, bits []byte) []complex128 {
	order := bitOrder[m]
	rand := sequence(whiteningSeed)
	pos := 0
	axis := func() float64 {
		g := 0
		for range m.bitsPerAxis() {
			g = 2*g + (int(bits[order[pos]]) ^ (rand.next() & 1))
			pos++
		}
		return m.axis(g ^ (g >> 1) ^ (g >> 2))
	}
	z := referenceSymbols(m)
	for i := range groups {
		k := startData + groupLen*i
		for j := 1; j < groupLen; j++ {
			z[k+j] = complex(axis(), axis())
		}
	}
	return z
}

// Transmit returns exactly 60000 samples of mono PCM, including acquisition.
func Transmit(f Frame) ([]int16, error) {
	bits, err := f.encode()
	if err != nil {
		return nil, err
	}
	z := symbols(f.Mode, bits)
	baseband := make([]complex128, Samples)
	for i, v := range z {
		k := leader + i*step - span
		for j, p := range pulse {
			baseband[k+j] += v * complex(p, 0)
		}
	}
	pcm := make([]int16, Samples)
	for i := range pcm {
		if i < leader-span {
			ramp := min(1, float64(min(i, leader-span-i))/120)
			pcm[i] = int16(9000 * ramp * real(carrier[i%8]))
		} else {
			pcm[i] = int16(9500 * real(baseband[i]*carrier[i%8]))
		}
	}
	return pcm, nil
}

// Max-log soft decisions: distances to the nearest level carrying each bit.
func softBits(m Profile, z []complex128, weights []float64) []float64 {
	return demap(m, z, weights, nil)
}

func demap(m Profile, z []complex128, weights []float64, padding []paddedAxis) []float64 {
	order := bitOrder[m]
	out := make([]float64, len(order))
	rand := sequence(whiteningSeed)
	pos := 0
	axis := func(v, weight float64) {
		var a paddedAxis
		if padding != nil {
			a = padding[pos/m.bitsPerAxis()]
		} else {
			for range m.bitsPerAxis() {
				a.white = 2*a.white + (rand.next() & 1)
			}
		}
		for j := m.bitsPerAxis() - 1; j >= 0; j-- {
			if a.zeros&(1<<j) != 0 {
				out[order[pos]] = 100
				pos++
				continue
			}
			best := [2]float64{100, 100}
			for i := 0; i < 1<<m.bitsPerAxis(); i++ {
				label := i ^ (i >> 1) ^ a.white
				if label&a.zeros != 0 {
					continue
				}
				b := (label >> j) & 1
				d := v - m.axis(i)
				best[b] = min(best[b], d*d)
			}
			out[order[pos]] = weight * (best[1] - best[0])
			pos++
		}
	}
	for i := range groups {
		weight := 1.
		if weights != nil {
			weight = weights[i]
		}
		for j := 1; j < groupLen; j++ {
			s := z[startData+groupLen*i+j]
			axis(real(s), weight)
			axis(imag(s), weight)
		}
	}
	return out
}
