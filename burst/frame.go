// Package burst encodes and decodes five-second FRIES audio frames.
package burst

import (
	"encoding/binary"
	"errors"
	"hash/crc32"
	"regexp"
	"strings"

	"github.com/reynico/fries/burst/internal/fec"
)

type Profile int

const (
	QPSK Profile = 1 + iota
	QAM16
	QAM64
	header = 32
)

func (p Profile) Capacity() int {
	if p < QPSK || p > QAM64 {
		return 0
	}
	return int(p)*fec.Bytes - header
}

type Frame struct {
	Mode    Profile
	Call    string
	Payload []byte
}

var station = regexp.MustCompile("^[A-Z0-9/]{1,12}$")
var invalid = errors.New("Frame check failed")

// NormalizeCallsign returns the uppercase station ID used in the frame header.
func NormalizeCallsign(call string) (string, error) {
	call = strings.ToUpper(strings.TrimSpace(call))
	if !station.MatchString(call) {
		return "", errors.New("enter a callsign of 1–12 letters, digits or slashes")
	}
	return call, nil
}

func (f Frame) encode() ([]byte, error) {
	call, err := NormalizeCallsign(f.Call)
	if err != nil {
		return nil, err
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
	bits := make([]byte, 0, int(f.Mode)*fec.Bits)
	for len(data) > 0 {
		bits = append(bits, fec.Encode(data[:fec.Bytes])...)
		data = data[fec.Bytes:]
	}
	return bits, nil
}

func parse(mode Profile, metrics []float64) (Frame, error) {
	data := make([]byte, 0, int(mode)*fec.Bytes)
	for len(metrics) > 0 {
		block, ok := fec.Decode(metrics[:fec.Bits])
		if !ok {
			return Frame{}, invalid
		}
		data = append(data, block...)
		metrics = metrics[fec.Bits:]
	}
	length := int(binary.BigEndian.Uint16(data[4:]))
	call := strings.TrimRight(string(data[6:18]), "\x00")
	checksum := binary.BigEndian.Uint32(data[28:])
	clear(data[28:32])
	if string(data[:2]) != "B5" || Profile(data[2]) != mode || !station.MatchString(call) || length < 1 || length > mode.Capacity() || crc32.ChecksumIEEE(data) != checksum {
		return Frame{}, invalid
	}
	return Frame{mode, call, data[header : header+length]}, nil
}

// Deterministic whitening and permutation across all codewords.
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
