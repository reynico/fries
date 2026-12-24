package picture

import (
	"image"
	"strings"
	"testing"

	"github.com/reynico/fries/burst"
)

func TestCaptionBudget(t *testing.T) {
	c := Caption{"CQ España", image.Rect(17, 389, 640, 480)}
	for _, mode := range []burst.Profile{burst.QPSK, burst.QAM16, burst.QAM64} {
		limit := mode.Capacity()
		f, err := c.Fit(640, 480, "TEST", mode, func(_, _, crf int) ([]byte, error) {
			return make([]byte, limit-crf), nil
		})
		if err != nil {
			t.Fatal(err)
		}
		bare, got, err := SplitCaption(f)
		if err != nil || got != c {
			t.Fatal(mode, got, err)
		}
		if data := bare.Payload; len(data) != limit-6-len(c.Text) || data[0] != 0 {
			t.Fatal(mode, len(data))
		}
	}
}

func TestInvalidCaption(t *testing.T) {
	for _, s := range []string{"\xff", "CQ\nCQ", strings.Repeat("x", 128)} {
		if _, err := (Caption{s, image.Rect(0, 0, 20, 20)}).prefix(); err == nil {
			t.Fatal(s)
		}
	}
	c := Caption{"CQ", image.Rect(0, 0, 100, 30)}
	b, _ := c.prefix()
	for _, invalid := range [][]byte{b[:1], b, {0x81, 0, 0, 0, 0, 0, 'x', 0}, {0x81, 0, 0, 15, 255, 255, 'x', 0}} {
		if _, _, err := SplitCaption(burst.Frame{Payload: invalid}); err == nil {
			t.Fatal(invalid)
		}
	}
}
