package fec

import "math"

const (
	Bits      = 16200
	TileBits  = Bits / 4
	TileBytes = TileBits * 2 / 3 / 8 // Four unused data bits.
)

// Parity accumulator addresses, ETSI EN 302 307, table C.6.
// Each row describes the first bit in a group of 360.
var addresses = [][]int{
	{0, 2084, 1613, 1548, 1286, 1460, 3196, 4297, 2481, 3369, 3451, 4620, 2622},
	{1, 122, 1516, 3448, 2880, 1407, 1847, 3799, 3529, 373, 971, 4358, 3108},
	{2, 259, 3399, 929, 2650, 864, 3996, 3833, 107, 5287, 164, 3125, 2350},
	{3, 342, 3529},
	{4, 4198, 2147},
	{5, 1880, 4836},
	{6, 3864, 4910},
	{7, 243, 1542},
	{8, 3011, 1436},
	{9, 2167, 2512},
	{10, 4606, 1003},
	{11, 2835, 705},
	{12, 3426, 2365},
	{13, 3848, 2474},
	{14, 1360, 1743},
	{0, 163, 2536},
	{1, 2583, 1180},
	{2, 1542, 509},
	{3, 4418, 1005},
	{4, 5212, 5117},
	{5, 2155, 2922},
	{6, 347, 2696},
	{7, 226, 4296},
	{8, 1560, 487},
	{9, 3926, 1640},
	{10, 149, 2928},
	{11, 2364, 563},
	{12, 635, 688},
	{13, 231, 1684},
	{14, 1129, 3894},
}

type ldpc struct {
	checks [][]int
	edges  int
}

var full = newLDPC(360)

// FRIES tiles use a smaller lifting factor and a CRC in place of BCH.
var tile = newLDPC(90)

func newLDPC(group int) ldpc {
	checks := make([][]int, 15*group)
	data := len(addresses) * group
	for r, row := range addresses {
		for j := range group {
			for _, a := range row {
				k := (a + 15*j) % len(checks)
				checks[k] = append(checks[k], r*group+j)
			}
		}
	}
	edges := 0
	for k := range checks {
		if k > 0 {
			checks[k] = append(checks[k], data+k-1)
		}
		checks[k] = append(checks[k], data+k)
		edges += len(checks[k])
	}
	return ldpc{checks, edges}
}

func EncodeTile(data []byte) []byte {
	if len(data) != TileBytes {
		panic("wrong tile length")
	}
	word := make([]byte, TileBits)
	for i := range len(data) * 8 {
		word[i] = data[i/8] >> (7 - i%8) & 1
	}
	tile.encode(word)
	return word
}

func Encode(data []byte) []byte {
	if len(data) != Bytes {
		panic("wrong short frame length")
	}
	word := make([]byte, Bits)
	copy(word, protect(data))
	full.encode(word)
	return word
}

func (c ldpc) encode(word []byte) {
	for _, row := range c.checks {
		parity := row[len(row)-1]
		for _, k := range row[:len(row)-1] {
			word[parity] ^= word[k]
		}
	}
}

func (c ldpc) satisfied(soft []float64) bool {
	for _, row := range c.checks {
		odd := false
		for _, k := range row {
			if soft[k] < 0 {
				odd = !odd
			}
		}
		if odd {
			return false
		}
	}
	return true
}

// DecodeTile returns hard decisions. The caller checks the tile CRC.
func DecodeTile(soft []float64) []byte {
	if len(soft) != TileBits {
		panic("wrong tile length")
	}
	tile.decode(soft)
	data := make([]byte, TileBytes)
	for i, v := range soft[:TileBytes*8] {
		if v < 0 {
			data[i/8] |= 1 << (7 - i%8)
		}
	}
	return data
}

// Layered normalized min-sum updates scores in place. Positive favors zero.
func (c ldpc) decode(soft []float64) {
	var messages []float64
	for iter := 0; iter < 30 && !c.satisfied(soft); iter++ {
		if iter == 0 {
			messages = make([]float64, c.edges)
		}
		offset := 0
		for _, row := range c.checks {
			first, second := math.Inf(1), math.Inf(1)
			sign := 0.8
			for j, k := range row {
				soft[k] -= messages[offset+j]
				if soft[k] < 0 {
					sign = -sign
				}
				v := math.Abs(soft[k])
				if v < first {
					first, second = v, first
				} else if v < second {
					second = v
				}
			}
			for j, k := range row {
				m := first
				if math.Abs(soft[k]) == first {
					m = second
				}
				if soft[k] < 0 {
					m = -m
				}
				messages[offset+j] = sign * m
				soft[k] += sign * m
			}
			offset += len(row)
		}
	}
}

func Decode(soft []float64) ([]byte, bool) {
	if len(soft) != Bits {
		return nil, false
	}
	full.decode(soft)
	bits := make([]byte, outerBits)
	for i := range bits {
		if soft[i] < 0 {
			bits[i] = 1
		}
	}
	if !correct(bits) {
		return nil, false
	}
	data := make([]byte, Bytes)
	for i, b := range bits[:dataBits] {
		data[i/8] |= b << (7 - i%8)
	}
	return data, true
}
