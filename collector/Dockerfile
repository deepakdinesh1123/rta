FROM golang:alpine AS builder

RUN apk add --no-cache git ca-certificates
RUN go install go.opentelemetry.io/collector/cmd/builder@v0.155.0

WORKDIR /build
COPY exporter/ /build/exporter/
COPY collector/builder-config.yaml /build/collector/

# Build custom collector binary
RUN builder --config collector/builder-config.yaml

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata

WORKDIR /app
COPY --from=builder /build/dist/rta-collector /usr/local/bin/rta-collector
COPY collector/config.yaml /etc/rta/config.yaml

EXPOSE 4317 4318

ENTRYPOINT ["/usr/local/bin/rta-collector"]
CMD ["--config", "/etc/rta/config.yaml"]

