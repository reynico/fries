package picture

import (
	"bytes"
	"image/png"
	"testing"
)

func TestCallsign(t *testing.T) {
	for _, ch := range "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789/" {
		if glyphs[string(ch)] == [7]byte{} {
			t.Errorf("missing glyph %c", ch)
		}
	}
	if glyphs["0"] == glyphs["O"] {
		t.Fatal("ambiguous zero")
	}
	for _, call := range []string{"N0CALL", "N0CALL/P", "ABCDEFGHIJKL"} {
		m := testCard(call)
		left, right := 640, 0
		for y := 272; y < 416; y++ {
			for x := 0; x < 640; x++ {
				if m.RGBAAt(x, y) == gray(255) {
					left = min(left, x)
					right = max(right, x)
				}
			}
		}
		if left >= right || left < 16 || left != 639-right {
			t.Errorf("%s spans columns %d to %d", call, left, right)
		}
	}
}

func TestBars(t *testing.T) {
	for _, tc := range []struct{ input, call string }{{"", "N0CALL"}, {"n0call/p", "N0CALL/P"}, {"ABC123DEF456", "ABC123DEF456"}} {
		out, err := ColorBars(tc.input)
		if err != nil {
			t.Fatal(err)
		}
		var want bytes.Buffer
		if err := png.Encode(&want, testCard(tc.call)); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(out, want.Bytes()) {
			t.Error(tc.input)
		}
	}
	for _, invalid := range []string{"NO!", "0123456789012"} {
		if _, err := ColorBars(invalid); err == nil {
			t.Errorf("accepted %q", invalid)
		}
	}
}
