package burst

import (
	"errors"
	"math"
	"math/cmplx"
	"strconv"
)

const maxRecordingSeconds = 30

var recordingTooLong = errors.New("use a recording up to " + strconv.Itoa(maxRecordingSeconds) + " seconds long")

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

// Coherent matching helps on acoustically filtered audio. Differential
// matching also works when a tuning offset rotates the phase.
func match(x, seq []complex128) float64 {
	var sum, diff, prev complex128
	var energy float64
	for i, c := range seq {
		v := x[i*step] * cmplx.Conj(c)
		sum += v
		diff += v * cmplx.Conj(prev)
		energy += power(v)
		prev = v
	}
	energy++
	return max(cmplx.Abs(diff)/energy, math.Sqrt(power(sum)/(energy*float64(len(seq)))))
}

func peak(x, seq []complex128, lo, hi int) (float64, bool) {
	pos := -1
	best := 0.0
	for i := max(lo, 1); i <= min(hi, len(x)-len(seq)*step-2); i++ {
		score := match(x[i:], seq)
		if score > best {
			best = score
			pos = i
		}
	}
	if best < .43 {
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
	for shift := -80; shift <= 80; shift++ {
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
	for i := from; i+training*step <= len(x); i += 2 {
		if match(x[i:], syncSeq[:96]) < .48 {
			continue
		}
		start, ok := peak(x, syncSeq, i-step, i+step)
		if !ok {
			continue
		}
		// A short burst of noise can dominate the energy-weighted match.
		// Check that phases agree across the marker with a cap on
		// each contribution, including when the carrier is detuned.
		at := int(math.Round(start))
		var sum, diff, prev complex128
		for j, c := range syncSeq {
			v := x[at+j*step] * cmplx.Conj(c)
			v /= complex(max(1, cmplx.Abs(v)), 0)
			sum += v
			diff += v * cmplx.Conj(prev)
			prev = v
		}
		if max(cmplx.Abs(sum), cmplx.Abs(diff)) > .22*training {
			return start, true
		}
	}
	return 0, false
}

func acquire(x []complex128) ([]complex128, int, error) {
	if len(x) < endData*step-80 {
		duration := strconv.FormatFloat(float64(len(x))/Rate, 'f', 2, 64)
		return nil, 0, errors.New("Recording too short (" + duration + " s)")
	}
	err := errors.New("No start marker detected")
	for from := 0; ; {
		start, ok := findStart(x, from)
		if !ok {
			return nil, 0, err
		}
		nominal := int(start) + endData*step
		if nominal-80 > len(x) {
			return nil, 0, errors.New("Recording ended early")
		}
		end, locked := peak(x, ending, nominal-80, nominal+80)
		interval := (end - start) / endData
		if !locked || pilotScore(x, start, interval) < .30 {
			if estimate, good := pilotInterval(x, start); good {
				interval = estimate
			} else if !locked {
				err = errors.New("Lost frame timing")
				from = int(start) + training*step
				continue
			}
		}
		z := make([]complex128, count)
		for j := range z {
			z[j] = sample(x, start+float64(j)*interval)
		}
		return z, int(math.Round(start)), nil
	}
}

func equalize(z []complex128) []complex128 {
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
		return nil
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
	return out
}

func pilotGains(z []complex128) [groups + 1]complex128 {
	var h [groups + 1]complex128
	for i, p := range pilots {
		h[i] = z[startData+groupLen*i] * cmplx.Conj(p)
	}
	h[groups] = z[endData] * cmplx.Conj(ending[0])
	return h
}

func track(z, gains []complex128) {
	mean := func(i int) complex128 {
		var sum complex128
		for j := i - 2; j <= i+2; j++ {
			sum += gains[max(0, min(groups, j))] / 5
		}
		return sum
	}
	a := mean(0)
	for i := range groups {
		b := mean(i + 1)
		for j := 1; j < groupLen; j++ {
			gain := a + (b-a)*complex(float64(j)/groupLen, 0)
			k := startData + i*groupLen + j
			if cmplx.Abs(gain) < .2 {
				z[k] = 0
			} else {
				z[k] /= gain
			}
		}
		a = b
	}
}

// Receive needs only the recorded audio. It identifies the mode on air.
func Receive(pcm []int16) (Frame, error) {
	if len(pcm) > maxRecordingSeconds*Rate {
		return Frame{}, recordingTooLong
	}
	x := downconvert(pcm)
	samples, start, err := acquire(x)
	if err != nil {
		return Frame{}, err
	}
	z := equalize(samples)
	if z == nil {
		return Frame{}, invalid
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
		if mode != QAM64 || best < .5*math.Sqrt(profileLen*energy) {
			return Frame{}, invalid
		}
	}
	// Keep the short equalizer as the inexpensive first attempt.
	var partial Frame
	gains := pilotGains(z)
	track(z, gains[:])
	if frame, err := partial.parse(mode, softBits(mode, z, nil)); err == nil {
		return frame, nil
	}

	// Both filters use the same corrected samples and known symbols.
	ref := referenceSymbols(mode)
	correctSweep(samples, gains[:groups])
	for _, filter := range []struct{ radius, half, block int }{
		{8, 16, 800},                    // follow changes in gain
		{48, 30, groups * groupLen / 2}, // handle delayed reflections
	} {
		y := equalizePilots(samples, gains[:groups], ref, filter.radius, filter.half, filter.block)
		if frame, err := partial.parse(mode, softBits(mode, y, pilotWeights(y))); err == nil {
			return frame, nil
		}
	}
	if len(x)-start >= count*step {
		if f, err := partial.decodeFractional(x[start:], ref, mode); err == nil {
			return f, nil
		}
		if mode == QAM64 {
			return decodePadded(x[start:])
		}
	}
	if partial.Call != "" {
		return partial, nil
	}
	return Frame{}, invalid
}
