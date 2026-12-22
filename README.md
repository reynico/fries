# FRIES

**Five-second Radio Image Exchange System**

Color images over radio in five seconds.

```sh
docker compose up --build
```

Open [localhost:8084](http://localhost:8084). The Go modem and AV1 codec run in your browser. Photos and audio stay on your device. Once the browser caches the app, you can reopen it offline.

## Send

Enter your callsign. The color bars update as you type. To send a photo, drop a JPEG or PNG onto the bars or click **Open photo**. Photos carry the callsign in the frame header only.

Every **TX mode** takes five seconds. Start with **Robust** on a fading link. **Fast** is the default and carries the most detail on a clean signal.

| TX mode | Modulation | AV1 limit | Photo target |
| --- | --- | ---: | ---: |
| Robust | QPSK | 1,297 bytes | 360 × 270 |
| Balanced | 16-QAM | 2,626 bytes | 512 × 384 |
| Fast | 64-QAM | 3,955 bytes | 640 × 480 |

FRIES keeps the full 640 × 480 image if it fits losslessly. Otherwise it scales the photo to the target or smaller, preserving its aspect ratio.

Click **Encode and test WAV** to preview what the receiver will see. Play the audio or save the WAV.

## Receive

The receiver detects the mode automatically and displays the image on a 640 × 480 canvas.

Click **Continual mode** and wait for **Listening** before playback. Each verified image appears under **Received images** with the sender’s callsign and UTC time. Click a thumbnail to view or save it while the receiver keeps listening.

**Stop listening** ends reception. Images stay in this browser until you clear the history or site data.

**Open WAV** accepts up to 30 seconds of 16-bit PCM, mono or stereo, at 8–96 kHz.

## Frame format

The modem runs at 2,000 baud on a 1,500 Hz carrier. The nominal audio passband is 300–2,700 Hz. Each frame contains 10,000 symbols, including 8,100 data symbols.

Depending on the mode, the data symbols carry one, two or three [DVB-S2 short frames](https://www.etsi.org/deliver/etsi_en/302300_302399/302307/01.03.01_60/en_302307v010301p.pdf) with BCH and rate-2/3 LDPC coding. Each holds 1,329 bytes. A single 32-byte header precedes the AV1 image.

[Channel simulator](experiments/channel/README.md)

## Cloudflare

Connect the repository to [Workers Builds](https://developers.cloudflare.com/workers/ci-cd/builds/configuration/) as `fries`. Use the repository root and the default deploy and preview commands. Leave the build command blank. Wrangler runs `sh build.sh` and publishes `dist/` as static assets.

GitHub Actions runs the tests independently. This command runs the same checks locally and writes the site to `dist/`.

```sh
docker build --target verified --output type=local,dest=dist .
```
