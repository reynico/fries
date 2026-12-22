package main

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"
	"math"
	"strconv"

	"github.com/reynico/fries/burst"
)

type result struct {
	data       []byte
	mime, info string
}

type picture struct {
	frame   burst.Frame
	setting string
}

// The codec scales the source to w × h before cropping each region.
type encoder func(w, h int, crop image.Rectangle, crf int) ([]byte, error)

func fit(width, height int, mode string, encode encoder) (picture, error) {
	const fullSize = 640
	var profile burst.Profile
	var target int
	maxCRF := 52
	switch mode {
	case "robust":
		profile, target, maxCRF = burst.TiledQPSK, 360, 56
	case "balanced":
		profile, target = burst.QAM16, 512
	case "fast", "":
		profile, target = burst.QAM64, fullSize
	default:
		return picture{}, errors.New("unknown transmit mode")
	}
	limit, grid := profile.Capacity(), 1
	if profile == burst.TiledQPSK {
		limit, grid = burst.TileCapacity, 2
	}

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
			if len(b) > limit {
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
		return picture{}, err
	}
	if best == nil {
		return picture{}, fmt.Errorf("cannot fit image in %d bytes", profile.Capacity())
	}

	// Spend each region's remaining bytes on detail.
	w, h := scaled(width, size), scaled(height, size)
	worst := 0
	for i := range best {
		crop := region(w, h, i)
		low, high := -1, q
		for low+1 < high {
			mid := (low + high) / 2
			b, err := encode(w*grid, h*grid, crop, mid)
			if err != nil {
				return picture{}, err
			}
			if len(b) <= limit {
				high, best[i] = mid, b
			} else {
				low = mid
			}
		}
		worst = max(worst, high)
	}
	frame := burst.Frame{Mode: profile}
	if grid == 2 {
		copy(frame.Tiles[:], best)
	} else {
		frame.Payload = best[0]
	}
	setting := "lossless"
	if worst != 0 {
		setting = fmt.Sprintf("CRF %d", worst)
		if grid == 2 {
			setting = "max " + setting
		}
	}
	return picture{frame, fmt.Sprintf("%d x %d / %s", w*grid, h*grid, setting)}, nil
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

func transmit(call string, p picture) (result, error) {
	p.frame.Call = call
	x, err := burst.Transmit(p.frame)
	if err != nil {
		return result{}, err
	}
	size := len(p.frame.Payload)
	for _, b := range p.frame.Tiles {
		size += len(b)
	}
	info := fmt.Sprintf("%d of %d bytes / %s", size, p.frame.Mode.Capacity(), p.setting)
	return result{burst.WAV(x), "audio/wav", info}, nil
}

// Export the decoder input, including rejected frames.
func captureWAV(body []byte, rate int) (result, error) {
	samples, err := burst.ReadMicrophone(body, rate)
	if err != nil {
		return result{}, err
	}
	return result{burst.WAV(samples), "audio/wav", "Receiver input"}, nil
}

// Report the frame start in browser samples relative to this window.
// An empty response means the training sequence has not arrived yet.
func scan(body []byte, rate int) (result, error) {
	if rate < 8000 || rate > 96000 || len(body) > rate*4 {
		return result{}, errors.New("scan up to one second of microphone audio")
	}
	pcm, err := burst.ReadMicrophone(body, rate)
	if err != nil {
		return result{}, err
	}
	out := result{mime: "text/plain"}
	if start, ok := burst.FrameStart(pcm); ok {
		offset := math.Round(float64(start) * float64(rate) / burst.Rate)
		out.data = []byte(strconv.Itoa(int(offset)))
	}
	return out, nil
}

func receive(body []byte, rate int) (burst.Frame, error) {
	var pcm []int16
	var err error
	if rate == 0 {
		pcm, err = burst.ReadWAV(body)
	} else {
		pcm, err = burst.ReadMicrophone(body, rate)
	}
	if err != nil {
		return burst.Frame{}, err
	}
	return burst.Receive(pcm)
}

func bars(call string) (result, error) {
	if call == "" {
		call = "N0CALL"
	}
	call, err := burst.NormalizeCallsign(call)
	if err != nil {
		return result{}, err
	}
	var b bytes.Buffer
	err = png.Encode(&b, testCard(call))
	return result{b.Bytes(), "image/png", call}, err
}
