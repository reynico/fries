#!/bin/sh
set -eu

mkdir -p dist
if [ "$#" -eq 1 ]; then
    # Docker caches the codecs separately from the Go and UI sources.
    cp "$1"/* dist/
else
    sh web/codec/build.sh "$PWD/dist"
fi
GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w" -o dist/fries.wasm ./web
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" web/index.html web/capture.js \
    web/radio.js web/worker.js web/offline.js dist/
cd dist
version=$(sha256sum * | sha256sum | cut -c1-16)
sed -i "s/BUILD_HASH/$version/" offline.js
