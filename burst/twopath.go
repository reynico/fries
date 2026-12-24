package burst

import (
	"math"
	"math/cmplx"
)

const pathRadius = 8 // symbols on either side of the training peak

// Response at a sample offset after the transmit and receive pulse filters.
func pulseOverlap(offset int) float64 {
	var sum float64
	for i := max(0, offset); i < len(pulse)+min(0, offset); i++ {
		sum += pulse[i] * pulse[i-offset]
	}
	return sum / step
}

// Fit a pair of arrivals to the pilots. Sum correlation energy in 100 ms
// blocks so a phase reversal cannot cancel a path. Search near the training
// peak for one arrival and up to 4 ms on either side for the other.
func pathDelays(raw []complex128, omega float64) (int, int) {
	const reach = step * pathRadius
	const block = 20 // pilots per estimate
	var corr [2*reach + 1][groups / block]complex128
	for j, p := range pilots {
		k := startData + j*groupLen
		ref := cmplx.Conj(p) * cmplx.Rect(1, -omega*float64(k))
		for i := range corr {
			corr[i][j/block] += raw[k*step+i-reach] * ref
		}
	}
	var first, second int
	var best float64
	for i := reach - step/2; i <= reach+step/2; i++ {
		for j := range corr {
			if i-4 < j && j < i+4 { // Peaks too close to resolve.
				continue
			}
			// Energy explained by both pulses, accounting for their overlap.
			overlap := pulseOverlap(i - j)
			var sum float64
			for k, x := range corr[i] {
				y := corr[j][k]
				sum += power(x) + power(y) - 2*overlap*real(x*cmplx.Conj(y))
			}
			score := sum / (1 - overlap*overlap)
			if score > best {
				first, second, best = i-reach, j-reach, score
			}
		}
	}
	return first, second
}

// Solve the two complex gains in signal = a*direct + b*echo by least squares.
func pathGains(signal, direct, echo []complex128) (complex128, complex128) {
	var xx, yy float64
	var xy, xs, ys complex128
	for i, s := range signal {
		x, y := direct[i], echo[i]
		xx += power(x)
		yy += power(y)
		xy += cmplx.Conj(x) * y
		xs += cmplx.Conj(x) * s
		ys += cmplx.Conj(y) * s
	}
	det := complex(max(xx*yy-power(xy), 1e-6), 0)
	return (xs*complex(yy, 0) - ys*xy) / det, (ys*complex(xx, 0) - xs*cmplx.Conj(xy)) / det
}

// Track two fading paths at 16 ms intervals. Only the gains change, so a
// short fit can follow a fade without having to relearn a long filter.
func decodeTwoPaths(raw, ref []complex128, omega float64) (Frame, error) {
	first, second := pathDelays(raw, omega)

	var taps [2*pathRadius + 1]complex128
	for i := range taps {
		taps[i] = complex(pulseOverlap((i-pathRadius)*step+first-second), 0)
	}
	signal := make([]complex128, count)
	for k := range signal {
		if i := k*step + first; i >= 0 && i < len(raw) {
			signal[k] = raw[i] * cmplx.Rect(1, -omega*float64(k))
		}
	}
	normalizeLocalPower(signal, 240)
	target := ref
	echo := make([]complex128, count)
	out := make([]complex128, count)
	radius := 240 // start with 240 ms of pilots
	const refinements = 12
	for pass := 0; pass <= refinements; pass++ {
		for k := startData; k < endData; k++ {
			var s complex128
			for i, tap := range taps {
				s += tap * target[k+pathRadius-i]
			}
			echo[k] = s
		}
		clear(out)
		const n, hop = 128, 32
		for center := startData; center < endData+hop; center += hop {
			lo, hi := max(startData, center-radius), min(endData, center+radius)
			a, b := pathGains(signal[lo:hi], target[lo:hi], echo[lo:hi])
			var h, rx, tx [n]complex128
			for i, tap := range taps {
				h[(i-pathRadius+n)%n] = b * tap
			}
			h[0] += a
			start := center - n/2
			copy(rx[:], signal[start:])
			copy(tx[:], target[start:])
			fft(h[:], 1)
			fft(rx[:], 1)
			fft(tx[:], 1)

			// Equalize the prediction error. Limit gain at spectral nulls.
			const floor = .12
			var gain float64
			for j, v := range h {
				p := power(v)
				rx[j] = (rx[j]*cmplx.Conj(v) - tx[j]*complex(p, 0)) / complex(floor+p, 0)
				gain += p / (floor + p)
			}
			fft(rx[:], -1)
			for k := max(center-hop, startData); k < min(endData, center+hop); k++ {
				w := 1 - math.Abs(float64(k-center))/hop
				out[k] += complex(w, 0) * (target[k] + rx[k-start]/complex(max(gain, 1e-6), 0))
			}
		}
		if pass < refinements {
			// Refine the channel with soft decisions, keeping the pilots exact.
			radius = 120
			variance := max(.018, .09*math.Pow(.7, float64(pass)))
			target = softTarget(nil, out, variance)
		}
	}
	return parse(QAM64, demap(QAM64, out, pilotWeights(out, 10), nil))
}
