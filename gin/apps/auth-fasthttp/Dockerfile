# ==============================================================================
# Auth Go FastHTTP - High-Throughput Zero-Copy Token Validation Microservice
# Multi-stage Dockerfile: Builds Go FastHTTP auth validator into lean distroless runtime
# ==============================================================================

# Stage 1: Build Go FastHTTP Auth Validator Server binary
FROM dhi.io/golang:1.27.5 AS go-builder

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
  CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -tags nomsgpack -trimpath -ldflags="-s -w" -o /workspace/bin/auth-fasthttp .


# Stage 2: Ultra-lean Scratch Runtime
FROM scratch AS runtime

ENV TZ=Asia/Jakarta \
  PORT=8082 \
  JWT_ACCESS_PUBLIC_KEY_PATH=/app/certs/jwt_access_public.pem \
  GOGC=100 \
  GOMEMLIMIT=128MiB

WORKDIR /app
USER 65532:65532

# Copy zoneinfo, binary, healthcheck, and certs from go-builder
COPY --from=go-builder /usr/share/zoneinfo/Asia/Jakarta /usr/share/zoneinfo/Asia/Jakarta
COPY --from=go-builder --chown=65532:65532 /workspace/bin/auth-fasthttp /app/auth-fasthttp
COPY --chown=65532:65532 healthcheck/dist/healthcheck /app/healthcheck
COPY --chown=65532:65532 gin/certs /app/certs

EXPOSE 8082

CMD ["/app/auth-fasthttp"]
