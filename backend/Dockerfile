FROM golang:1.26-bookworm AS builder

WORKDIR /app
COPY go.work ./
COPY cmd/telemetrygen/go.mod cmd/telemetrygen/go.sum* ./cmd/telemetrygen/
COPY backend/go.mod backend/go.sum* ./backend/

RUN cd backend && go mod download

COPY backend/ ./backend/
COPY cmd/telemetrygen/ ./cmd/telemetrygen/

WORKDIR /app/backend
RUN CGO_ENABLED=1 go build -ldflags="-s -w" -o /rta-backend ./cmd/server

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates curl \
    && rm -rf /var/lib/apt/lists/* \
    && groupadd --system rta && useradd --system --gid rta --home-dir /home/rta --create-home rta \
    && mkdir -p /data /tmp/rta/spool /tmp/rta/output \
    && chown -R rta:rta /data /tmp/rta /home/rta

WORKDIR /data
COPY --from=builder /rta-backend /usr/local/bin/rta-backend

USER rta
RUN /usr/local/bin/rta-backend --install-extensions

EXPOSE 8080
HEALTHCHECK --interval=15s --timeout=3s --start-period=10s --retries=3 \
    CMD curl -fsS http://127.0.0.1:8080/api/v1/health || exit 1
ENTRYPOINT ["/usr/local/bin/rta-backend"]
