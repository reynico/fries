FROM debian:trixie-slim AS aom
RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates cmake emscripten make perl wget && rm -rf /var/lib/apt/lists/*
WORKDIR /aom
RUN wget -qO src.tgz https://storage.googleapis.com/aom-releases/libaom-3.15.3.tar.gz && \
    echo "12c01dc731ed7b5a999e28120b45bf58a002ba3435a4ba2cfbc1e084a27c9c04  src.tgz" | sha256sum -c - && \
    tar xzf src.tgz --strip-components=1
RUN emcmake cmake -B build -DCMAKE_BUILD_TYPE=Release -DAOM_TARGET_CPU=generic \
    -DENABLE_TESTS=0 -DENABLE_DOCS=0 -DENABLE_EXAMPLES=0 -DENABLE_TOOLS=0 \
    -DCONFIG_MULTITHREAD=0 -DCONFIG_WEBM_IO=0 -DCONFIG_LIBYUV=0 \
    -DCONFIG_SIZE_LIMIT=1 -DDECODE_WIDTH_LIMIT=640 -DDECODE_HEIGHT_LIMIT=480 && \
    cmake --build build --target aom -j4
COPY web/codec/av1.c .
RUN mkdir /codec && emcc -O3 -I. av1.c build/libaom.a -o /codec/av1.js \
    -sMODULARIZE -sEXPORT_NAME=AV1 -sENVIRONMENT=worker -sALLOW_MEMORY_GROWTH \
    -sMAXIMUM_MEMORY=128MB -sSTACK_SIZE=2MB -sFILESYSTEM=0 && \
    cat LICENSE PATENTS > /codec/aom-license.txt

FROM alpine:3.24 AS codecs
WORKDIR /codec
RUN wget -qO /tmp/jxl.tgz https://registry.npmjs.org/@jsquash/jxl/-/jxl-1.3.0.tgz && \
    echo "737c6e4749213a46aab1a2b39aed5bc527e06f0390d3a4e337ed006c349a876b  /tmp/jxl.tgz" | sha256sum -c - && \
    tar xzf /tmp/jxl.tgz -C /tmp package/codec/dec/jxl_dec.js package/codec/dec/jxl_dec.wasm package/LICENSE && \
    cp /tmp/package/codec/dec/jxl_dec.* . && cp /tmp/package/LICENSE jxl-license.txt
COPY --from=aom /codec/ ./

FROM golang:1.25-alpine AS build
RUN apk add --no-cache ffmpeg
WORKDIR /src
ENV CGO_ENABLED=0 GOPROXY=off
COPY . .
RUN go test -count=1 ./... && go vet ./... && go build -trimpath -o /fries ./web

FROM alpine:3.24 AS native
RUN apk add --no-cache ffmpeg
COPY --from=build /fries /fries
USER 65532:65532
EXPOSE 8082
ENTRYPOINT ["/fries"]

FROM golang:1.25-alpine AS browser
WORKDIR /src
ENV CGO_ENABLED=0 GOPROXY=off
COPY go.mod .
COPY burst burst
COPY web web
RUN GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w" -o /site/fries.wasm ./web && \
    cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" web/index.html web/capture.js web/radio.js web/worker.js /site/

COPY --from=codecs /codec/ /site/
WORKDIR /site
COPY web/offline.js .
RUN version=$(sha256sum * | sha256sum | cut -c1-16) && sed -i "s/BUILD_HASH/$version/" offline.js

FROM scratch AS pages
COPY --from=browser /site/ /

FROM golang:1.25-alpine AS check
RUN apk add --no-cache chromium ffmpeg nodejs && \
    wget -qO /tmp/pw.tgz https://registry.npmjs.org/playwright-core/-/playwright-core-1.66.1.tgz && \
    echo "278b23535e0c0047aba3e773dc6733320afcc029d045664ee56b6e0d272ec743  /tmp/pw.tgz" | sha256sum -c - && \
    mkdir -p /node_modules/playwright-core && \
    tar xzf /tmp/pw.tgz -C /node_modules/playwright-core --strip-components=1
WORKDIR /src
COPY . .
COPY --from=pages / /site/
RUN --network=none go vet ./... && FRIES_SITE=/site go test -count=1 ./...

FROM scratch AS verified
COPY --from=check /site/ /

FROM busybox:1.37
COPY --from=pages / /www/
RUN printf ".wasm:application/wasm\\n.js:text/javascript\\n" > /etc/httpd.conf
USER 65532:65532
EXPOSE 8082
ENTRYPOINT ["httpd","-f","-p","8082","-h","/www","-c","/etc/httpd.conf"]
