package burst

import (
	"errors"
	"math"
	"math/cmplx"
	"strconv"
)

const (
	maxRecordingSeconds = 30
	maxTimingShift      = 160 // ±13.3 ms at 12 kHz for clock drift and changes in the strongest path
)

var errRecordingTooLong = errors.New("use a recording up to " + strconv.Itoa(maxRecordingSeconds) + " seconds long")

func power(z complex128) float64 { return real(z)*real(z) + imag(z)*imag(z) }

func downconvert(pcm []int16) []complex128 {
	mixed := make([]complex128, len(pcm))
	for i, s := range pcm {
		mixed[i] = complex(float64(s), 0) * cmplx.Conj(carrier[i%8])
	}
	y := make([]complex128, len(pcm))
	for i := span; i < len(y)-span; i++ {
		var v complex128
		for j, p := range pulse {
			v += mixed[i-span+j] * complex(p, 0)
		}
		y[i] = v
	}
	return y
}

// Sum the training correlation in 16 ms sections. A tuning offset can
// rotate the phase several times over the full 160 ms sequence.
func match(x, seq []complex128) float64 {
	return correlation(x, seq, false)
}

func correlation(x, seq []complex128, phaseOnly bool) float64 {
	var sum, diff, prev complex128
	var energy, coherent float64
	for i, c := range seq {
		v := x[i*step] * cmplx.Conj(c)
		if phaseOnly {
			v /= complex(max(1, cmplx.Abs(v)), 0)
			energy++
		} else {
			energy += power(v)
		}
		sum += v
		if len(seq) > trailer && i%32 == 31 {
			coherent += cmplx.Abs(sum)
			sum = 0
		}
		diff += v * cmplx.Conj(prev)
		prev = v
	}
	energy++
	return max(cmplx.Abs(diff)/energy, (coherent+cmplx.Abs(sum))/math.Sqrt(energy*float64(len(seq))))
}

func peak(x, seq []complex128, lo, hi int, threshold float64) (float64, bool) {
	pos := -1
	best := 0.0
	for i := max(lo, 1); i <= min(hi, len(x)-len(seq)*step-2); i++ {
		score := match(x[i:], seq)
		if score > best {
			best = score
			pos = i
		}
	}
	if best < threshold {
		return 0, false
	}
	left := match(x[pos-1:], seq)
	right := match(x[pos+1:], seq)
	d := 2 * (2*best - left - right)
	frac := 0.
	if d > 0 {
		frac = max(-.5, min(.5, (right-left)/d))
	}
	return float64(pos) + frac, true
}

func sample(x []complex128, pos float64) complex128 {
	k := int(pos)
	if k+1 >= len(x) {
		return 0
	}
	return x[k] + complex(pos-float64(k), 0)*(x[k+1]-x[k])
}

// If the final marker was cut off, estimate clock drift from the 900
// known symbols interleaved with the payload. Their phase differences
// stay consistent at the correct interval, even with a frequency offset.
func pilotScore(x []complex128, start, dt float64) float64 {
	var prev, diff complex128
	var energy float64
	for i, p := range pilots {
		v := sample(x, start+dt*float64(startData+i*groupLen)) * cmplx.Conj(p)
		diff += v * cmplx.Conj(prev)
		energy += power(v)
		prev = v
	}
	return cmplx.Abs(diff) / (1 + energy)
}

func pilotInterval(x []complex128, start float64) (float64, bool) {
	var best, interval float64
	for shift := -maxTimingShift; shift <= maxTimingShift; shift++ {
		dt := step + float64(shift)/endData
		score := pilotScore(x, start, dt)
		if score > best {
			best = score
			interval = dt
		}
	}
	return interval, best > .28
}

// FrameStart locates a transmission from its training symbols. The sample
// offset can be negative if the window starts partway through the leader.
func FrameStart(pcm []int16) (int, bool) {
	start, ok := findStart(downconvert(pcm), 0)
	if !ok {
		return 0, false
	}
	return int(math.Round(start)) - leader, true
}

func findStart(x []complex128, from int) (float64, bool) {
	const minTraining = .33
	for i := from; i+training*step <= len(x); i += 2 {
		if match(x[i:], syncSeq[:96]) < .37 {
			continue
		}
		// A weaker arrival can pass the short check first. Use the
		// strongest training match within the next 6 ms.
		start, ok := peak(x, syncSeq, i-step, i+12*step, minTraining)
		if !ok {
			continue
		}
		// Confirm over the same 16 ms sections with equal weight per
		// symbol. A single loud click cannot supply a full training match.
		at := int(math.Round(start))
		if correlation(x[at:], syncSeq, true) > minTraining {
			return start, true
		}
	}
	return 0, false
}

func acquire(x []complex128) ([]complex128, int, error) {
	if len(x) < endData*step-maxTimingShift {
		duration := strconv.FormatFloat(float64(len(x))/Rate, 'f', 2, 64)
		return nil, 0, errors.New("recording too short (" + duration + " s)")
	}
	err := errors.New("no start marker detected")
	for from := 0; ; {
		start, ok := findStart(x, from)
		if !ok {
			return nil, 0, err
		}
		nominal := int(start) + endData*step
		if nominal-maxTimingShift > len(x) {
			return nil, 0, errors.New("recording ended early")
		}
		end, locked := peak(x, ending, nominal-maxTimingShift, nominal+maxTimingShift, .43)
		interval := (end - start) / endData
		if !locked || pilotScore(x, start, interval) < .30 {
			if estimate, good := pilotInterval(x, start); good {
				interval = estimate
			} else if !locked {
				// A fade can erase the trailer and most pilots. With a clear
				// Robust marker, try nominal timing for the surviving slots.
				at := int(math.Round(start)) + training*step
				if match(x[at:], marker(QPSK)) < .43 {
					err = errors.New("lost frame timing")
					from = int(start) + training*step
					continue
				}
				interval = step
			}
		}
		z := make([]complex128, count)
		for j := range z {
			z[j] = sample(x, start+float64(j)*interval)
		}
		return z, int(math.Round(start)), nil
	}
}

// Return the equalized symbols and the carrier offset in radians per symbol.
func equalize(z []complex128) ([]complex128, float64) {
	var ref [training]complex128
	for i, v := range syncSeq {
		ref[i] = z[i] * cmplx.Conj(v)
	}
	// Refine frequency with progressively longer lags to unwrap phase.
	omega := 0.
	for _, lag := range []int{1, 8, 40, 150} {
		var c complex128
		for j := lag; j < training; j++ {
			c += ref[j] * cmplx.Conj(ref[j-lag])
		}
		omega += cmplx.Phase(c*cmplx.Rect(1, -omega*float64(lag))) / float64(lag)
	}
	var gain complex128
	for i, v := range ref {
		gain += v * cmplx.Rect(1, -omega*float64(i))
	}
	gain /= training
	if cmplx.Abs(gain) < 1 {
		return nil, 0
	}
	for i := range z {
		z[i] *= cmplx.Rect(1, -omega*float64(i)) / gain
	}

	// Train a short complex equalizer for the audio path.
	var taps [9]complex128
	const mid = len(taps) / 2
	taps[mid] = 1
	apply := func(i int) complex128 {
		var v complex128
		for j, w := range taps {
			v += w * z[i+j-mid]
		}
		return v
	}
	for pass := range 4 {
		for i := mid; i < training-mid; i++ {
			err := syncSeq[i] - apply(i)
			p := 1.
			for j := range taps {
				p += power(z[i+j-mid])
			}
			for j := range taps {
				taps[j] += err * cmplx.Conj(z[i+j-mid]) * complex(.35/(p*float64(pass+1)), 0)
			}
		}
	}
	out := make([]complex128, count)
	for i := mid; i < count-mid; i++ {
		out[i] = apply(i)
	}
	return out, omega
}

// Receive needs only the recorded audio. It identifies the mode on air.
func Receive(pcm []int16) (Frame, error) {
	if len(pcm) > maxRecordingSeconds*Rate {
		return Frame{}, errRecordingTooLong
	}
	x := downconvert(pcm)
	samples, start, err := acquire(x)
	if err != nil {
		return Frame{}, err
	}
	z, omega := equalize(samples)
	if z == nil {
		return Frame{}, errInvalid
	}
	var best float64
	var mode Profile
	for _, m := range profiles {
		var c complex128
		for i, v := range marker(m) {
			c += z[training+i] * cmplx.Conj(v)
		}
		if score := cmplx.Abs(c); score > best {
			best = score
			mode = m
		}
	}
	if best < profileLen/2 {
		// A drop in gain after training can leave a clear but quiet marker.
		var energy float64
		for _, v := range z[training:startData] {
			energy += power(v)
		}
		if energy == 0 || best < .33*math.Sqrt(profileLen*energy) {
			return Frame{}, errInvalid
		}
	}

	// Both filters use the same corrected samples and known symbols.
	var gains [groups]complex128
	for i, p := range pilots {
		gains[i] = z[startData+groupLen*i] * cmplx.Conj(p)
	}
	correctSweep(samples, gains[:])
	ref := referenceSymbols(mode)
	var partial Frame
	for _, filter := range []struct{ radius, half, block int }{
		{8, 16, 800},                    // follow changes in gain
		{48, 30, groups * groupLen / 2}, // handle delayed reflections
	} {
		y := equalizePilots(samples, gains[:], ref, filter.radius, filter.half, filter.block)
		if frame, err := partial.parse(mode, softBits(mode, y)); err == nil {
			return frame, nil
		}
	}
	if len(x)-start >= count*step-maxTimingShift {
		if f, err := partial.decodeFractional(x[start:], ref, mode, omega); err == nil {
			return f, nil
		}
		if mode == QAM64 {
			return decodePadded(x[start:], omega)
		}
	}
	if partial.Call != "" {
		return partial, nil
	}
	return Frame{}, errInvalid
}
