package main

import (
	"bytes"
	"image/png"
	"net/http/httptest"
	"testing"
)

func TestBars(t *testing.T) {
	srv := handler()
	for _, tc := range []struct{ path, call string }{
		{"/bars.png", "N0CALL"},
		{"/bars.png?call=n0call%2Fp", "N0CALL/P"},
		{"/bars.png?call=ABC123DEF456", "ABC123DEF456"},
	} {
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, httptest.NewRequest("GET", tc.path, nil))
		var want bytes.Buffer
		if err := png.Encode(&want, testCard(tc.call)); err != nil {
			t.Fatal(err)
		}
		if w.Code != 200 || w.Header().Get("Content-Type") != "image/png" || !bytes.Equal(w.Body.Bytes(), want.Bytes()) {
			t.Errorf("wrong card for %s", tc.path)
		}
	}
	for _, invalid := range []string{"NO!", "0123456789012"} {
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, httptest.NewRequest("GET", "/bars.png?call="+invalid, nil))
		if w.Code != 400 {
			t.Errorf("accepted %q", invalid)
		}
	}
}
