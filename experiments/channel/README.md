# Channel simulator

Run from the repository root. Each trial sends a full payload through a simulated audio path. A pass requires an exact match for the callsign, modulation and payload. QPSK needs all four tiles to pass.

```sh
docker run --rm --network none -v "$PWD:/src:ro" -w /src golang:1.25-alpine \
  go run ./experiments/channel -seed 301 -trials 20
```

All 720 frames passed across [12 simulated paths](main.go), three modulation schemes and 20 seeds.

## White noise

The simulator sets SNR over the full 6 kHz audio band. For white noise, add 10 log₁₀(6,000 / 2,500) ≈ 3.8 dB to express it in 2.5 kHz.

With `-case noise -seed 301 -trials 100`, Robust recovered all four quadrants in 100/100 frames at `-snr -0.8` (about 3 dB in 2.5 kHz) and 0/100 at `-snr -1.8` (about 2 dB). This test has no fading or echoes.

## Noise and drift

The stress case combines a 10 Hz tuning offset, 180 ppm clock error, spectral tilt, echo, falling gain and a 20 ms dropout. The command below adds a −6 Hz sweep over five seconds and sets the broadband PCM signal-to-noise ratio to 13 dB.

```sh
docker run --rm --network none -v "$PWD:/src:ro" -w /src golang:1.25-alpine \
  go run ./experiments/channel -case stress -sweep -6 -snr 13 -seed 501 -trials 30
```

| PCM SNR | QPSK | 16-QAM | 64-QAM |
|---|---:|---:|---:|
| 16 dB | 30/30 | 30/30 | 30/30 |
| 13 dB | 30/30 | 30/30 | 28/30 |
| 12 dB | 30/30 | 30/30 | 7/30 |

## Try a WAV

Save a FRIES transmission as `clean.wav`. The simulator writes `recorded.wav` even if decoding fails. Open it in the app with **Open WAV**.

```sh
docker run --rm -i --network none -v "$PWD:/src:ro" -w /src golang:1.25-alpine \
  go run ./experiments/channel -wav -case stress -seed 31 -sweep -6 -snr 13 <clean.wav >recorded.wav
```
