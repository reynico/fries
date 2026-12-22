package fec

import (
	"bytes"
	"math/rand"
	"testing"
)

func TestBCH(t *testing.T) {
	src := make([]byte, Bytes)
	rand.New(rand.NewSource(17)).Read(src)
	want := protect(src)
	if syndromes(want) != [24]int{} {
		t.Fatal("nonzero remainder")
	}
	bits := bytes.Clone(want)
	for i := range 12 {
		bits[i*(outerBits-1)/11] ^= 1
	}
	if !correct(bits) || !bytes.Equal(bits, want) {
		t.Fatal("failed to repair twelve flipped bits")
	}
}

func TestShortFrame(t *testing.T) {
	rng := rand.New(rand.NewSource(23))
	data := make([]byte, Bytes)
	rng.Read(data)
	scores := make([]float64, Bits)
	for i, b := range Encode(data) {
		scores[i] = 1 - 2*float64(b)
	}
	if !full.satisfied(scores) {
		t.Fatal("parity checks failed")
	}
	for i := range scores {
		scores[i] += 0.53 * rng.NormFloat64()
	}
	out, ok := Decode(scores)
	if !ok || !bytes.Equal(data, out) {
		t.Fatal("failed to correct noisy codeword")
	}
}

func TestTile(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	data := make([]byte, TileBytes)
	rng.Read(data)
	scores := make([]float64, TileBits)
	for i, b := range EncodeTile(data) {
		scores[i] = 1 - 2*float64(b)
	}
	if !tile.satisfied(scores) {
		t.Fatal("tile parity checks failed")
	}
	for i := range scores {
		scores[i] += 0.45 * rng.NormFloat64()
	}
	if !bytes.Equal(data, DecodeTile(scores)) {
		t.Fatal("failed to correct noisy tile")
	}
}
