# How FRIES works

A FRIES frame lasts five seconds at 2,000 baud. Each of its 10,000 symbol periods lasts 0.5 ms, or six samples at 12 kHz.

## Frame timing

| Time | Signal | Purpose |
| --- | --- | --- |
| 0–240 ms | Leader | Gives the audio path time to open |
| 240–400 ms | Training sequence | Establishes timing, frequency and gain |
| 400–450 ms | Mode marker | Identifies the constellation |
| 450–4,950 ms | Pilots and data | Carries the picture and provides a reference every 5 ms |
| 4,950–5,000 ms | End marker and guard | Checks clock drift and lets the last pulse decay |

Every 5 ms in the data section, FRIES sends one known symbol (a pilot) and nine data symbols. That leaves 900 × 9 = 8,100 data symbols per picture.

## How many bytes fit?

A constellation is the set of points the modem can transmit. Each data symbol selects one point. In 16-QAM, four bits select one of 16 points (2⁴ = 16). Fitting more points into the same average power puts them closer together, so a smaller error can move a symbol across a decision boundary.

![Robust has 4 points, Balanced has 16 and Fast has 64. The plots use the same scale.](constellations.svg)

| Mode | Bits per data symbol | Coded bits per frame | AV1 capacity |
| --- | ---: | ---: | ---: |
| Robust · QPSK | 2 | 16,200 | 4 × 324 bytes |
| Balanced · 16-QAM | 4 | 32,400 | 2,626 bytes |
| Fast · 64-QAM | 6 | 48,600 | 3,955 bytes |

Fast uses three 16,200-bit blocks. Each carries 1,329 bytes plus error correction. A single 32-byte header includes the callsign, image length and checksum. That leaves 3 × 1,329 − 32 = 3,955 bytes. Balanced uses two blocks with the same header.

Robust divides the picture into four quadrants. Each gets 225 pilot groups, or 1.125 seconds. Its 4,050 coded bits carry 337 whole bytes. A 9-byte header and a 4-byte checksum leave 324 bytes per quadrant.

The [image encoder](../picture/fit.go) tries lossless AV1 first, then adjusts compression and resolution to fit the budget. The modem pads any unused space.

## One 16-QAM symbol

The modem shuffles the coded bits before transmission. This spreads the damage from a short fade across the block. It also flips bits according to a known sequence to break up runs of padding.

The [16-QAM mapper](../burst/qam.go) reads four bits at a time. For `11 10`, the first pair selects the horizontal coordinate I = +1. The second pair selects the vertical coordinate Q = +3.

![The circled 16-QAM point selects a unit cosine and a negative sine with three times its amplitude. The bottom trace shows their sum.](symbol.svg)

Quadrature amplitude modulation (QAM) adds two waves a quarter cycle apart. The in-phase component I sets the amplitude of a cosine. The quadrature component Q sets the amplitude of a negative sine. At carrier phase θ, the sum is `I cos(θ) − Q sin(θ)`.

The traces show one carrier cycle at fixed levels. On each axis, the four levels (−3, −1, +1, +3) have a mean square of 5. The two axes together give 10, so FRIES divides both amplitudes by √10 for unit average symbol power.

A root-raised-cosine filter spreads each symbol over neighboring periods to limit bandwidth. With 20% roll-off, the nominal audio bandwidth is 2,000 × 1.2 = 2,400 Hz, or 300–2,700 Hz around the 1,500 Hz carrier.

## Recovering the picture

The [receiver](../burst/receive.go) multiplies the audio by local copies of the two waves and filters each result to recover I and Q. A tuning error rotates the constellation. A gain change stretches or shrinks it. The training sequence and pilots let the receiver measure and correct both effects. An equalizer compensates for echoes.

Suppose the corrected point lands at I = +1.9, Q = +3 in the diagram’s units.

![The diamond at +1.9 falls just left of the midpoint between +1 and +3. The labels differ only in the underlined bit.](decision.svg)

The two nearest points have labels `11 10` and `10 10`. Only the second bit differs. This labeling is called Gray code.

For each bit, the modem compares the squared distances to the nearest zero and one candidates. For the second bit here, the margin is `1.1² − 0.9² = 0.4`. At the transmitted point it would be `2² − 0² = 4`. With the same noise level, the decoder gives that bit one tenth as much weight.

The modem reverses the bit flips and restores the original bit order. The [LDPC decoder](../burst/internal/fec/ldpc.go) uses the confidence estimates to correct bits that disagree with parity checks. Balanced and Fast then apply BCH error correction and check one CRC-32 for the entire picture.

Robust checks each quadrant independently. If a fade wipes out the second slot, the upper-right quadrant stays black. The other three can still appear.
