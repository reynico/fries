FROM debian:trixie-slim AS aom
RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates cmake emscripten make perl wget && rm -rf /var/lib/apt/lists/*
WORKDIR /src
COPY web/codec web/codec
RUN --mount=type=tmpfs,target=/tmp sh web/codec/build.sh /codec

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
COPY build.sh .
COPY --from=aom /codec/ /codec/
ARG WORKERS_CI_COMMIT_SHA
RUN sh build.sh /codec

FROM scratch AS pages
COPY --from=browser /src/dist/ /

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
