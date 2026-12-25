package burst

import (
	"math"
	"math/cmplx"
)

// Estimate each axis from the LDPC log odds, keeping the pilots exact.
// In Gray order each binary sign is the product of the signs up to that bit.
func estimateSymbols(mode Profile, target []complex128, metrics []float64) {
	rand := sequence(whiteningSeed)
	order := bitOrder[mode]
	n := formats[mode].bitsPerAxis
	scale := mode.axis(0) / float64((int(1)<<n)-1)
	axis := func() float64 {
		sign, value := 1., 0.
		for range n {
			m := metrics[order[0]]
			order = order[1:]
			if rand.next()&1 != 0 {
				m = -m
			}
			sign *= math.Tanh(.5 * m)
			value = 2*value + sign
		}
		return scale * value
	}
	for k := startData; k < endData; k += groupLen {
		for j := 1; j < groupLen; j++ {
			target[2*(k+j)] = complex(axis(), axis())
		}
	}
}

const (
	echoHalf = 26 // 6.5 ms on each side at 4 kHz
	echoFFT  = 512
)

// Fit the forward channel over 180 ms. Each pass correlates the prediction
// error with the estimated symbols. Odd samples of the symbol train are zero.
func fitEchoes(x, target []complex128, center int, fine bool) [echoFFT]complex128 {
	const radius = 180
	lo, hi := max(echoHalf, center-radius), min(count-echoHalf, center+radius)
	var energy float64
	for i := lo; i < hi; i++ {
		energy += power(target[2*i])
	}
	var h [echoFFT]complex128
	passes, ridge := 3, .08
	if fine {
		// Resolve closely spaced 64-QAM levels with less shrinkage.
		passes, ridge = 5, .02
	}
	for pass := range passes {
		var delta [2*echoHalf + 1]complex128
		for i := 2 * lo; i < 2*hi; i++ {
			err := x[i]
			if pass > 0 {
				for lag := -echoHalf + (i & 1); lag <= echoHalf; lag += 2 {
					err -= h[lag&(echoFFT-1)] * target[i-lag]
				}
			}
			for lag := -echoHalf + (i & 1); lag <= echoHalf; lag += 2 {
				delta[lag+echoHalf] += cmplx.Conj(target[i-lag]) * err
			}
		}
		// Damped least squares with negative delays at the end of the FFT.
		for j, v := range delta {
			i := (j - echoHalf) & (echoFFT - 1)
			h[i] += .7 * (v/complex(energy, 0) - complex(ridge, 0)*h[i])
		}
	}
	return h
}

// Subtract the predicted echoes and equalize the residual in overlapping
// 128 ms blocks. Fold both halves of the spectrum to return to 2,000 baud.
func cancelEchoes(x, target []complex128, fine bool) []complex128 {
	const hop = echoFFT / 4 // symbols per half block
	const noiseFloor = 2.0  // normalized to the input power at two samples per symbol
	out := make([]complex128, count)
	for k := startData; k < endData+hop; k += hop {
		h := fitEchoes(x, target, k, fine)
		var rx, tx [echoFFT]complex128
		start := 2 * (k - hop)
		copy(rx[:], x[start:])
		copy(tx[:], target[start:])
		fft(h[:], 1)
		fft(rx[:], 1)
		fft(tx[:], 1)

		// Each pair of bins carries the same transmitted symbol spectrum.
		// Limit noise gain in deep fades and restore the mean response below.
		var gain float64
		for i := range echoFFT / 2 {
			j := i + echoFFT/2
			p := power(h[i]) + power(h[j])
			gain += p / (p + noiseFloor)
			received := cmplx.Conj(h[i])*rx[i] + cmplx.Conj(h[j])*rx[j]
			rx[i] = (received - tx[i]*complex(p, 0)) / complex(p+noiseFloor, 0)
		}
		fft(rx[:echoFFT/2], -1)
		for j := max(startData, k-hop); j < min(endData, k+hop); j++ {
			weight := 1 - math.Abs(float64(j-k))/hop
			correction := rx[j-k+hop] / complex(max(1e-6, gain), 0)
			out[j] += complex(weight, 0) * (target[2*j] + correction)
		}
	}
	return out
}

// A delayed copy with a frequency offset makes the correlation at its
// delay rotate. Search delays of 0.5–4 ms using one correlation per 50 ms.
// Subtract the mean to ignore stationary reflections.
func cancelRotatingEcho(x []complex128) {
	const hop, bins = 200, 256
	const blocks = 2 * count / hop
	var delay int
	var rate float64
	var gain complex128
	for d := 2; d <= 16; d++ {
		var corr [bins]complex128
		var mean complex128
		for i := d; i < len(x); i++ {
			v := x[i] * cmplx.Conj(x[i-d]) / hop
			corr[i/hop] += v
			mean += v / blocks
		}
		for i := range blocks {
			corr[i] -= mean
		}
		fft(corr[:], -1)
		for k := -bins / 2; k < bins/2; k++ {
			v := corr[(k+bins)%bins] / blocks
			if power(v) > power(gain) {
				gain = v
				delay = d
				rate = 2 * math.Pi * float64(k) / (bins * hop)
			}
		}
	}
	if cmplx.Abs(gain) < .1 {
		return
	}
	// The first correlation is centered half a block after sample zero.
	for i := delay; i < len(x); i++ {
		x[i] -= x[i-delay] * gain * cmplx.Rect(1, rate*(float64(i)-(hop-1)/2.0))
	}
}

// In-place radix-2 transform. Neither direction scales the result.
func fft(x []complex128, direction float64) {
	for i, j := 1, 0; i < len(x); i++ {
		bit := len(x) / 2
		for j&bit != 0 {
			j ^= bit
			bit >>= 1
		}
		j ^= bit
		if i < j {
			x[i], x[j] = x[j], x[i]
		}
	}
	for half := 1; half < len(x); half *= 2 {
		step := cmplx.Rect(1, direction*math.Pi/float64(half))
		for start := 0; start < len(x); start += 2 * half {
			w := complex(1., 0)
			for j := start; j < start+half; j++ {
				t := x[j+half] * w
				x[j+half] = x[j] - t
				x[j] += t
				w *= step
			}
		}
	}
}
