package main

import (
	"image/png"
	"log"
	"net/http"
	"time"

	"github.com/reynico/fries/burst"
)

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
	mux.HandleFunc("GET /bars.png", bars)
	return http.NewCrossOriginProtection().Handler(mux)
}

func main() {
	srv := http.Server{Addr: ":8082", Handler: handler(), ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(srv.ListenAndServe())
}
