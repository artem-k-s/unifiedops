FROM golang:1.27-alpine AS builder

WORKDIR /app

# Copy go mod files
COPY go.mod go.sum ./
RUN --mount=type=secret,id=build_ca \
    if [ -f /run/secrets/build_ca ]; then export SSL_CERT_FILE=/run/secrets/build_ca; fi; \
    go mod download

# Copy source code
COPY . .

# Build
RUN --mount=type=secret,id=build_ca \
    if [ -f /run/secrets/build_ca ]; then export SSL_CERT_FILE=/run/secrets/build_ca; fi; \
    CGO_ENABLED=0 GOOS=linux GOMAXPROCS=2 go build -mod=readonly -o /control-plane ./cmd/server

# Final stage
FROM alpine:latest

COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt

WORKDIR /root/

COPY --from=builder /control-plane .
COPY --from=builder /app/templates ./templates
COPY --from=builder /app/static ./static

EXPOSE 8443 9443

CMD ["./control-plane"]
