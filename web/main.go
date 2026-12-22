//go:build !js

package main

import (
	"context"
	_ "embed"
	"io"
	"log"
	"net/http"
	"strconv"
	"time"
)

//go:embed index.html
var page []byte

//go:embed capture.js
var capture []byte

//go:embed language.js
var language []byte

//go:embed native.js
var native []byte

func process(ctx context.Context, r *http.Request, body []byte) (result, error) {
	q := r.URL.Query()
	rate, _ := strconv.Atoi(q.Get("rate"))
	if q.Has("rate") && rate == 0 {
		rate = -1
	}
	switch r.URL.Path {
	case "/encode":
		p, err := compress(ctx, body, q.Get("mode"))
		if err != nil {
			return result{}, err
		}
		return transmit(q.Get("call"), p)
	case "/capture":
		return captureWAV(body, rate)
	case "/scan":
		return scan(body, rate)
	default:
		f, err := receive(body, rate)
		if err != nil {
			return result{}, err
		}
		png, err := decompress(ctx, f)
		return result{png, "image/png", f.Call}, err
	}
}

func handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(page)
	})
	mux.HandleFunc("GET /radio.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript")
		w.Write(native)
	})
	mux.HandleFunc("GET /language.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript")
		w.Write(language)
	})
	mux.HandleFunc("GET /capture.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript")
		w.Write(capture)
	})
	mux.HandleFunc("GET /bars.png", func(w http.ResponseWriter, r *http.Request) {
		out, err := bars(r.URL.Query().Get("call"))
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		w.Header().Set("Content-Type", out.mime)
		w.Write(out.data)
	})
	busy := make(chan struct{}, 1)
	for _, route := range []string{"POST /encode", "POST /decode", "POST /capture", "POST /scan"} {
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
			res, err := process(ctx, r, input)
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
