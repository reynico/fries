// Package fec implements the rate 2/3 short frame from ETSI EN 302 307 V1.3.1.
package fec

const (
	Bytes     = 1329
	dataBits  = Bytes * 8
	outerBits = 10800
	t         = 12
	order     = 1<<14 - 1
)

// GF(2^14), primitive polynomial x^14+x^5+x^3+x+1 (table 6b).
var powers [2 * order]int
var logs [order + 1]int
var generator [outerBits - dataBits + 1]byte

func init() {
	v := 1
	for i := range order {
		powers[i], powers[i+order], logs[v] = v, v, i
		v <<= 1
		if v > order {
			v ^= 0x402b
		}
	}
	// Multiply the factors for the first 24 roots and their conjugates.
	var seen [order]bool
	poly := []int{1}
	for i := 1; i <= 2*t; i++ {
		for j := i; !seen[j]; j = 2 * j % order {
			seen[j] = true
			poly = append(poly, 0)
			for k := len(poly) - 1; k > 0; k-- {
				poly[k] ^= mul(poly[k-1], powers[j])
			}
		}
	}
	if len(poly) != len(generator) {
		panic("wrong BCH degree")
	}
	for i, c := range poly {
		if c > 1 {
			panic("nonbinary generator")
		}
		generator[i] = byte(c)
	}
}

func mul(a, b int) int {
	if a == 0 || b == 0 {
		return 0
	}
	return powers[logs[a]+logs[b]]
}

// Systematic shortened BCH, most significant bit first.
func protect(data []byte) []byte {
	bits := make([]byte, outerBits)
	unpack := func() {
		for i := range dataBits {
			bits[i] = data[i/8] >> (7 - i%8) & 1
		}
	}
	unpack()
	for i := range dataBits {
		if bits[i] != 0 {
			for j, b := range generator {
				bits[i+j] ^= b
			}
		}
	}
	unpack()
	return bits
}

func syndromes(bits []byte) (s [2 * t]int) {
	for i := range s {
		if i%2 == 1 {
			s[i] = mul(s[i/2], s[i/2])
			continue
		}
		for _, b := range bits {
			s[i] = mul(s[i], powers[i+1]) ^ int(b)
		}
	}
	return s
}

func correct(bits []byte) bool {
	s := syndromes(bits)
	if s == [2 * t]int{} {
		return true
	}
	// Berlekamp-Massey over the syndrome sequence.
	c, b := [2*t + 1]int{1}, [2*t + 1]int{1}
	degree, shift, prior := 0, 1, 1
	for n, d := range s {
		for i := 1; i <= degree; i++ {
			d ^= mul(c[i], s[n-i])
		}
		if d == 0 {
			shift++
			continue
		}
		old := c
		factor := powers[logs[d]+order-logs[prior]]
		for i := shift; i < len(c); i++ {
			c[i] ^= mul(factor, b[i-shift])
		}
		if 2*degree <= n {
			degree, b, prior, shift = n+1-degree, old, d, 1
		} else {
			shift++
		}
	}
	if degree > t {
		return false
	}
	// Chien search only over transmitted positions.
	found := 0
	for i := range bits {
		x := powers[order-i]
		y := c[degree]
		for j := degree - 1; j >= 0; j-- {
			y = mul(x, y) ^ c[j]
		}
		if y == 0 {
			bits[len(bits)-1-i] ^= 1
			found++
		}
	}
	return found == degree && syndromes(bits) == [2 * t]int{}
}
