package main

import (
	"errors"
	"syscall/js"

	"github.com/reynico/fries/burst"
)

func bytesFromJS(v js.Value) []byte {
	b := make([]byte, v.Length())
	js.CopyBytesToGo(b, v)
	return b
}

func run(action, call string, rate int, data js.Value) (result, error) {
	switch action {
	case "bars":
		return bars(call)
	case "encode":
		// The worker keeps the source bitmap and only passes compressed bytes to Go.
		p, err := fit(data.Get("width").Int(), data.Get("height").Int(), burst.QAM64.Capacity(), func(w, h, crf int) ([]byte, error) {
			b := data.Call("encode", w, h, crf)
			if b.IsNull() {
				return nil, errors.New("AV1 encoding failed")
			}
			return bytesFromJS(b), nil
		})
		if err != nil {
			return result{}, err
		}
		return transmit(call, p)
	case "scan":
		return scan(bytesFromJS(data), rate)
	case "capture":
		return captureWAV(bytesFromJS(data), rate)
	case "decode":
		f, err := receive(bytesFromJS(data), rate)
		return result{data: f.Payload, info: f.Call}, err
	}
	return result{}, errors.New("unknown radio operation")
}

func main() {
	js.Global().Set("fries", js.FuncOf(func(_ js.Value, args []js.Value) any {
		out, err := run(args[0].String(), args[1].String(), args[2].Int(), args[3])
		if err != nil {
			return map[string]any{"error": err.Error()}
		}
		data := js.Global().Get("Uint8Array").New(len(out.data))
		js.CopyBytesToJS(data, out.data)
		return map[string]any{"data": data, "mime": out.mime, "info": out.info}
	}))
	select {}
}
