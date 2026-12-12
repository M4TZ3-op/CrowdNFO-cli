# syntax=docker/dockerfile:1
FROM golang:1.22-alpine AS build

WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal

ARG VERSION=dev
ARG COMMIT=unknown
ARG BUILD_TIME=unknown
RUN CGO_ENABLED=0 go build -trimpath \
    -ldflags "-s -w -X main.version=${VERSION} -X main.commit=${COMMIT} -X main.buildTime=${BUILD_TIME}" \
    -o /out/crowdnfo-cli ./cmd/crowdnfo-cli

FROM alpine:3.20

RUN apk add --no-cache ca-certificates tzdata mediainfo \
    && addgroup -S -g 10001 crowdnfo \
    && adduser -S -D -H -u 10001 -G crowdnfo -h /data -s /sbin/nologin crowdnfo \
    && install -d -m 0755 /config \
    && install -d -m 0750 -o crowdnfo -g crowdnfo /data

COPY --from=build /out/crowdnfo-cli /usr/local/bin/crowdnfo-cli

WORKDIR /data
USER 10001:10001

# Configuration and the API key are mounted read-only; state and logs live in /data.
VOLUME ["/data"]
STOPSIGNAL SIGTERM
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD ["/usr/local/bin/crowdnfo-cli", "version"]

ENTRYPOINT ["/usr/local/bin/crowdnfo-cli"]
CMD ["watch", "--config", "/config/config.json"]
