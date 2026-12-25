# FRIES

**Five-second Radio Image Exchange System**

Send and receive color images over radio. Each transmission takes five seconds. [How FRIES works](docs/README.md)

| Balanced | Detailed | Balanced |
| --- | --- | --- |
| ![An espresso cup with the caption CQ CQ LU3ARN, received in Balanced mode.](docs/received-balanced.png) | ![The same cup received in Detailed mode, with more detail in the cloth and the wood.](docs/received-detailed.png) | ![A sunset over the sea with the caption CQ CQ LU3ARN, received in Balanced mode.](docs/received-sunset.png) |

Received on 40 m, through a WebSDR on 7,037 kHz.

```sh
docker compose up --build
```

Open [localhost:8084](http://localhost:8084). The Go modem and AV1 codec run in your browser. Photos and audio stay on your device. Once cached, the app works offline.

FRIES follows your browser’s language. Choose **EN** or **ES** in the footer to save a preference.

## Send

1. Enter your callsign to update the color bars. To use a photo, drag a JPEG or PNG onto the bars or click **Open photo**.
2. Click **Fill frame** to crop away black bars. Drag the photo to choose the crop or use **Zoom** for a closer view. **Rotate 90°** turns the photo clockwise.
3. For a caption, click **Add text**. Drag the text to move it and the corner handle to resize it. Click **Done**.
4. Choose a **TX mode** and click **Encode and test WAV**. Check the decoded image, then play or save the WAV.

Your callsign travels with every image. On photos it appears only if you include it in the caption. The receiver draws captions at 640 × 480 after decoding the photo.

| TX mode | Modulation | Photo + caption | Photo target |
| --- | --- | ---: | ---: |
| Robust | QPSK | 1,297 bytes | 320 × 240 |
| Balanced | 16-QAM | 2,626 bytes | 512 × 384 |
| Detailed | 64-QAM | 3,955 bytes | 640 × 480 |

Balanced is the default. Use Detailed for clean signals and Robust for fading links. FRIES fits the photo within 640 × 480, preserving its aspect ratio. If the encoded image exceeds the byte limit, FRIES tries the target size or smaller.

## Receive

FRIES detects the mode automatically. The preview enlarges photos up to 1.5× their encoded size. Saved PNGs are 640 × 480.

- For one image, click **Record input** before the signal starts and **Stop and decode** after it ends.
- **Continual mode** listens for successive images until you click **Stop listening**. Each image appears under **Received images** with the callsign and UTC time. Click a thumbnail to view or save it. **Clear history** removes saved images from this browser.
- **Open WAV** accepts up to 30 seconds of 16-bit PCM audio, mono or stereo, at 8–96 kHz.

## Frame format

The modem runs at 2,000 baud on a 1,500 Hz carrier. The nominal audio passband is 300–2,700 Hz. Each frame contains 10,000 symbols, including 8,100 data symbols.

Robust, Balanced and Detailed carry one, two and three [DVB-S2 short frames](https://www.etsi.org/deliver/etsi_en/302300_302399/302307/01.03.01_60/en_302307v010301p.pdf) respectively, with BCH and rate-2/3 LDPC coding. Each holds 1,329 bytes. A single 32-byte header precedes the payload.

[HF reception](docs/hf.md) · [Channel simulator](experiments/channel/README.md)

## Offline use from Go

- [`github.com/reynico/fries/burst`](burst) converts frames to and from 12 kHz mono PCM with `Transmit` and `Receive`. It uses only the Go standard library. Use `WAV` and `ReadWAV` for files.
- [`github.com/reynico/fries/picture`](picture) prepares a JPEG or PNG with `Encode` or `Caption.Encode` and renders received frames as PNG with `Decode`. Use a local `ffmpeg` with `libaom-av1` and `drawtext` for captions.

See the [image and audio round trip](picture/codec_test.go) for a complete example.

## Tests

Run the Go and browser tests and write the static site to `dist/`.

```sh
docker build --target verified --output type=local,dest=dist .
```
