package main

import (
	"bytes"
	"errors"
	"fmt"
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
	mode    burst.Profile
	stream  []byte
	setting string
}

func fit(width, height int, mode string, encode func(w, h, crf int) ([]byte, error)) (picture, error) {
	const fullSize, maxCRF = 640, 52
	var profile burst.Profile
	var target int
	switch mode {
	case "robust":
		profile, target = burst.QPSK, 360
	case "balanced":
		profile, target = burst.QAM16, 512
	case "fast", "":
		profile, target = burst.QAM64, fullSize
	default:
		return picture{}, errors.New("unknown transmit mode")
	}
	limit := profile.Capacity()

	// Scale both dimensions by the same fraction of the 640 × 480 canvas.
	try := func(crf, size int) (picture, error) {
		w := max(1, (width*size+fullSize/2)/fullSize)
		h := max(1, (height*size+fullSize/2)/fullSize)
		setting := "lossless"
		if crf > 0 {
			setting = fmt.Sprintf("CRF %d", crf)
		}
		stream, err := encode(w, h, crf)
		return picture{profile, stream, fmt.Sprintf("%d x %d / %s", w, h, setting)}, err
	}

	// Simple images can fit losslessly at full resolution in any mode.
	best, err := try(0, fullSize)
	if err != nil || len(best.stream) <= limit {
		return best, err
	}

	// Find the largest size that fits, then spend any spare bytes on quality.
	size := target
	best, err = try(maxCRF, size)
	if err != nil {
		return picture{}, err
	}
	if len(best.stream) > limit {
		size = 0
		for upper := target; upper-size > 8; {
			mid := (size + upper) / 2
			p, err := try(maxCRF, mid)
			if err != nil {
				return picture{}, err
			}
			if len(p.stream) <= limit {
				size = mid
				best = p
			} else {
				upper = mid
			}
		}
		if size == 0 {
			return picture{}, fmt.Errorf("cannot fit image in %d bytes", limit)
		}
	}
	for low, high := -1, maxCRF; low+1 < high; {
		mid := (high + low) / 2
		p, err := try(mid, size)
		if err != nil {
			return picture{}, err
		}
		if len(p.stream) <= limit {
			high = mid
			best = p
		} else {
			low = mid
		}
	}
	return best, nil
}

func transmit(call string, p picture) (result, error) {
	x, err := burst.Transmit(burst.Frame{Mode: p.mode, Call: call, Payload: p.stream})
	if err != nil {
		return result{}, err
	}
	info := fmt.Sprintf("%d of %d bytes / %s", len(p.stream), p.mode.Capacity(), p.setting)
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
