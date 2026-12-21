FROM golang:1.25-alpine AS build
RUN apk add --no-cache ffmpeg
WORKDIR /src
ENV CGO_ENABLED=0 GOPROXY=off
COPY . .
RUN go test -count=1 ./... && go vet ./... && go build -trimpath -o /fries ./web

FROM alpine:3.24
RUN apk add --no-cache ffmpeg
COPY --from=build /fries /fries
USER 65532:65532
EXPOSE 8082
ENTRYPOINT ["/fries"]
