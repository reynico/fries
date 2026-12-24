package main

import (
	"errors"
	"image"
	"math"
	"syscall/js"

	"github.com/reynico/fries/burst"
	"github.com/reynico/fries/picture"
)

var modes = map[string]burst.Profile{"robust": burst.QPSK, "balanced": burst.QAM16, "detailed": burst.QAM64}

type reply = map[string]any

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

func run(action, call string, rate int, data js.Value) (reply, error) {
	switch action {
	case "bars":
		img, err := picture.ColorBarsRGBA(call)
		if err != nil {
			return nil, err
		}
		return reply{"pixels": bytesToJS(img.Pix)}, nil
	case "encode":
		// The worker keeps the source bitmap and only passes compressed bytes to Go.
		mode := modes[data.Get("mode").String()]
		var caption picture.Caption
		if c := data.Get("caption"); c.Truthy() {
			caption.Text = c.Get("text").String()
			caption.Box = image.Rect(c.Get("left").Int(), c.Get("top").Int(), c.Get("right").Int(), c.Get("bottom").Int())
		}
		f, err := caption.Fit(data.Get("width").Int(), data.Get("height").Int(), call, mode, func(w, h int, crop image.Rectangle, crf int) ([]byte, error) {
			b := data.Call("encode", w, h, crf, crop.Min.X, crop.Min.Y, crop.Dx(), crop.Dy())
			if b.IsNull() {
				return nil, errors.New("AV1 encoding failed")
			}
			return bytesFromJS(b), nil
		})
		if err != nil {
			return nil, err
		}
		pcm, err := burst.Transmit(f)
		if err != nil {
			return nil, err
		}
		return reply{"wav": bytesToJS(burst.WAV(pcm))}, nil
	case "capture", "scan":
		if action == "scan" && (rate < 8000 || rate > 96000 || data.Length() > rate*4) {
			return nil, errors.New("scan up to one second of microphone audio")
		}
		pcm, err := burst.ReadMicrophone(bytesFromJS(data), rate)
		if err != nil {
			return nil, err
		}
		if action == "capture" {
			return reply{"wav": bytesToJS(burst.WAV(pcm))}, nil
		}
		// Offsets are in browser samples. Zero is valid, null means no marker.
		start, ok := burst.FrameStart(pcm)
		if !ok {
			return reply{"offset": nil}, nil
		}
		return reply{"offset": math.Round(float64(start) * float64(rate) / burst.Rate)}, nil
	case "decode":
		f, err := receive(bytesFromJS(data.Get("bytes")), rate)
		if err != nil {
			return nil, err
		}
		f, caption, err := picture.SplitCaption(f)
		if err != nil {
			return nil, err
		}
		var size image.Point
		img, err := picture.Render(f, func(b []byte) (image.Image, error) {
			img := data.Call("decode", bytesToJS(b))
			if img.IsNull() {
				return nil, errors.New("invalid AV1 image")
			}
			w, h := img.Get("width").Int(), img.Get("height").Int()
			size = image.Pt(w, h)
			return &image.RGBA{Pix: bytesFromJS(img.Get("data")), Stride: w * 4, Rect: image.Rect(0, 0, w, h)}, nil
		})
		if err != nil {
			return nil, err
		}
		if f.Mode == burst.QPSK {
			size = size.Mul(2)
		}
		out := reply{"pixels": bytesToJS(img.Pix), "info": f.Call, "width": size.X, "height": size.Y}
		if caption.Text != "" {
			r := caption.Box
			out["caption"] = reply{"text": caption.Text, "x": r.Min.X, "y": r.Min.Y, "w": r.Dx(), "h": r.Dy()}
		}
		return out, nil
	}
	return nil, errors.New("unknown radio operation")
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
		out, err := run(args[0].String(), args[1].String(), args[2].Int(), args[3])
		if err != nil {
			return map[string]any{"error": err.Error()}
		}
		return out
	}))
	select {}
}
