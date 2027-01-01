FROM golang:1.26-alpine AS builder

WORKDIR /build
COPY . /build/

ENV GOWORK=off
RUN go build -o /build/rta-telemetrygen main.go

FROM alpine:3.21
RUN apk add --no-cache ca-certificates

WORKDIR /app
COPY --from=builder /build/rta-telemetrygen /usr/local/bin/rta-telemetrygen

ENTRYPOINT ["/usr/local/bin/rta-telemetrygen"]

