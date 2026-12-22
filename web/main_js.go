package main

import (
	"errors"
	"image"
	"math"
	"syscall/js"

	"github.com/reynico/fries/burst"
	"github.com/reynico/fries/picture"
)

var modes = map[string]burst.Profile{"robust": burst.QPSK, "balanced": burst.QAM16, "fast": burst.QAM64}

type result struct {
	data       []byte
	pixels     *image.RGBA
	mime, info string
}

func bytesFromJS(v js.Value) []byte {
	b := make([]byte, v.Length())
	js.CopyBytesToGo(b, v)
	return b
}

func bytesToJS(b []byte) js.Value {
	data := js.Global().Get("Uint8Array").New(len(b))
	js.CopyBytesToJS(data, b)
	return data
}

func run(action, call string, rate int, data js.Value) (result, error) {
	switch action {
	case "bars":
		img, err := picture.ColorBarsRGBA(call)
		return result{pixels: img}, err
	case "encode":
		// The worker keeps the source bitmap and only passes compressed bytes to Go.
		mode := modes[data.Get("mode").String()]
		f, err := picture.Fit(data.Get("width").Int(), data.Get("height").Int(), call, mode, func(w, h int, crop image.Rectangle, crf int) ([]byte, error) {
			b := data.Call("encode", w, h, crf, crop.Min.X, crop.Min.Y, crop.Dx(), crop.Dy())
			if b.IsNull() {
				return nil, errors.New("AV1 encoding failed")
			}
			return bytesFromJS(b), nil
		})
		if err != nil {
			return result{}, err
		}
		pcm, err := burst.Transmit(f)
		if err != nil {
			return result{}, err
		}
		return result{data: burst.WAV(pcm), mime: "audio/wav"}, nil
	case "capture":
		pcm, err := burst.ReadMicrophone(bytesFromJS(data), rate)
		if err != nil {
			return result{}, err
		}
		return result{data: burst.WAV(pcm), mime: "audio/wav"}, nil
	case "decode":
		f, err := receive(bytesFromJS(data.Get("bytes")), rate)
		if err != nil || f.Mode != burst.QPSK {
			return result{data: f.Payload, info: f.Call}, err
		}
		img, err := picture.RenderTilesRGBA(f.Tiles, func(b []byte) (image.Image, error) {
			img := data.Call("decode", bytesToJS(b))
			if img.IsNull() {
				return nil, errors.New("invalid AV1 tile")
			}
			w, h := img.Get("width").Int(), img.Get("height").Int()
			return &image.RGBA{Pix: bytesFromJS(img.Get("data")), Stride: w * 4, Rect: image.Rect(0, 0, w, h)}, nil
		})
		return result{pixels: img, info: f.Call}, err
	}
	return result{}, errors.New("unknown radio operation")
}

// Report the frame start in browser samples relative to this window.
// Null means no marker. Zero is a valid offset.
func scan(body []byte, rate int) map[string]any {
	if rate < 8000 || rate > 96000 || len(body) > rate*4 {
		return map[string]any{"error": "scan up to one second of microphone audio"}
	}
	pcm, err := burst.ReadMicrophone(body, rate)
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	start, ok := burst.FrameStart(pcm)
	if !ok {
		return map[string]any{"offset": nil}
	}
	return map[string]any{"offset": math.Round(float64(start) * float64(rate) / burst.Rate)}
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

func main() {
	js.Global().Set("fries", js.FuncOf(func(_ js.Value, args []js.Value) any {
		action, rate := args[0].String(), args[2].Int()
		if action == "scan" {
			return scan(bytesFromJS(args[3]), rate)
		}
		out, err := run(action, args[1].String(), rate, args[3])
		if err != nil {
			return map[string]any{"error": err.Error()}
		}
		if out.pixels != nil {
			return map[string]any{"pixels": bytesToJS(out.pixels.Pix), "info": out.info}
		}
		data := bytesToJS(out.data)
		return map[string]any{"data": data, "mime": out.mime, "info": out.info}
	}))
	select {}
}
