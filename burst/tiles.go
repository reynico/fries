package burst

import (
	"encoding/binary"
	"errors"
	"hash/crc32"
	"strings"

	"github.com/reynico/fries/burst/internal/fec"
)

const (
	tileHeader   = 9
	tileEnd      = fec.TileBytes - 4
	TileCapacity = tileEnd - tileHeader
	alphabet     = " ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789/"
)

// Twelve base-38 digits fit in 63 bits. The remaining nine header bits
// carry the stream length. Zero is reserved for leading padding.
func packCall(call string) uint64 {
	var n uint64
	for i := range len(call) {
		n = n*38 + uint64(strings.IndexByte(alphabet, call[i]))
	}
	return n
}

func unpackCall(n uint64) string {
	var call [12]byte
	i := len(call)
	for n != 0 {
		if i == 0 || n%38 == 0 {
			return ""
		}
		i--
		call[i] = alphabet[n%38]
		n /= 38
	}
	return string(call[i:])
}

func (f Frame) encodeTiles(call string) ([]byte, error) {
	if len(f.Payload) != 0 {
		return nil, errors.New("QPSK requires separate streams")
	}
	bits := make([]byte, 0, fec.Bits)
	id := packCall(call)
	for i, stream := range f.Tiles {
		if len(stream) == 0 || len(stream) > TileCapacity {
			return nil, errors.New("invalid tile size")
		}
		d := make([]byte, fec.TileBytes)
		binary.BigEndian.PutUint64(d, id<<1|uint64(len(stream)>>8))
		d[8] = byte(len(stream))
		copy(d[tileHeader:], stream)
		// Seed the CRC with the slot so a tile cannot move to another quadrant.
		binary.BigEndian.PutUint32(d[tileEnd:], crc32.Update(uint32(i), crc32.IEEETable, d[:tileEnd]))
		bits = append(bits, fec.EncodeTile(d)...)
	}
	return bits, nil
}

// Keep verified tiles across equalizer passes over this recording only.
func (partial *Frame) parseTiles(metrics []float64) (Frame, error) {
	complete := true
	for i := range partial.Tiles {
		d := fec.DecodeTile(metrics[i*fec.TileBits : (i+1)*fec.TileBits])
		if partial.Tiles[i] != nil {
			continue
		}
		call := unpackCall(binary.BigEndian.Uint64(d) >> 1)
		n := int(d[7]&1)<<8 | int(d[8])
		if call == "" || partial.Call != "" && partial.Call != call || n == 0 || n > TileCapacity ||
			binary.BigEndian.Uint32(d[tileEnd:]) != crc32.Update(uint32(i), crc32.IEEETable, d[:tileEnd]) {
			complete = false
			continue
		}
		partial.Mode, partial.Call = QPSK, call
		partial.Tiles[i] = d[tileHeader : tileHeader+n]
	}
	if !complete {
		return Frame{}, errInvalid
	}
	return *partial, nil
}

// On the fallback pass, use likely zero padding as extra LDPC evidence.
// Exclude each tile's header, CRC and parity bits.
func useTilePadding(metrics []float64) {
	for len(metrics) > 0 {
		payload := metrics[tileHeader*8 : tileEnd*8]
		for i := paddingStart(payload); i < len(payload); i++ {
			payload[i] = 100
		}
		metrics = metrics[fec.TileBits:]
	}
}
