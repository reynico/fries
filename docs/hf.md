# Receiving FRIES on HF

Start with Robust on a fading path. Try Balanced if the signal stays steady for five seconds. Detailed needs the cleanest path because its [constellation points](README.md#how-many-bytes-fit) are closest together.

## Why a strong signal can fail

An HF signal can reach the receiver along several ionospheric paths. At 2,000 baud, a 2 ms echo mixes the current symbol with one sent four symbols earlier. The copies reinforce each other at some frequencies and cancel at others. The level meter can stay in the green while part of the passband fades.

A frequency difference of just 0.5 Hz shifts the relative phase by 180° in one second. A filter that cancels an echo at the start of the picture can make it worse a second later.

## One Robust frame, two decoders

Both decoders read the same simulated WAV. The [coffee photo](../picture/testdata/coffee.png) went through the channel from [TestFadingEcho](../experiments/channel/main_test.go). It adds noise and two echoes delayed by 1.42 ms and 3.08 ms. The first echo has a 0.7 Hz offset relative to the direct signal.

| `adc1644` · Two quadrants | `195fcc7` · Four quadrants |
| --- | --- |
| ![Coffee cup with the right half missing](hf-partial.png) | ![Complete coffee cup and saucer](hf-complete.png) |

The black areas mark quadrants that failed verification. All four AV1 streams on the right match the transmitted bytes exactly.

## Finding the frame

The [receiver](../burst/receive.go) matches the 160 ms training sequence in 16 ms sections to tolerate tuning errors. A weak copy can arrive first, so FRIES looks for the strongest match over the next 6 ms. A second phase check limits each symbol’s contribution so a loud click cannot dominate. If the signal drops after training, FRIES uses the power in the mode marker itself to judge the match.

FRIES searches for the end marker up to 13.3 ms early or late. The offset can come from clock drift or a different path becoming stronger during the frame. If the end marker fades, the receiver uses the 900 pilots spread through the picture. If both timing checks fail but the Robust marker is clear, FRIES tries the nominal 2,000 baud.

## Tracking echoes

If the [initial equalizers](README.md#recovering-the-picture) fail, FRIES takes two samples per symbol. Balanced and Detailed first fit a filter to each half of the frame. All three modes can track the delay and phase of a dominant path every 50 ms. A changing playback rate shifts both the timing and the pitch. The receiver uses the phase to correct timing between the two ends of the frame.

To find a moving echo, FRIES compares the corrected signal with copies delayed by 0.5 to 4 ms. A frequency offset between paths makes the phase of this correlation rotate. The [receiver](../burst/echo.go) estimates the strongest echo’s delay, gain and rotation rate, subtracts the echo and fits a filter to the corrected samples.

All three modes can also [update the filter](../burst/pilots.go) every 160 ms using the original samples.

Even when the [LDPC decoder](fec.md#ldpc) cannot repair a block, it reports how strongly the evidence favors a zero or a one for each bit. FRIES uses that information to reconstruct the transmitted symbols. For example, if a QPSK coordinate is equally likely to be positive or negative, its estimate is zero. Pilots keep their known values.

Every 64 ms the receiver [estimates the echoes](../burst/echo.go) from up to 180 ms of nearby audio. It subtracts the predicted signal and uses the difference to correct the symbols. It can repeat this calculation up to eight times on the same recording.

If Balanced or Detailed still fails, the receiver tries a longer fit. It updates the filter every 320 ms using the pilots, then every 240 ms using the estimated data as well. Averaging over more symbols helps separate nearby QAM levels when the path changes slowly.

Robust uses [likely zero padding](fec.md#robust-mode) as extra evidence and keeps [verified quadrants](../burst/tiles.go) across passes. Each quadrant must pass its own checksum and carry the same callsign as the others. Missing quadrants stay black. Balanced and Detailed require a checksum for the whole picture. FRIES never combines separate transmissions.

## Receiver messages

| Message | What happened |
| --- | --- |
| No start marker detected | The receiver could not confirm the training sequence. Check that the recording includes the start of the signal. |
| Lost frame timing | Training was present, but the receiver could not establish the symbol interval. |
| Frame check failed | The receiver found the frame but could not verify a picture or a single quadrant. |

## 40 m and 80 m recordings

The table comes from 49 clips in 11 KiwiSDR and WebSDR recordings, replayed through each decoder. Each clip holds one frame with 350 ms of audio on either side. When both receivers heard a transmission, each reception counts separately.

| Decoder revision | Robust complete | Robust partial | Balanced complete |
| --- | ---: | ---: | ---: |
| `84be697` · Baseline | 4/24 | 3/24 | 2/20 |
| `adc1644` · Short filters for Robust | 7/24 | 7/24 | 2/20 |
| `7070c53` · Robust echo cancellation | 10/24 | 5/24 | 2/20 |
| `a084dfd` · Detection of weaker markers | 11/24 | 9/24 | 2/20 |
| `195fcc7` · Echo tracking for both QAM modes | 11/24 | 9/24 | 3/20 |

Robust recovered 63 of 96 quadrants, up from 24. The four 80 m clips were all Robust. Only the upper-right quadrant of one frame survived. All five Detailed clips came from 40 m and failed with every revision.

The decoder was tuned on these clips, so the counts describe this sample only.

[How FRIES works](README.md)
