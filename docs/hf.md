# Receiving FRIES on HF

Start with Robust on a fading path. Try Balanced if the signal stays steady for five seconds. Detailed needs the cleanest path because its [constellation points](README.md#how-many-bytes-fit) are closest together.

## Why a strong signal can fail

An HF signal can reach the receiver along several ionospheric paths. At 2,000 baud, a 2 ms echo mixes the current symbol with one sent four symbols earlier. The copies reinforce each other at some frequencies and cancel at others. The level meter can stay in the green while part of the passband fades.

In the simulation below, the echo arrives 2 ms late at 80% of the first copy’s amplitude. The spacing between dips is the inverse of the delay, 1 / 0.002 = 500 Hz. A frequency difference of 0.5 Hz between the copies moves each dip 250 Hz per second.

![Simulated gain and waterfall. The dark bands mark frequencies where the two copies nearly cancel.](fading.svg)

Follow the dashed line at 1,500 Hz down the waterfall. The copies start in phase. One second later they are 180° apart and the signal is 19 dB weaker. A fixed filter that initially cancelled the echo would now reinforce it.

## Long fades

Robust spreads one block of error correction across the whole frame. In [TestLongFade](../burst/burst_test.go), noise replaces one second of a clean signal and the complete picture still decodes. A fade that removes more than about a quarter of the frame loses the picture. FRIES never shows a partial picture.

## Finding the frame

The [receiver](../burst/receive.go) matches the 160 ms training sequence in 16 ms sections to tolerate tuning errors. A weak copy can arrive first, so FRIES looks for the strongest match over the next 6 ms. A second phase check limits each symbol’s contribution so a loud click cannot dominate. If the signal drops after training, FRIES uses the power in the mode marker itself to judge the match.

FRIES searches for the end marker up to 13.3 ms early or late. The offset can come from clock drift or a different path becoming stronger during the frame. If the end marker fades, the receiver uses the 900 pilots spread through the picture. If both timing checks fail but the Robust marker is clear, FRIES tries the nominal 2,000 baud.

## Tracking echoes

Every tenth symbol in the payload is a pilot with a known value. The receiver [compares the pilots](../burst/twopath.go) with the recorded signal at different delays. The plot shows the strength of each match on a scale from 0 to 1, where 1 is a perfect match.

In this 40 m WebSDR recording of a Detailed frame, the first 100 pilots line up with the training peak. For the last 100 pilots, the strongest match is 1.5 ms later. That change alone can make the end marker appear three symbols late.

![Measured pilot correlation. The strongest peak shifts from 0 to +1.5 ms during one picture.](pilot-delay.svg)

If the [initial equalizers](README.md#recovering-the-picture) fail, FRIES takes two samples per symbol. It first fits a filter to each half of the frame. It can then track the delay and phase of a dominant path every 50 ms. A changing playback rate shifts both the timing and the pitch. The receiver uses the phase to correct timing between the two ends of the frame.

To find a moving echo, FRIES compares the corrected signal with copies delayed by 0.5 to 4 ms. A frequency offset between paths makes the phase of this correlation rotate. The [receiver](../burst/echo.go) estimates the strongest echo’s delay, gain and rotation rate, subtracts the echo and fits a filter to the corrected samples.

All three modes can also [update the filter](../burst/pilots.go) every 160 ms using the original samples.

Even when the [LDPC decoder](fec.md#ldpc) cannot repair a block, it reports how strongly the evidence favors a zero or a one for each bit. FRIES uses that information to reconstruct the transmitted symbols. For example, if a QPSK coordinate is equally likely to be positive or negative, its estimate is zero. Pilots keep their known values.

Every 64 ms the receiver [estimates the echoes](../burst/echo.go) from up to 180 ms of nearby audio. It subtracts the predicted signal and uses the difference to correct the symbols. It can repeat this calculation up to eight times on the same recording.

If decoding still fails, the receiver tries a longer fit. It updates the filter every 320 ms using the pilots, then every 240 ms using the estimated data as well. Averaging over more symbols helps separate nearby QAM levels when the path changes slowly.

## Uneven passband

Turning up the volume raises both ends of the band equally. Spectral whitening [reduces the difference](../burst/pilots.go) by subtracting the part of each sample that an eight-stage filter predicts from its neighbors.

If the previous passes fail, FRIES corrects the remaining carrier offset using pilots 100 ms apart, whitens the signal and fits the echoes again. Detailed uses five fitting steps per block on this pass to distinguish nearby 64-QAM levels.

In this Robust frame from a 40 m WebSDR, the 2,400–2,500 Hz band carried 13.1 dB more power than the 600–700 Hz band. Whitening reduced the gap to 4.3 dB. The receiver recovered the picture on this pass.

![Measured power in 100 Hz bands. The spectrum is flatter after whitening, especially below 1,000 Hz.](passband.svg)

The plot averages 4.5 seconds of data and pilots. Each trace uses its own mean power per 100 Hz band from 500 to 2,500 Hz as 0 dB. The recording alone cannot separate the effects of propagation and radio filters.

## Receiver messages

Every mode requires a checksum for the whole picture. FRIES never combines separate transmissions.

| Message | What happened |
| --- | --- |
| No start marker detected | The receiver could not confirm the training sequence. Check that the recording includes the start of the signal. |
| Lost frame timing | Training was present, but the receiver could not establish the symbol interval. |
| Frame check failed | The receiver found the frame but could not verify the picture. |

## 40 m and 80 m recordings

The table comes from 377 frames in 41 KiwiSDR, WebSDR and OpenWebRX recordings, replayed through the decoder. Each clip holds one frame with 350 ms of audio on either side. When two receivers heard a transmission, each reception counts separately.

| Mode | Receptions | Complete |
| --- | ---: | ---: |
| Robust | 296 | 245 |
| Balanced | 67 | 30 |
| Detailed | 14 | 1 |

The Robust frames were on the air in an earlier format with four independent quadrants. That format gave 212 complete pictures, 54 partial pictures and 30 losses. The table uses the known transmitted bits to decode the same received symbols as one block. Of the partial pictures, 33 became complete and 21 were lost. The four 80 m receptions were all Robust and all lost.

Some of these recordings guided the decoder work, so the counts describe this sample only.

[How FRIES works](README.md)
