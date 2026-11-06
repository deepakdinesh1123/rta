FROM golang:alpine AS builder

ENV GOTOOLCHAIN=auto
WORKDIR /app
COPY go.work ./
COPY cmd/telemetrygen/go.mod cmd/telemetrygen/go.sum* ./cmd/telemetrygen/
COPY backend/go.mod backend/go.sum* ./backend/

COPY backend/ ./backend/
COPY cmd/telemetrygen/ ./cmd/telemetrygen/

WORKDIR /app/backend
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /rta-backend ./cmd/server

FROM alpine:latest
RUN apk --no-cache add ca-certificates
WORKDIR /
COPY --from=builder /rta-backend /usr/local/bin/rta-backend

EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/rta-backend"]
