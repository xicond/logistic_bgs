ARG BINARY_SOURCE=dist

# Base asset stage for scratch runtimes (tzdata, ca-certificates, /tmp) without triggering Go builds when BINARY_SOURCE=dist
FROM dhi.io/golang:1.27.5 AS scratch-assets
RUN mkdir -p /tmp/empty-dir && chmod 1777 /tmp/empty-dir

# Stage 1a: In-container fallback builder (used if BINARY_SOURCE=builder)
FROM scratch-assets AS source-builder

WORKDIR /workspace

ENV GOPROXY=https://goproxy.io,https://proxy.golang.org,direct

# Go builder stage only compiles Go binaries

# Copy Go workspace files
COPY gin/go.work ./
COPY gin/go.work.sum* ./
COPY gin/pkg ./pkg
COPY gin/apps ./apps
COPY gin/e2e ./e2e
COPY gin/certs ./certs
COPY python /workspace/python

# Build Server binary
WORKDIR /workspace/apps/server
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -tags nomsgpack -trimpath -ldflags="-s -w" -o /workspace/bin/server .

# Build Auth binary
WORKDIR /workspace/apps/auth
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -tags nomsgpack -trimpath -ldflags="-s -w" -o /workspace/bin/auth .

# Build Auth FastHTTP binary
WORKDIR /workspace/apps/auth-fasthttp
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -tags nomsgpack -trimpath -ldflags="-s -w" -o /workspace/bin/auth-fasthttp .

# Build Worker binary
WORKDIR /workspace/apps/worker
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -tags nomsgpack -trimpath -ldflags="-s -w" -o /workspace/bin/worker .

# Stage 1b: Pre-compiled binaries per-service (ultra-fast via go-compiler-cache & go-modules-cache)
FROM scratch AS source-dist-server
COPY gin/dist/server /workspace/bin/server

FROM scratch AS source-dist-auth
COPY gin/dist/auth /workspace/bin/auth

FROM scratch AS source-dist-auth-fasthttp
COPY gin/dist/auth-fasthttp /workspace/bin/auth-fasthttp

FROM scratch AS source-dist-worker
COPY gin/dist/worker /workspace/bin/worker

# In-container builders per-service for BINARY_SOURCE=builder
FROM source-builder AS source-builder-server
FROM source-builder AS source-builder-auth
FROM source-builder AS source-builder-auth-fasthttp
FROM source-builder AS source-builder-worker

# Server Runtime builder selection
FROM source-${BINARY_SOURCE}-server AS builder-server
FROM source-${BINARY_SOURCE}-auth AS builder-auth
FROM source-${BINARY_SOURCE}-auth-fasthttp AS builder-auth-fasthttp
FROM source-${BINARY_SOURCE}-worker AS builder-worker




# ==============================================================================
# SCRATCH RUNTIMES (NO PYTHON3, ZERO OS OVERHEAD VIA FROM scratch)
# ==============================================================================

# Stage 2: Server Runtime (Scratch with Asia/Jakarta tzdata, CA certs, and writable /tmp)
FROM scratch AS server-runtime

ENV TZ=Asia/Jakarta

WORKDIR /app
USER 65532:65532

COPY --from=scratch-assets --chown=65532:65532 /tmp/empty-dir /tmp
COPY --from=scratch-assets /usr/share/zoneinfo/Asia/Jakarta /usr/share/zoneinfo/Asia/Jakarta
COPY --from=scratch-assets /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=builder-server --chown=65532:65532 /workspace/bin/server /app/server
COPY --chown=65532:65532 healthcheck/dist/healthcheck /app/healthcheck
COPY --chown=65532:65532 gin/certs /app/certs

EXPOSE 8080

CMD ["/app/server"]

# Stage 3: Auth Runtime (Scratch with Asia/Jakarta tzdata)
FROM scratch AS auth-runtime

ENV TZ=Asia/Jakarta

WORKDIR /app
USER 65532:65532

COPY --from=scratch-assets /usr/share/zoneinfo/Asia/Jakarta /usr/share/zoneinfo/Asia/Jakarta
COPY --from=builder-auth --chown=65532:65532 /workspace/bin/auth /app/auth
COPY --chown=65532:65532 healthcheck/dist/healthcheck /app/healthcheck
COPY --chown=65532:65532 gin/certs /app/certs

EXPOSE 8080 50051

CMD ["/app/auth"]

# Stage 3b: Auth FastHTTP Runtime (Scratch with Asia/Jakarta tzdata)
FROM scratch AS auth-fasthttp-runtime

ENV TZ=Asia/Jakarta \
    PORT=8082 \
    JWT_ACCESS_PUBLIC_KEY_PATH=/app/certs/jwt_access_public.pem \
    GOGC=100 \
    GOMEMLIMIT=128MiB

WORKDIR /app
USER 65532:65532

COPY --from=scratch-assets /usr/share/zoneinfo/Asia/Jakarta /usr/share/zoneinfo/Asia/Jakarta
COPY --from=builder-auth-fasthttp --chown=65532:65532 /workspace/bin/auth-fasthttp /app/auth-fasthttp
COPY --chown=65532:65532 healthcheck/dist/healthcheck /app/healthcheck
COPY --chown=65532:65532 gin/certs /app/certs

EXPOSE 8082

CMD ["/app/auth-fasthttp"]

# Stage 3c: Worker Runtime (Scratch with Asia/Jakarta tzdata and CA certs)
FROM scratch AS worker-runtime

ENV TZ=Asia/Jakarta \
    ASYNCQMON_PORT=8088

WORKDIR /app
USER 65532:65532

COPY --from=scratch-assets /usr/share/zoneinfo/Asia/Jakarta /usr/share/zoneinfo/Asia/Jakarta
COPY --from=scratch-assets /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=builder-worker --chown=65532:65532 /workspace/bin/worker /app/worker
COPY --chown=65532:65532 healthcheck/dist/healthcheck /app/healthcheck

EXPOSE 8088

CMD ["/app/worker"]

# ==============================================================================
# ALPINE RUNTIMES (WITH PYTHON3 & OCR TOOLS VIA alpine:3.24)
# ==============================================================================

# Stage 4: Server Runtime with Python3 (Alpine 3.24 + Python3 + Tesseract OCR)
FROM alpine:3.24 AS server-runtime-py

RUN (sed -i 's/dl-cdn.alpinelinux.org/dl-4.alpinelinux.org/g' /etc/apk/repositories || true) && \
    apk add --no-cache ca-certificates tzdata python3 py3-pip py3-pillow py3-cryptography py3-cffi tesseract-ocr tesseract-ocr-data-eng && \
    pip install --no-cache-dir --break-system-packages pdfplumber pytesseract pypdfium2

ENV TZ=Asia/Jakarta

WORKDIR /app
USER nonroot:nonroot

# Copy binary, certs and python scripts from builder
COPY --from=builder-server /workspace/bin/server /app/server
COPY healthcheck/dist/healthcheck /app/healthcheck
COPY --chown=nonroot:nonroot gin/certs /app/certs
COPY python /app/python

EXPOSE 8080

CMD ["/app/server"]

# Stage 5: Auth Runtime with Python3 (Alpine 3.24 + Python3)
FROM alpine:3.24 AS auth-runtime-py

RUN apk add --no-cache ca-certificates tzdata python3

ENV TZ=Asia/Jakarta

WORKDIR /app
USER nonroot:nonroot

# Copy binary and certs from builder
COPY --from=builder-auth /workspace/bin/auth /app/auth
COPY healthcheck/dist/healthcheck /app/healthcheck
COPY --chown=nonroot:nonroot gin/certs /app/certs

EXPOSE 8080 50051

CMD ["/app/auth"]

# Alias runtime to server-runtime for backwards compatibility
FROM server-runtime AS runtime
