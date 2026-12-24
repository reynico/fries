package picture

import (
	"encoding/binary"
	"errors"
	"image"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/reynico/fries/burst"
)

// Caption bounds are in the final 640 × 480 image, including any margins.
type Caption struct {
	Text string
	Box  image.Rectangle
}

var errCaption = errors.New("invalid caption")

func (c Caption) valid() bool {
	return len(c.Text) > 0 && len(c.Text) <= 127 && utf8.ValidString(c.Text) &&
		strings.IndexFunc(c.Text, unicode.IsControl) < 0 &&
		!c.Box.Empty() && c.Box.In(image.Rect(0, 0, 640, 480))
}

// AV1 forbids a set high bit in the first OBU byte. Use it to flag a
// caption and the low seven bits for its UTF-8 length. Each coordinate
// needs at most ten bits, so the four edges fit in five bytes.
func (c Caption) prefix() ([]byte, error) {
	if c.Text == "" {
		return nil, nil
	}
	if !c.valid() {
		return nil, errCaption
	}
	var b [8]byte
	r := c.Box
	binary.BigEndian.PutUint64(b[:], uint64(r.Min.X)<<30|uint64(r.Min.Y)<<20|uint64(r.Max.X)<<10|uint64(r.Max.Y))
	b[2] = 0x80 | byte(len(c.Text))
	return append(b[2:], c.Text...), nil
}

// SplitCaption returns the frame with the bare AV1 stream.
func SplitCaption(f burst.Frame) (burst.Frame, Caption, error) {
	b := f.Payload
	if len(b) == 0 || b[0]&0x80 == 0 {
		return f, Caption{}, nil
	}
	end := 6 + int(b[0]&127)
	if end >= len(b) || b[end]&0x80 != 0 {
		return f, Caption{}, errCaption
	}
	word := uint64(b[1])<<32 | uint64(binary.BigEndian.Uint32(b[2:6]))
	edge := func(shift uint) int { return int(word >> shift & 1023) }
	c := Caption{string(b[6:end]), image.Rectangle{Min: image.Pt(edge(30), edge(20)), Max: image.Pt(edge(10), edge(0))}}
	if !c.valid() {
		return f, Caption{}, errCaption
	}
	f.Payload = b[end:]
	return f, c, nil
}
