// Package picture fits AV1 images into FRIES frames. The burst package
// converts those frames to and from PCM samples.
package picture

import (
	"errors"
	"image"
	"slices"
	"strconv"

	"github.com/reynico/fries/burst"
)

// Encoder scales a source to w × h, then encodes crop as one AV1 still.
// CRF 0 requests lossless encoding. Each call must return independent bytes.
type Encoder func(w, h int, crop image.Rectangle, crf int) ([]byte, error)

// Fit chooses the resolution and quality for an image already scaled to
// fit within 640 × 480. The encoder may run several times per quadrant.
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
	var target int
	grid, maxCRF := 1, 52
	limit := mode.Capacity()
	switch mode {
	case burst.QPSK:
		// A single busy quadrant can force all four to shrink.
		target, grid, limit, maxCRF = 320, 2, burst.TileCapacity, 60
	case burst.QAM16:
		target = 512
	case burst.QAM64:
		target = fullSize
	default:
		return burst.Frame{}, errors.New("unknown transmit mode")
	}
	limit -= len(prefix)

	// Try the same scale across the grid. An empty slice means a region overflowed.
	scaled := func(d, size int) int { return max(1, (d*size+fullSize*grid/2)/(fullSize*grid)) }
	region := func(w, h, i int) image.Rectangle { return image.Rect(0, 0, w, h).Add(image.Pt(i%grid*w, i/grid*h)) }
	try := func(size, crf int) ([][]byte, error) {
		w, h := scaled(width, size), scaled(height, size)
		streams := make([][]byte, grid*grid)
		for i := range streams {
			crop := region(w, h, i)
			b, err := encode(w*grid, h*grid, crop, crf)
			if err != nil {
				return nil, err
			}
			if len(b) == 0 || len(b) > limit {
				return nil, nil
			}
			streams[i] = b
		}
		return streams, nil
	}
	// Try lossless first. Simple graphics may still fit at full size with light compression.
	size, q := fullSize, 0
	best, err := try(size, q)
	if err == nil && best == nil && grid == 2 {
		q = 8
		best, err = try(size, q)
	}
	if err == nil && best == nil {
		q = maxCRF
		size, best, err = fitSize(target, func(size int) ([][]byte, error) { return try(size, q) })
	}
	if err != nil {
		return burst.Frame{}, err
	}
	if best == nil {
		return burst.Frame{}, errors.New("cannot fit image in " + strconv.Itoa(mode.Capacity()) + " bytes")
	}

	// Spend the remaining bytes in each region on detail.
	w, h := scaled(width, size), scaled(height, size)
	for i := range best {
		crop := region(w, h, i)
		low, high := -1, q
		for low+1 < high {
			mid := (low + high) / 2
			b, err := encode(w*grid, h*grid, crop, mid)
			if err != nil {
				return burst.Frame{}, err
			}
			if len(b) > 0 && len(b) <= limit {
				high, best[i] = mid, b
			} else {
				low = mid
			}
		}
	}
	if len(prefix) != 0 {
		for i, stream := range best {
			best[i] = slices.Concat(prefix, stream)
		}
	}
	frame := burst.Frame{Mode: mode, Call: call}
	if grid == 2 {
		copy(frame.Tiles[:], best)
	} else {
		frame.Payload = best[0]
	}
	return frame, nil
}

// Search below the target only if its largest region exceeds the budget.
func fitSize(target int, try func(int) ([][]byte, error)) (int, [][]byte, error) {
	best, err := try(target)
	if best != nil || err != nil {
		return target, best, err
	}
	size := 0
	for upper := target; upper-size > 8; {
		mid := (size + upper) / 2
		streams, err := try(mid)
		if err != nil {
			return 0, nil, err
		}
		if streams != nil {
			size, best = mid, streams
		} else {
			upper = mid
		}
	}
	return size, best, nil
}
