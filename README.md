# FRIES

**Five-second Radio Image Exchange System**

Color images over radio in five seconds or less.

```sh
docker compose up --build
```

Open [localhost:8084](http://localhost:8084). The Go modem and image codecs run in your browser. Photos and audio stay on your device. Once the browser caches the app, you can reopen it offline.

## Send

Enter your callsign. The color bars update as you type. To send a photo, drop a JPEG or PNG onto the bars or click **Open photo**. Photos carry the callsign in the frame header only.

Click **Encode and test WAV** to preview what the receiver will see. Play the audio or save the WAV.

## Receive

Click **Continual mode** and wait for **Listening** before playback. Each verified image appears under **Received images** with the sender’s callsign and UTC time. Click a thumbnail to view or save it while the receiver keeps listening.

**Stop listening** ends reception. Images stay in this browser until you clear the history or site data.

**Open WAV** accepts up to 30 seconds of 16-bit PCM, mono or stereo, at 8–96 kHz.

## Frame format

The modem sends 64-QAM at 2,000 baud on a 1,500 Hz carrier. The nominal audio passband is 300–2,700 Hz. The current format uses fixed five-second frames with 10,000 symbols, including 8,100 data symbols.

Those symbols carry three [DVB-S2 short frames](https://www.etsi.org/deliver/etsi_en/302300_302399/302307/01.03.01_60/en_302307v010301p.pdf) with BCH and rate-2/3 LDPC coding. Each holds 1,329 bytes. A 32-byte header leaves 3,955 bytes for the AV1 image.

The encoder scales down photos as needed. The receiver preserves the aspect ratio on a 640 × 480 canvas. It also decodes older JPEG XL, QPSK and 16-QAM frames.

[Channel simulator](experiments/channel/README.md)

## Cloudflare Pages

Build the site and test WAV exchange between offline Chromium and the native Go and FFmpeg app.

```sh
docker build --target verified --output type=local,dest=dist .
```

Upload `dist/` to a [Direct Upload project](https://developers.cloudflare.com/pages/get-started/direct-upload/) with `main` as its production branch.

For automatic deployment, set two GitHub Actions secrets, `CLOUDFLARE_ACCOUNT_ID` and `CLOUDFLARE_API_TOKEN`. Give the token [Pages Edit access](https://developers.cloudflare.com/pages/how-to/use-direct-upload-with-continuous-integration/). Set the repository variable `CLOUDFLARE_PAGES_PROJECT` to your project name. The workflow deploys after tests pass on `main`.
