// Package burst encodes and decodes five-second FRIES audio frames.
package burst

import (
	"encoding/binary"
	"errors"
	"hash/crc32"
	"strings"

	"github.com/reynico/fries/burst/internal/fec"
)

// Profile identifies the on-air format. The QAM headers carry these values.
type Profile int

const (
	QAM16  Profile = 2
	QAM64  Profile = 3
	QPSK   Profile = 4
	header         = 32
)

var profiles = [...]Profile{QPSK, QAM16, QAM64}

var formats = [...]struct {
	markerSeed  sequence
	bitsPerAxis int
	codewords   int
	capacity    int
}{
	QPSK:  {94, 1, 4, 4 * TileCapacity},
	QAM16: {92, 2, 2, 2*fec.Bytes - header},
	QAM64: {93, 3, 3, 3*fec.Bytes - header},
}

func (p Profile) Capacity() int {
	if p < 0 || int(p) >= len(formats) {
		return 0
	}
	return formats[p].capacity
}

type Frame struct {
	Mode    Profile
	Call    string
	Payload []byte
	Tiles   [4][]byte // QPSK, in reading order. Missing tiles are nil.
}

var errInvalid = errors.New("frame check failed")

func validCallsign(call string) bool {
	if len(call) == 0 || len(call) > 12 {
		return false
	}
	for i := range len(call) {
		// Index zero is the space reserved for padding.
		if strings.IndexByte(alphabet, call[i]) <= 0 {
			return false
		}
	}
	return true
}

// NormalizeCallsign returns the uppercase station ID used in the frame header.
func NormalizeCallsign(call string) (string, error) {
	call = strings.ToUpper(strings.TrimSpace(call))
	if !validCallsign(call) {
		return "", errors.New("enter a callsign of 1–12 letters, digits or slashes")
	}
	return call, nil
}

func (f Frame) encode() ([]byte, error) {
	call, err := NormalizeCallsign(f.Call)
	if err != nil {
		return nil, err
	}
	if f.Mode == QPSK {
		return f.encodeTiles(call)
	}
	for _, tile := range f.Tiles {
		if len(tile) != 0 {
			return nil, errors.New("tiles require QPSK")
		}
	}
	if len(f.Payload) == 0 || len(f.Payload) > f.Mode.Capacity() {
		return nil, errors.New("invalid profile or payload size")
	}
	data := make([]byte, header+f.Mode.Capacity())
	copy(data, "B5")
	data[2] = byte(f.Mode)
	binary.BigEndian.PutUint16(data[4:], uint16(len(f.Payload)))
	copy(data[6:18], call)
	copy(data[header:], f.Payload)
	binary.BigEndian.PutUint32(data[28:], crc32.ChecksumIEEE(data))
	bits := make([]byte, 0, len(bitOrder[f.Mode]))
	for len(data) > 0 {
		bits = append(bits, fec.Encode(data[:fec.Bytes])...)
		data = data[fec.Bytes:]
	}
	return bits, nil
}

func (partial *Frame) parse(mode Profile, metrics []float64) (Frame, error) {
	if mode == QPSK {
		return partial.parseTiles(metrics)
	}
	data := make([]byte, 0, header+mode.Capacity())
	for len(metrics) > 0 {
		block, ok := fec.Decode(metrics[:fec.Bits])
		if !ok {
			return Frame{}, errInvalid
		}
		data = append(data, block...)
		metrics = metrics[fec.Bits:]
	}
	length := int(binary.BigEndian.Uint16(data[4:]))
	call := strings.TrimRight(string(data[6:18]), "\x00")
	checksum := binary.BigEndian.Uint32(data[28:])
	clear(data[28:32])
	if string(data[:2]) != "B5" || Profile(data[2]) != mode || !validCallsign(call) || length < 1 || length > mode.Capacity() || crc32.ChecksumIEEE(data) != checksum {
		return Frame{}, errInvalid
	}
	return Frame{Mode: mode, Call: call, Payload: data[header : header+length]}, nil
}

// Deterministic whitening and permutation.
type sequence uint32

func (s *sequence) next() int {
	*s ^= *s << 13
	*s ^= *s >> 17
	*s ^= *s << 5
	return int(*s >> 1)
}

func interleaver(n int) []uint16 {
	order := make([]uint16, n)
	s := sequence(0xc025)
	for i := range order {
		j := s.next() % (i + 1)
		order[i] = order[j]
		order[j] = uint16(i)
	}
	return order
}
