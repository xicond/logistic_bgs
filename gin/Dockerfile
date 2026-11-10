ARG BINARY_SOURCE=dist

# Stage 1a: In-container fallback builder (used if BINARY_SOURCE=builder)
FROM golang:1.27.3-alpine3.24 AS source-builder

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
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-w -s" -o /workspace/bin/server .

# Build Auth binary
WORKDIR /workspace/apps/auth
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-w -s" -o /workspace/bin/auth .

# Build SPA binary
WORKDIR /workspace/apps/spa
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-w -s" -o /workspace/bin/spa .

# Build SPA FastHTTP binary
WORKDIR /workspace/apps/spa-fasthttp
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-w -s" -o /workspace/bin/spa-fasthttp .

# Build Auth FastHTTP binary
WORKDIR /workspace/apps/auth-fasthttp
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-w -s" -o /workspace/bin/auth-fasthttp .

# Build Worker binary
WORKDIR /workspace/apps/worker
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-w -s" -o /workspace/bin/worker .

# Stage 1b: Pre-compiled binaries per-service (ultra-fast via go-compiler-cache & go-modules-cache)
FROM scratch AS source-dist-server
COPY gin/dist/server /workspace/bin/server

FROM scratch AS source-dist-auth
COPY gin/dist/auth /workspace/bin/auth

FROM scratch AS source-dist-auth-fasthttp
COPY gin/dist/auth-fasthttp /workspace/bin/auth-fasthttp

FROM scratch AS source-dist-spa
COPY gin/dist/spa /workspace/bin/spa

FROM scratch AS source-dist-spa-fasthttp
COPY gin/dist/spa-fasthttp /workspace/bin/spa-fasthttp

FROM scratch AS source-dist-worker
COPY gin/dist/worker /workspace/bin/worker

# In-container builders per-service for BINARY_SOURCE=builder
FROM source-builder AS source-builder-server
FROM source-builder AS source-builder-auth
FROM source-builder AS source-builder-auth-fasthttp
FROM source-builder AS source-builder-spa
FROM source-builder AS source-builder-spa-fasthttp
FROM source-builder AS source-builder-worker

# Server Runtime builder selection
FROM source-${BINARY_SOURCE}-server AS builder-server
FROM source-${BINARY_SOURCE}-auth AS builder-auth
FROM source-${BINARY_SOURCE}-auth-fasthttp AS builder-auth-fasthttp
FROM source-${BINARY_SOURCE}-spa AS builder-spa
FROM source-${BINARY_SOURCE}-spa-fasthttp AS builder-spa-fasthttp
FROM source-${BINARY_SOURCE}-worker AS builder-worker




# ==============================================================================
# DISTROLESS RUNTIMES (NO PYTHON3, ULTRA-LEAN & SECURE VIA gcr.io/distroless/static-debian13)
# ==============================================================================

# Stage 2: Server Runtime (Distroless Static Debian 12 without Python3)
FROM gcr.io/distroless/static-debian13 AS server-runtime

ENV TZ=Asia/Jakarta

WORKDIR /app
USER nonroot:nonroot

COPY --from=builder-server /workspace/bin/server /app/server
COPY healthcheck/dist/healthcheck /app/healthcheck
COPY --chown=nonroot:nonroot gin/certs /app/certs

EXPOSE 8080

CMD ["/app/server"]

# Stage 3: Auth Runtime (Distroless Static Debian 12 without Python3)
FROM gcr.io/distroless/static-debian13 AS auth-runtime

ENV TZ=Asia/Jakarta

WORKDIR /app
USER nonroot:nonroot

COPY --from=builder-auth /workspace/bin/auth /app/auth
COPY healthcheck/dist/healthcheck /app/healthcheck
COPY --chown=nonroot:nonroot gin/certs /app/certs

EXPOSE 8080 50051

CMD ["/app/auth"]

# Stage 3b: Auth FastHTTP Runtime (Distroless Static Debian 12 without Python3)
FROM gcr.io/distroless/static-debian13 AS auth-fasthttp-runtime

ENV TZ=Asia/Jakarta \
    PORT=8082 \
    JWT_ACCESS_PUBLIC_KEY_PATH=/app/certs/jwt_access_public.pem \
    GOGC=100 \
    GOMEMLIMIT=128MiB

WORKDIR /app

USER nonroot:nonroot

COPY --from=builder-auth-fasthttp /workspace/bin/auth-fasthttp /app/auth-fasthttp
COPY healthcheck/dist/healthcheck /app/healthcheck
COPY --chown=nonroot:nonroot gin/certs /app/certs

EXPOSE 8082

CMD ["/app/auth-fasthttp"]

# Stage 3c: Worker Runtime (Distroless Static Debian 13)
FROM gcr.io/distroless/static-debian13 AS worker-runtime

ENV TZ=Asia/Jakarta \
    ASYNCQMON_PORT=8088

WORKDIR /app
USER nonroot:nonroot

COPY --from=builder-worker /workspace/bin/worker /app/worker
COPY healthcheck/dist/healthcheck /app/healthcheck

EXPOSE 8088

CMD ["/app/worker"]

# Stage 4: SPA Runtime (Alpine 3.20)
FROM alpine:3.24 AS spa-runtime

RUN apk add --no-cache ca-certificates tzdata

ENV TZ=Asia/Jakarta \
    PORT=80 \
    STATIC_DIR=/app/dist \
    COMPRESSED=auto

WORKDIR /app
USER nonroot:nonroot

USER nonroot:nonroot

COPY --from=builder-spa /workspace/bin/spa /app/spa

EXPOSE 80

CMD ["/app/spa"]

# Stage 5: SPA FastHTTP Runtime (Alpine 3.20)
FROM alpine:3.24 AS spa-fasthttp-runtime

RUN apk add --no-cache ca-certificates tzdata

ENV TZ=Asia/Jakarta \
    PORT=80 \
    STATIC_DIR=/app/dist \
    COMPRESSED=auto

WORKDIR /app
USER nonroot:nonroot

USER nonroot:nonroot

COPY --from=builder-spa-fasthttp /workspace/bin/spa-fasthttp /app/spa-fasthttp

EXPOSE 80

CMD ["/app/spa-fasthttp"]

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
