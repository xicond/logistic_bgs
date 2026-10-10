# ==============================================================================
# Auth Go FastHTTP - High-Throughput Zero-Copy Token Validation Microservice
# Multi-stage Dockerfile: Builds Go FastHTTP auth validator into lean distroless runtime
# ==============================================================================

# Stage 1: Build Go FastHTTP Auth Validator Server binary
FROM golang:1.27.1-alpine3.24 AS go-builder

WORKDIR /workspace

# Copy Go workspace files
COPY gin/go.work ./
COPY gin/go.work.sum* ./
COPY gin/pkg ./pkg
COPY gin/apps/auth-fasthttp ./apps/auth-fasthttp

# Build Auth FastHTTP binary
WORKDIR /workspace/apps/auth-fasthttp
RUN --mount=type=cache,target=/go/pkg/mod \
  --mount=type=cache,target=/root/.cache/go-build \
  CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-w -s" -o /workspace/bin/auth-fasthttp .

# Build static healthcheck tool for distroless compatibility
WORKDIR /workspace
RUN echo 'package main; import ("net/http"; "os"); func main() { url := "http://127.0.0.1:8082/healthz"; if len(os.Args) > 1 { url = os.Args[1] }; resp, err := http.Get(url); if err != nil || resp.StatusCode >= 400 { os.Exit(1) }; os.Exit(0) }' > /workspace/healthcheck.go && \
  CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-w -s" -o /workspace/bin/healthcheck /workspace/healthcheck.go

# Stage 2: Ultra-lean Production Runtime
FROM gcr.io/distroless/static-debian12 AS runtime

ENV TZ=Asia/Jakarta \
  PORT=8082 \
  JWT_ACCESS_PUBLIC_KEY_PATH=/app/certs/jwt_access_public.pem \
  GOGC=100 \
  GOMEMLIMIT=128MiB

WORKDIR /app

# Copy binary and healthcheck from go-builder
COPY --from=go-builder /workspace/bin/auth-fasthttp /app/auth-fasthttp
COPY --from=go-builder /workspace/bin/healthcheck /app/healthcheck
COPY gin/certs /app/certs

EXPOSE 8082

USER nonroot:nonroot

CMD ["/app/auth-fasthttp"]
