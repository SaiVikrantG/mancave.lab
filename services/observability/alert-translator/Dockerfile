# Multi-stage build: compile with full Go toolchain, ship a tiny static binary
# on scratch. Final image ends up ~6 MB vs ~400 MB for a Python+Flask image.

FROM golang:1.23-alpine AS builder
WORKDIR /src
COPY go.mod ./
COPY main.go ./
# CGO_ENABLED=0 → fully static binary → runs on scratch
# -ldflags="-s -w" strips debug info for a smaller binary
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /out/alert-translator .

FROM scratch
# Copy CA certs so TLS to ntfy.sh works (scratch has no filesystem at all)
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=builder /out/alert-translator /alert-translator
EXPOSE 5000
USER 10001:10001
ENTRYPOINT ["/alert-translator"]
