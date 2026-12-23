# Padding and error correction

Forward error correction (FEC) lets the receiver repair errors without a retransmission. The transmitter computes extra bits, called parity bits, from the data. The receiver uses the relationships between the data and parity bits to find and correct errors.

## Padding

Suppose you send a 1,000-byte AV1 image in Detailed mode. The [frame encoder](../burst/frame.go) records the image length in the header and fills the unused 2,955 bytes with zeros.

| Block | Header | Image | Zero padding | Total |
| --- | ---: | ---: | ---: | ---: |
| 1 | 32 bytes | 1,000 bytes | 297 bytes | 1,329 bytes |
| 2 | — | — | 1,329 bytes | 1,329 bytes |
| 3 | — | — | 1,329 bytes | 1,329 bytes |

The length field tells the receiver where the image ends, even if its last byte is zero. Padding keeps the block sizes and transmission time fixed.

## Inside a coded block

Balanced and Detailed apply BCH first, then LDPC. The LDPC code protects both the data and the BCH parity bits.

| Stage | Bits added | Block size |
| --- | ---: | ---: |
| Input (1,329 bytes) | — | 10,632 bits |
| BCH | 168 | 10,800 bits |
| LDPC | 5,400 | 16,200 bits |

The LDPC code rate is 10,800 / 16,200 = 2/3. Including BCH, the overall code rate for Balanced and Detailed is 10,632 / 16,200 ≈ 0.656.

The receiver decodes LDPC first, then passes the first 10,800 bits to BCH.

## LDPC

A low-density parity-check (LDPC) code uses many overlapping checks. Each check covers a small fraction of the block and requires an even number of ones.

Consider a three-bit check. The receiver reads `0 0 1`. Flipping any one bit would satisfy the check, so the decoder uses the [scores from the demodulator](README.md#recovering-the-picture) to decide which bit to change. Positive favors zero, negative favors one, and the magnitude gives the confidence.

| Bit | Score | Tentative value |
| --- | ---: | ---: |
| First | +6.0 | 0 |
| Second | +0.4 | 0 |
| Third | −5.0 | 1 |

If the first and third readings are correct, the second bit must be one. The [FRIES decoder](../burst/internal/fec/ldpc.go) takes the weaker of those two confidence values and multiplies it by 0.8. The second score becomes `+0.4 − 0.8 × 5 = −3.6`. The new reading is `0 1 1`.

Each check updates the scores used by other checks. FRIES stops when all checks pass or after 30 iterations.

## BCH

The Bose–Chaudhuri–Hocquenghem (BCH) code corrects up to 12 remaining bit errors in each 10,800-bit block after LDPC decoding.

The [BCH encoder](../burst/internal/fec/bch.go) treats the input bits as coefficients of a polynomial. It appends 168 zeros, divides by a fixed generator polynomial using XOR for subtraction, then replaces the zeros with the remainder. The resulting block divides evenly by the generator.

The receiver evaluates the block at 24 known roots of the generator. The results, called syndromes, are all zero for a valid block. Otherwise, the decoder uses them to construct a polynomial whose roots identify the damaged bit positions. It flips those bits and checks the syndromes again.

With more than 12 errors, correction can fail or produce the wrong block. FRIES checks the reassembled header, image and padding against a CRC-32 checksum. A mismatch causes the receiver to discard the picture.

## Why padding can help reception

In the example above, the second and third blocks contain only zeros. Their parity bits are also zero. Interleaving distributes these zeros across the frame. The receiver knows the whitening sequence, so it can predict which zeros the transmitter flipped.

If decoding fails in Detailed mode, the [receiver](../burst/padding.go) can retry the same recording assuming the header and image fit in the first block. That limits the image to 1,329 − 32 = 1,297 bytes.

Each predictable bit rules out half the constellation points. When all three bits on one axis are known, that coordinate serves as an extra reference for tracking changes in the audio path. The receiver accepts the result only if the decoded length fits the assumption and the checksum matches.

## Robust mode

Each [quadrant](../burst/tiles.go) has a separate 4,050-bit LDPC block. Its 337 bytes occupy 2,696 bits. Four fixed zero bits bring the input to 2,700 bits, and LDPC adds 1,350 parity bits.

A 134-byte quadrant leaves 190 of its 324 payload bytes unused. If decoding fails, the receiver looks for a run of mostly zeros at the end of the payload. It leaves 16 bytes of margin at the estimated boundary and gives the remaining bits high confidence as zeros for LDPC decoding.

Robust skips BCH. Each quadrant has its own CRC-32 tied to its position, so the receiver can keep the quadrants that pass and leave the rest black.

[How FRIES works](README.md)
