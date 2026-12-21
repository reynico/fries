package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"image/png"
	"io"
	"log"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/reynico/fries/burst"
)

//go:embed index.html
var page []byte

//go:embed capture.js
var capture []byte

type result struct {
	data       []byte
	mime, info string
}

func encode(ctx context.Context, r *http.Request, body []byte) (result, error) {
	const mode = burst.QAM64
	p, err := compress(ctx, body, mode.Capacity())
	if err != nil {
		return result{}, err
	}
	x, err := burst.Transmit(burst.Frame{Mode: mode, Call: r.URL.Query().Get("call"), Payload: p.stream})
	if err != nil {
		return result{}, err
	}
	info := fmt.Sprintf("%d of %d bytes / %s", len(p.stream), mode.Capacity(), p.setting)
	return result{burst.WAV(x), "audio/wav", info}, nil
}

// Export the decoder input, including rejected frames.
func captureWAV(_ context.Context, r *http.Request, body []byte) (result, error) {
	rate, _ := strconv.Atoi(r.URL.Query().Get("rate"))
	samples, err := burst.ReadMicrophone(body, rate)
	if err != nil {
		return result{}, err
	}
	return result{burst.WAV(samples), "audio/wav", "Receiver input"}, nil
}

// Report the frame start in browser samples relative to this window.
// An empty response means the training sequence has not arrived yet.
func scan(_ context.Context, r *http.Request, body []byte) (result, error) {
	rate, _ := strconv.Atoi(r.URL.Query().Get("rate"))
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

func decode(ctx context.Context, r *http.Request, body []byte) (result, error) {
	var pcm []int16
	var err error
	q := r.URL.Query()
	if q.Has("rate") {
		rate, _ := strconv.Atoi(q.Get("rate"))
		pcm, err = burst.ReadMicrophone(body, rate)
	} else {
		pcm, err = burst.ReadWAV(body)
	}
	if err != nil {
		return result{}, err
	}
	f, err := burst.Receive(pcm)
	if err != nil {
		return result{}, err
	}
	png, err := decompress(ctx, f.Payload)
	if err != nil {
		return result{}, err
	}
	return result{png, "image/png", f.Call}, nil
}

func bars(w http.ResponseWriter, r *http.Request) {
	call := r.URL.Query().Get("call")
	if call == "" {
		call = "N0CALL"
	}
	call, err := burst.NormalizeCallsign(call)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	png.Encode(w, testCard(call))
}

func handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(page)
	})
	mux.HandleFunc("GET /capture.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript")
		w.Write(capture)
	})
	mux.HandleFunc("GET /bars.png", bars)
	busy := make(chan struct{}, 1)
	for route, action := range map[string]func(context.Context, *http.Request, []byte) (result, error){
		"POST /encode":  encode,
		"POST /decode":  decode,
		"POST /capture": captureWAV,
		"POST /scan":    scan,
	} {
		mux.HandleFunc(route, func(w http.ResponseWriter, r *http.Request) {
			select {
			case busy <- struct{}{}:
				defer func() { <-busy }()
			default:
				http.Error(w, "modem busy", 429)
				return
			}
			input, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 20<<20))
			if err != nil {
				http.Error(w, "input too large (20 MiB maximum)", 413)
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
			defer cancel()
			res, err := action(ctx, r, input)
			if err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			w.Header().Set("Content-Type", res.mime)
			w.Header().Set("X-Result", res.info)
			w.Header().Set("Cache-Control", "no-store")
			w.Write(res.data)
		})
	}
	return http.NewCrossOriginProtection().Handler(mux)
}

func main() {
	srv := http.Server{Addr: ":8082", Handler: handler(), ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(srv.ListenAndServe())
}
