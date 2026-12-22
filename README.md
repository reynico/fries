# FRIES

**Five-second Radio Image Exchange System**

Color images over radio in five seconds.

```sh
docker compose up --build
```

Open [localhost:8084](http://localhost:8084). The Go modem and AV1 codec run in your browser. Photos and audio stay on your device. Once the browser caches the app, you can reopen it offline.

## Send

Enter your callsign. The color bars update as you type. To send a photo, drop a JPEG or PNG onto the bars or click **Open photo**. The callsign travels with your photo and stays off the image.

Every **TX mode** takes five seconds. Start with **Robust** on a fading link. **Fast** is the default and carries the most detail on a clean signal.

| TX mode | Modulation | AV1 limit | Photo target |
| --- | --- | ---: | ---: |
| Robust | QPSK | 4 × 324 bytes | 360 × 270 |
| Balanced | 16-QAM | 2,626 bytes | 512 × 384 |
| Fast | 64-QAM | 3,955 bytes | 640 × 480 |

FRIES tries full resolution first, then scales photos to the target or smaller while keeping the aspect ratio. Robust compresses each quadrant separately. A detailed area can lose some sharpness even if another quadrant has bytes to spare.

Click **Encode and test WAV** to preview what the receiver will see. Play the audio or save the WAV.

## Receive

The receiver detects the mode automatically and displays the image on a 640 × 480 canvas. In Robust mode, missing quadrants appear black. Even one good quadrant carries the callsign.

This receiver also reads older Robust WAVs. Update both stations before sending the new format.

Click **Continual mode** and wait for **Listening** before playback. Each verified image appears under **Received images** with the sender’s callsign and UTC time. Click a thumbnail to view or save it while the receiver keeps listening.

**Stop listening** ends reception. Images stay in this browser until you clear the history or site data.

**Open WAV** accepts up to 30 seconds of 16-bit PCM, mono or stereo, at 8–96 kHz.

## Frame format

The modem runs at 2,000 baud on a 1,500 Hz carrier. The nominal audio passband is 300–2,700 Hz. Each frame contains 10,000 symbols, including 8,100 data symbols.

Robust sends four AV1 images in reading order. Each 1.125-second slot carries a 4,050-bit LDPC codeword with a 9-byte callsign and length header, 324 bytes of payload space, a slot-specific CRC-32 and four padding bits. Interleaving stays within each slot.

Balanced and Fast carry two and three [DVB-S2 short frames](https://www.etsi.org/deliver/etsi_en/302300_302399/302307/01.03.01_60/en_302307v010301p.pdf) respectively, with BCH and rate-2/3 LDPC coding. Each holds 1,329 bytes. A single 32-byte header precedes the AV1 image.

[Channel simulator](experiments/channel/README.md)

## Cloudflare

Connect the repository to [Workers Builds](https://developers.cloudflare.com/workers/ci-cd/builds/configuration/) as `fries`. Use the repository root and the default deploy and preview commands. Leave the build command blank. Wrangler runs `sh build.sh` and publishes `dist/` as static assets.

GitHub Actions runs the tests independently. This command runs the same checks locally and writes the site to `dist/`.

```sh
docker build --target verified --output type=local,dest=dist .
```
