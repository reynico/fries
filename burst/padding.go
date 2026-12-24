package burst

import (
	"math"
	"math/cmplx"

	"github.com/reynico/fries/burst/internal/fec"
)

// If a 64-QAM image fits in the first codeword, the other two encode
// only zeros. Interleaving and whitening turn them into known bits on
// both axes throughout the frame. Use these to track a moving audio path.
func decodePadded(raw []complex128, omega float64) (Frame, error) {
	x := fractionalSamples(raw, 70)
	correctCarrier(x, omega/2)
	limit := fec.Bytes * 8
	axes, ref := paddingReference(limit)
	target := ref
	pilots2x := make([]complex128, len(x))
	block, half := 110, 12
	for pass := 0; pass <= 5; pass++ {
		for i, v := range target {
			pilots2x[2*i] = v
		}
		z := filterBlocks(x, pilots2x, half, block, 2, .0003)
		// A partial constellation has less energy than the transmitted signal.
		var cross, energy float64
		for k := startData; k < endData; k++ {
			cross += real(z[k] * cmplx.Conj(ref[k]))
			energy += power(ref[k])
		}
		gain := cross / energy
		if gain < .32 {
			break
		}
		for i := range z {
			z[i] /= complex(gain, 0)
		}

		weights := paddingWeights(z, ref, axes)
		metrics := demap(QAM64, z, weights, axes)
		if pass == 0 {
			if cut := header*8 + paddingStart(metrics[header*8:limit]); cut < limit {
				limit = cut
				axes, ref = paddingReference(limit)
				target = ref
				continue
			}
		}
		f, err := parse(QAM64, metrics)
		if err == nil && (header+len(f.Payload))*8 <= limit {
			return f, nil
		}

		// Tighten the estimates as the filter converges.
		if pass < 5 {
			variance := max(.022, .09*math.Pow(.63, float64(pass-1)))
			target = softTarget(axes, z, variance)
			block = max(45, block-16)
			half++
		}
	}
	return Frame{}, errInvalid
}

// Search the payload for a suffix with more than two zeros per one.
// Leave 16 bytes of uncertainty at the boundary.
func paddingStart(metrics []float64) int {
	end := len(metrics)
	score, best, cut := 0, 0, end
	for i := end - 1; i >= 0; i-- {
		if metrics[i] < 0 {
			score -= 2
		} else {
			score++
		}
		if score > best {
			best, cut = score, i
		}
	}
	if best <= 128 {
		return end
	}
	return min(end, 8*((cut+7)/8+16))
}

// Masks use Gray bit order, most significant bit first.
type paddedAxis struct{ zeros, white int }

func paddingReference(limit int) ([]paddedAxis, []complex128) {
	order := bitOrder[QAM64]
	axes := make([]paddedAxis, len(order)/3)
	rand := sequence(whiteningSeed)
	for i := range axes {
		for _, bit := range order[3*i : 3*i+3] {
			axes[i].white = 2*axes[i].white + (rand.next() & 1)
			axes[i].zeros <<= 1
			if bit >= fec.Bits || int(bit) >= limit && bit < fec.Bytes*8 {
				axes[i].zeros++
			}
		}
	}
	return axes, softTarget(axes, nil, 0)
}

// Average possible 64-QAM levels. With nil axes, all levels are possible.
// With a variance estimate, weight levels by distance to the received symbol.
func softTarget(axes []paddedAxis, z []complex128, variance float64) []complex128 {
	target := referenceSymbols(QAM64)
	axis := func(a paddedAxis, v float64) float64 {
		sum, total := 0., 0.
		for i := range 8 {
			if (i^(i>>1)^a.white)&a.zeros != 0 {
				continue
			}
			level := QAM64.axis(i)
			weight := 1.
			if variance > 0 {
				weight = math.Exp(-(level - v) * (level - v) / variance)
			}
			sum += weight * level
			total += weight
		}
		return sum / max(1e-18, total)
	}
	i := 0
	for k := startData; k < endData; k++ {
		if target[k] != 0 {
			continue
		}
		var v complex128
		if z != nil {
			v = z[k]
		}
		var a, b paddedAxis
		if axes != nil {
			a, b = axes[i], axes[i+1]
		}
		target[k] = complex(axis(a, real(v)), axis(b, imag(v)))
		i += 2
	}
	return target
}

// Use the pilots and every fully known axis to estimate local noise.
func paddingWeights(z, ref []complex128, axes []paddedAxis) []float64 {
	var errors, samples [groups + 1]float64
	i := 0
	for j := range groups {
		k := startData + j*groupLen
		e, n := power(ref[k]-z[k]), 2.
		for pos := k + 1; pos < k+groupLen; pos++ {
			v := z[pos] - ref[pos]
			if axes[i].zeros == 7 {
				e += real(v) * real(v)
				n++
			}
			if axes[i+1].zeros == 7 {
				e += imag(v) * imag(v)
				n++
			}
			i += 2
		}
		errors[j+1] = errors[j] + e
		samples[j+1] = samples[j] + n
	}
	weights := make([]float64, groups)
	for j := range weights {
		lo, hi := max(0, j-10), min(groups, j+11)
		weights[j] = 1 / max(.004, 2*(errors[hi]-errors[lo])/(samples[hi]-samples[lo]))
	}
	return weights
}
