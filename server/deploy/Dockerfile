# Build context is the server/ directory (see compose.yaml).
FROM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
# Without a VERSION build arg (and with no git in this image) the binary
# falls back to "dev-<hash of the embedded web assets>".
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/moviestats ./cmd/moviestats

FROM mwader/static-ffmpeg:7.1 AS ffmpeg

FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata && adduser -D -u 1000 app \
    && install -d -m 0777 /data
COPY --from=ffmpeg /ffprobe /usr/local/bin/ffprobe
COPY --from=build /out/moviestats /usr/local/bin/moviestats
ENV LIBRARY_PATH=/library DATA_PATH=/data PORT=8080 FFPROBE_PATH=/usr/local/bin/ffprobe
USER app
VOLUME /data
EXPOSE 8080
HEALTHCHECK --interval=1m --timeout=5s --start-period=30s \
    CMD wget -qO- http://127.0.0.1:8080/api/status >/dev/null || exit 1
ENTRYPOINT ["moviestats"]
