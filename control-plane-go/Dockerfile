FROM golang:1.27.5-alpine@sha256:116c17d8c68fa18fe4d06e6701246279c4640780f2b45d91282fa33b3bc8e3b1 AS toolchain

FROM toolchain AS builder

WORKDIR /app

# Copy go mod files
COPY go.mod go.sum ./
RUN --mount=type=secret,id=build_ca \
    if [ -f /run/secrets/build_ca ]; then export SSL_CERT_FILE=/run/secrets/build_ca; fi; \
    go mod download

# Copy source code
COPY . .

# Build
ARG VERSION=dev
RUN --mount=type=secret,id=build_ca \
    if [ -f /run/secrets/build_ca ]; then export SSL_CERT_FILE=/run/secrets/build_ca; fi; \
    CGO_ENABLED=0 GOOS=linux GOMAXPROCS=2 go build -mod=readonly -trimpath -buildvcs=false -ldflags "-X main.version=$VERSION" -o /control-plane ./cmd/server

# Final stage
FROM alpine:3.25.0@sha256:69447917796609cfd4bc55d0e4989e311549510ca3c5ee4eb768e25dce5f78bc AS runtime
COPY --from=toolchain /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
WORKDIR /app
COPY --chown=65532:65532 templates ./templates
COPY --chown=65532:65532 static ./static
EXPOSE 8444 9444
CMD ["./control-plane"]

FROM runtime AS packaged
COPY --chmod=0555 release/control-plane ./control-plane

FROM runtime AS source
COPY --from=builder --chmod=0555 /control-plane .
