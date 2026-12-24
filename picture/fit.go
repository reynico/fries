// Package picture fits AV1 images into FRIES frames. The burst package
// converts those frames to and from PCM samples.
package picture

import (
	"errors"
	"slices"
	"strconv"

	"github.com/reynico/fries/burst"
)

// Encoder scales a source to w × h and encodes it as one AV1 still.
// CRF 0 requests lossless encoding. Each call must return independent bytes.
type Encoder func(w, h, crf int) ([]byte, error)

// Fit chooses the resolution and quality for an image already scaled to
// fit within 640 × 480. The encoder may run several times.
func Fit(width, height int, call string, mode burst.Profile, encode Encoder) (burst.Frame, error) {
	return Caption{}.Fit(width, height, call, mode, encode)
}

// Fit reserves space for the caption before choosing AV1 quality.
func (c Caption) Fit(width, height int, call string, mode burst.Profile, encode Encoder) (burst.Frame, error) {
	const fullSize = 640
	if width < 1 || width > fullSize || height < 1 || height > 480 {
		return burst.Frame{}, errors.New("invalid frame dimensions")
	}
	call, err := burst.NormalizeCallsign(call)
	if err != nil {
		return burst.Frame{}, err
	}
	if encode == nil {
		return burst.Frame{}, errors.New("missing AV1 encoder")
	}
	prefix, err := c.prefix()
	if err != nil {
		return burst.Frame{}, err
	}
	target, maxCRF := fullSize, 52
	switch mode {
	case burst.QPSK:
		target, maxCRF = 320, 60
	case burst.QAM16:
		target = 512
	case burst.QAM64:
	default:
		return burst.Frame{}, errors.New("unknown transmit mode")
	}
	limit := mode.Capacity() - len(prefix)

	// A nil stream means the image exceeded the budget.
	scaled := func(d, size int) int { return max(1, (d*size+fullSize/2)/fullSize) }
	try := func(size, crf int) ([]byte, error) {
		b, err := encode(scaled(width, size), scaled(height, size), crf)
		if err != nil || len(b) == 0 || len(b) > limit {
			return nil, err
		}
		return b, nil
	}
	// Try lossless first. In Robust, simple graphics may still fit at full size with light compression.
	size, q := fullSize, 0
	best, err := try(size, q)
	if err == nil && best == nil && mode == burst.QPSK {
		q = 8
		best, err = try(size, q)
	}
	if err == nil && best == nil {
		q = maxCRF
		size, best, err = fitSize(target, func(size int) ([]byte, error) { return try(size, q) })
	}
	if err != nil {
		return burst.Frame{}, err
	}
	if best == nil {
		return burst.Frame{}, errors.New("cannot fit image in " + strconv.Itoa(mode.Capacity()) + " bytes")
	}

	// Spend the remaining bytes on detail.
	for low, high := -1, q; low+1 < high; {
		mid := (low + high) / 2
		b, err := try(size, mid)
		if err != nil {
			return burst.Frame{}, err
		}
		if b != nil {
			high, best = mid, b
		} else {
			low = mid
		}
	}
	return burst.Frame{Mode: mode, Call: call, Payload: slices.Concat(prefix, best)}, nil
}

// Search below the target only if it exceeds the budget.
func fitSize(target int, try func(int) ([]byte, error)) (int, []byte, error) {
	best, err := try(target)
	if best != nil || err != nil {
		return target, best, err
	}
	size := 0
	for upper := target; upper-size > 8; {
		mid := (size + upper) / 2
		b, err := try(mid)
		if err != nil {
			return 0, nil, err
		}
		if b != nil {
			size, best = mid, b
		} else {
			upper = mid
		}
	}
	return size, best, nil
}
