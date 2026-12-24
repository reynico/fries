# How FRIES works

A FRIES frame lasts five seconds at 2,000 baud. Each of its 10,000 symbol periods lasts 0.5 ms, or six samples at 12 kHz.

## Choosing a mode

- Use Robust on [fading HF paths](hf.md). Each quadrant decodes independently.
- Use Balanced when echoes are present but the signal is steady.
- Use Detailed on clean, stable paths.

In [simulated white noise](../experiments/channel/README.md#white-noise), Robust decoded all four quadrants in 100 of 100 frames at about 3 dB SNR in 2.5 kHz. Fading can erase quadrants even at higher SNR.

## Frame timing

| Nominal time | Signal | Purpose |
| --- | --- | --- |
| 0–240 ms | Leader (1,500 Hz tone) | Gives VOX time to key the transmitter |
| 240–400 ms | Training sequence | Establishes timing, frequency and gain |
| 400–450 ms | Mode marker | Identifies the constellation |
| 450–4,950 ms | Pilots and data | Carries the picture and provides a reference every 5 ms |
| 4,950–5,000 ms | End marker and guard | Checks clock drift and lets the last pulse decay |

The leader has a 10 ms ramp at each end. The first training pulse starts as the tone ends at 236 ms and is centered at 240 ms.

Every 5 ms in the data section, FRIES sends one known symbol (a pilot) and nine data symbols. That leaves 900 × 9 = 8,100 data symbols per picture.

## How many bytes fit?

Each data symbol selects a combination of carrier amplitude and phase. Plotting all the choices gives a constellation. At the same average power, a larger constellation carries more bits per symbol but leaves less room for noise.

![Robust has 4 points, Balanced has 16 and Detailed has 64. The plots use the same scale.](constellations.svg)

| Mode | Bits per data symbol | Coded bits per frame | Photo + caption |
| --- | ---: | ---: | ---: |
| Robust · QPSK | 2 | 16,200 | 4 × 324 bytes |
| Balanced · 16-QAM | 4 | 32,400 | 2,626 bytes |
| Detailed · 64-QAM | 6 | 48,600 | 3,955 bytes |

Detailed uses three 16,200-bit blocks. Each carries 1,329 bytes plus error correction. A single 32-byte header includes the callsign, image length and checksum. That leaves 3 × 1,329 − 32 = 3,955 bytes. Balanced uses two blocks with the same header.

Robust divides the picture into four quadrants. Each gets 225 pilot groups, or 1.125 seconds. Its 4,050 coded bits carry 337 whole bytes. A 9-byte header and a 4-byte checksum leave 324 bytes per quadrant.

An optional [caption](../picture/caption.go) precedes each AV1 image. The first byte has its high bit set and holds the UTF-8 byte count in the other seven bits. Five bytes pack the left, top, right and bottom edges as four 10-bit values, followed by the text. The receiver draws it on the 640 × 480 canvas. In Robust, each quadrant carries a copy so any one can recover the caption. For example, `CQ CQ N0CALL` takes 18 bytes and leaves 306 bytes per quadrant for AV1.

Robust tries 320 × 240 for a 4:3 photo. All four quadrants use the same scale. If any quadrant still exceeds its budget at AV1 quantizer 60, the encoder reduces the size of the whole photo and tries again.

The [image encoder](../picture/fit.go) tries lossless AV1 first, then adjusts compression and resolution to fit the budget. FRIES fills unused bytes with zeros before adding the parity bits used for forward error correction (FEC). These extra bits let the receiver repair errors without asking for a repeat.

See [padding and error correction](fec.md) for a worked example with a 1,000-byte image.

## How QAM turns bits into audio

Quadrature amplitude modulation (QAM) combines two waves at the same frequency, a quarter cycle apart. The horizontal coordinate I (in phase) sets the amplitude of a cosine. The vertical coordinate Q (quadrature) sets the amplitude of a negative sine.

In 16-QAM, each axis has four levels. Two bits select a level on each axis, giving 4 × 4 = 16 points. In 64-QAM, each axis has eight levels and takes three bits. Quadrature phase-shift keying (QPSK) uses two levels per axis. Its four points all have the same amplitude and differ only in phase.

Interleaving spreads the damage from a short fade by shuffling the coded bits. Balanced and Detailed shuffle across all 8,100 data symbols. Robust keeps each quadrant’s bits within its own 1.125-second slot. All three modes then flip bits according to a known sequence to break up runs of zeros (whitening).

Suppose the [16-QAM mapper](../burst/qam.go) reads `11 10`. The first pair selects I = +1 and the second selects Q = +3.

![The circled 16-QAM point selects a unit cosine and a negative sine with three times its amplitude. The bottom trace shows their sum.](symbol.svg)

At carrier phase θ, the two waves add up to `I cos(θ) − Q sin(θ)`. For this point the sum is `cos(θ) − 3 sin(θ)`, a single wave with amplitude √10 and a phase advance of about 71.6°.

The traces show one carrier cycle at fixed levels, before scaling. On each axis, the four levels (−3, −1, +1, +3) have a mean square of 5. The two axes together give 10, so FRIES divides both amplitudes by √10 for unit average symbol power.

A root-raised-cosine filter spreads each symbol over neighboring periods to limit bandwidth. With 20% roll-off, the nominal audio bandwidth is 2,000 × 1.2 = 2,400 Hz, or 300–2,700 Hz around the 1,500 Hz carrier.

## Recovering the picture

The [receiver](../burst/receive.go) separates the two components by multiplying the audio by a local cosine and a negative sine. In the cosine branch, the I term contains a factor of cos²(θ), which averages to 1/2. The Q term contains sin(θ) cos(θ), which averages to zero. Filtering out the components around twice the carrier frequency (3,000 Hz) leaves a scaled copy of I. The other branch recovers Q the same way.

A tuning error rotates the constellation. A gain change stretches or shrinks it. The receiver matches the training sequence in 16 ms sections. At a 13 Hz tuning offset, the phase turns just over twice in 160 ms, so a single sum over the whole sequence can nearly cancel out. The pilots track changes in phase and gain during the frame.

After removing any residual frequency sweep, the receiver tries a 33-tap equalizer. If decoding fails, it tries a 61-tap filter for longer echoes and, if needed, fits a filter at two samples per symbol. These [extra passes](../burst/pilots.go) over the same recording explain why some frames take longer to decode.

On a fading path, the receiver can recover timing from the pilots and [track changing echoes](hf.md#tracking-echoes) using bit estimates from the LDPC decoder.

Suppose the corrected point lands at I = +1.9, Q = +3 in the diagram’s units.

![The diamond at +1.9 falls just left of the midpoint between +1 and +3. The labels differ only in the underlined bit.](decision.svg)

The reading is slightly closer to `11 10` than to `10 10`. Only the second bit differs. This labeling is called Gray code.

For each bit, the modem compares the squared distances to the nearest zero and one candidates. For the second bit here, the margin is `1.1² − 0.9² = 0.4`. At the transmitted point it would be `2² − 0² = 4`. With the same noise level, the decoder gives that bit one tenth as much weight.

The modem reverses the bit flips and restores the original bit order. The [LDPC decoder](fec.md#ldpc) uses the confidence estimates to correct errors. In Balanced and Detailed modes, [BCH](fec.md#bch) can correct up to 12 remaining bit errors per block. The receiver then verifies a single CRC-32 checksum for the picture.

Robust checks each quadrant independently. If a fade wipes out the second slot, the upper-right quadrant stays black. The other three can still appear.
