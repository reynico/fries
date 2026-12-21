package main

import "testing"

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
