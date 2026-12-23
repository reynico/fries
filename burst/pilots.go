package burst

import (
	"math"
	"math/cmplx"
	"slices"
)

// Estimate the inverse channel from neighboring known symbols with a
// regularized least-squares fit. Zero target entries are unknown symbols.
func fitFilter(x, target []complex128, lo, hi, half int, ridge float64) []complex128 {
	n := 2*half + 1
	a := make([][]complex128, n)
	matrix := make([]complex128, n*(n+1))
	for i := range a {
		a[i] = matrix[i*(n+1) : (i+1)*(n+1)]
	}
	var energy float64
	for k := max(lo, half); k < min(hi, len(x)-half); k++ {
		if target[k] == 0 {
			continue
		}
		row := x[k-half : k+half+1]
		energy += power(x[k])
		for i, u := range row {
			for j, v := range row {
				a[i][j] += cmplx.Conj(u) * v
			}
			a[i][n] += cmplx.Conj(u) * target[k]
		}
	}
	for i := range a {
		a[i][i] += complex(ridge*energy+1e-9, 0)
	}
	for i := range a {
		d := a[i][i]
		for j := i; j <= n; j++ {
			a[i][j] /= d
		}
		for k := range a {
			if k == i {
				continue
			}
			c := a[k][i]
			for j := i; j <= n; j++ {
				a[k][j] -= c * a[i][j]
			}
		}
	}
	w := make([]complex128, n)
	for j := range w {
		w[j] = a[j][n]
	}
	return w
}

// Remove the residual frequency sweep before averaging pilot gains.
// A 30 ms lag resolves +/-16.7 Hz. Average across 600 ms to reduce
// phase errors caused by reflections on individual pilots.
func correctSweep(x, gains []complex128) {
	const lag, radius = 6, 60
	var rate [groups]float64
	for i := range rate {
		var d complex128
		for j := max(0, i-radius); j < min(groups-lag, i+radius-lag); j++ {
			d += gains[j+lag] * cmplx.Conj(gains[j])
		}
		rate[i] = cmplx.Phase(d) / (lag * groupLen)
	}
	var phase float64
	for k := startData; k < len(x); k++ {
		i := (k - startData) / groupLen
		rot := cmplx.Rect(1, -phase)
		x[k] *= rot
		if k < endData && (k-startData)%groupLen == 0 {
			gains[i] *= rot
		}
		phase += rate[min(i, groups-1)]
	}
}

func equalizePilots(raw, gains, ref []complex128, radius, length, block int) []complex128 {
	x := append([]complex128(nil), raw...)
	for i := startData; i < count; i++ {
		near := min(groups-1, (i-startData)/groupLen)
		var sum complex128
		var weight float64
		for j := max(0, near-radius); j <= min(groups-1, near+radius); j++ {
			d := float64(i-startData)/groupLen - float64(j)
			w := math.Max(0, 1-math.Abs(d)/float64(radius+1))
			sum += gains[j] * complex(w, 0)
			weight += w
		}
		if cmplx.Abs(sum) > .05*weight {
			x[i] *= complex(weight, 0) / sum
		} else {
			x[i] = 0
		}
	}
	return filterBlocks(x, ref, length, block, 1, .01)
}

// Crossfade adjacent inverse filters at one or two samples per symbol.
func filterBlocks(x, ref []complex128, length, block, stride int, ridge float64) []complex128 {
	out := make([]complex128, count)
	fit := func(k int) []complex128 { return fitFilter(x, ref, (k-block)*stride, (k+block)*stride, length, ridge) }
	prev := fit(startData)
	for k := startData; k < endData; k += block {
		next := fit(k + block)
		for i := k; i < min(k+block, endData); i++ {
			u := complex(float64(i-k)/float64(block), 0)
			for j := range prev {
				out[i] += x[i*stride+j-length] * (prev[j] + u*(next[j]-prev[j]))
			}
		}
		prev = next
	}
	return out
}

// Fades and noise change the reliability of the received data. Estimate
// the local noise power from the error on the adjacent reference pilots.
func pilotWeights(z []complex128) []float64 {
	const radius = 50
	weights := make([]float64, groups)
	var sum [groups + 1]float64
	for i, p := range pilots {
		sum[i+1] = sum[i] + power(z[startData+i*groupLen]-p)
	}
	for i := range weights {
		a, b := max(i-radius, 0), min(i+radius+1, groups)
		// Cap confidence for very clean sections and near-perfect fits.
		variance := (sum[b] - sum[a]) / float64(b-a)
		weights[i] = 1 / max(.003, variance)
	}
	return weights
}

// A voice path can smear a symbol across adjacent sampling instants. Keep
// two samples per symbol and learn the timing and the inverse filter together.
func fractionalSamples(raw []complex128, radius int) []complex128 {
	const stride = step / 2
	x := make([]complex128, 2*count)
	energy := make([]float64, len(x)+1)
	for i := range x {
		x[i] = raw[i*stride]
		energy[i+1] = energy[i] + power(x[i])
	}
	for i := range x {
		lo, hi := max(0, i-radius), min(len(x), i+radius)
		x[i] /= complex(math.Sqrt((1+energy[hi]-energy[lo])/float64(hi-lo)), 0)
	}
	return x
}

func (partial *Frame) decodeFractional(raw, ref []complex128, mode Profile, omega float64) (Frame, error) {
	x := fractionalSamples(raw, 300) // 75 ms on either side
	target := make([]complex128, len(x))
	for i, v := range ref {
		target[2*i] = v
	}
	// For QAM, try the longer fit first. Keep the original samples and
	// pilots for the short filters if the channel changes within a frame.
	if mode != QPSK {
		if f, err := partial.decodeSteady(slices.Clone(x), slices.Clone(target), mode); err == nil {
			return f, nil
		}
	}
	for i := range x {
		x[i] *= cmplx.Rect(1, -omega*float64(i)/2)
	}
	z := filterBlocks(x, target, 22, 320, 2, .06)
	for pass := 0; ; pass++ {
		metrics := softBits(mode, z)
		if mode == QPSK {
			useTilePadding(metrics)
		}
		f, err := partial.parse(mode, metrics)
		if err == nil {
			return f, nil
		}
		if pass == 8 {
			if mode == QPSK {
				return f, err
			}
			return partial.decodeSlowQAM(x, ref, mode)
		}
		// LDPC updates the bit estimates in place, even if a CRC failed.
		estimateSymbols(mode, target, metrics)
		z = cancelEchoes(x, target)
	}
}

func (partial *Frame) decodeSteady(x, target []complex128, mode Profile) (Frame, error) {
	drift := fractionalDrift(x, target)
	for i := range x {
		x[i] *= cmplx.Rect(1, -drift*float64(i))
	}
	metrics := softBits(mode, filterFractional(x, target))
	f, err := partial.parse(mode, metrics)
	if err == nil {
		return f, nil
	}
	bits := make([]byte, len(metrics))
	for i, m := range metrics {
		if m < 0 {
			bits[i] = 1
		}
	}
	for i, v := range symbols(mode, bits) {
		target[2*i] = v
	}
	return partial.parse(mode, softBits(mode, filterFractional(x, target)))
}

// On steadier QAM paths, average more pilots to resolve close levels.
// Start from the known symbols, then refit with soft data estimates.
func (partial *Frame) decodeSlowQAM(x, ref []complex128, mode Profile) (Frame, error) {
	target := make([]complex128, len(x))
	for i, v := range ref {
		target[2*i] = v
	}
	z := filterBlocks(x, target, 22, 640, 2, .008)
	for pass := 0; ; pass++ {
		var total float64
		for k := startData; k < endData; k++ {
			total += power(z[k])
		}
		normalizePower(z, total)
		metrics := softBits(mode, z)
		f, err := partial.parse(mode, metrics)
		if err == nil || pass == 4 {
			return f, err
		}
		estimateSymbols(mode, target, metrics)
		z = filterBlocks(x, target, 16, 480, 2, .004)
	}
}

// Estimate slow phase drift between the outer thirds of the frame.
func fractionalDrift(x, target []complex128) float64 {
	mean := func(lo, hi int) (complex128, float64) {
		var gain complex128
		var pos, n int
		for i := lo; i < hi; i++ {
			if target[i] != 0 {
				gain += x[i] * cmplx.Conj(target[i])
				pos += i
				n++
			}
		}
		return gain, float64(pos) / float64(n)
	}
	early, t0 := mean(0, len(x)/3)
	late, t1 := mean(2*len(x)/3, len(x))
	return cmplx.Phase(late*cmplx.Conj(early)) / (t1 - t0)
}

// Fit each half separately and blend over the shared 750 ms.
func filterFractional(x, target []complex128) []complex128 {
	const ridge = 1e-4
	const half = 40 // 10 ms of audio on either side
	const mid = startData + groups*groupLen/2
	const overlap = groups * groupLen / 12
	const lo, hi = mid - overlap, mid + overlap
	a := fitFilter(x, target, 0, hi*2, half, ridge)
	b := fitFilter(x, target, lo*2, len(x), half, ridge)
	var total float64
	z := make([]complex128, count)
	for k := startData; k < endData; k++ {
		u := complex(min(1, max(0, float64(k-lo)/(hi-lo))), 0)
		for j, v := range a {
			z[k] += x[2*k-half+j] * (v + u*(b[j]-v))
		}
		total += power(z[k])
	}
	normalizePower(z, total)
	return z
}

// Regularization reduces gain. Restore unit mean power before demapping.
func normalizePower(z []complex128, total float64) {
	scale := complex(math.Sqrt(float64(endData-startData)/max(total, 1e-12)), 0)
	for k := startData; k < endData; k++ {
		z[k] *= scale
	}
}
