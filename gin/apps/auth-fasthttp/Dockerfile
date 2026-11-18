# ==============================================================================
# Auth Go FastHTTP - High-Throughput Zero-Copy Token Validation Microservice
# Multi-stage Dockerfile: Builds Go FastHTTP auth validator into lean distroless runtime
# ==============================================================================

# Stage 1: Build Go FastHTTP Auth Validator Server binary
FROM golang:1.27.4-alpine3.23 AS go-builder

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


# Stage 2: Ultra-lean Production Runtime
FROM gcr.io/distroless/static-debian13 AS runtime

ENV TZ=Asia/Jakarta \
  PORT=8082 \
  JWT_ACCESS_PUBLIC_KEY_PATH=/app/certs/jwt_access_public.pem \
  GOGC=100 \
  GOMEMLIMIT=128MiB

WORKDIR /app

# Copy binary and healthcheck from go-builder
COPY --from=go-builder /workspace/bin/auth-fasthttp /app/auth-fasthttp
COPY healthcheck/dist/healthcheck /app/healthcheck
COPY gin/certs /app/certs

EXPOSE 8082

USER nonroot:nonroot

CMD ["/app/auth-fasthttp"]
