# Stage 1: Build & Compile
FROM golang:1.27.2-alpine3.24 AS builder

WORKDIR /workspace

# Install Python & OCR tools needed for PDF quotation parsing
RUN (sed -i 's/dl-cdn.alpinelinux.org/dl-4.alpinelinux.org/g' /etc/apk/repositories || true) && \
    apk add --no-cache python3 py3-pip py3-pillow py3-cryptography py3-cffi tesseract-ocr tesseract-ocr-data-eng && \
    pip install --no-cache-dir --break-system-packages pdfplumber pytesseract pypdfium2

# RUN apk update && apk upgrade --no-cache pcre2 expat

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

# Build static healthcheck tool for distroless/container compatibility
WORKDIR /workspace
RUN echo 'package main; import ("net/http"; "os"); func main() { url := "http://127.0.0.1:8080/api/ping"; if len(os.Args) > 1 { url = os.Args[1] }; resp, err := http.Get(url); if err != nil || resp.StatusCode >= 400 { if resp != nil && resp.StatusCode == 404 { resp2, err2 := http.Get("http://127.0.0.1:8080/api/ping"); if err2 == nil && resp2.StatusCode < 400 { os.Exit(0) } }; os.Exit(1) }; os.Exit(0) }' > /workspace/healthcheck.go && \
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-w -s" -o /workspace/bin/healthcheck /workspace/healthcheck.go


# ==============================================================================
# DISTROLESS RUNTIMES (NO PYTHON3, ULTRA-LEAN & SECURE VIA gcr.io/distroless/static-debian12)
# ==============================================================================

# Stage 2: Server Runtime (Distroless Static Debian 12 without Python3)
FROM gcr.io/distroless/static-debian12 AS server-runtime

ENV TZ=Asia/Jakarta

WORKDIR /app
USER nonroot:nonroot

COPY --from=builder /workspace/bin/server /app/server
COPY --from=builder /workspace/bin/healthcheck /app/healthcheck
COPY --chown=nonroot:nonroot gin/certs /app/certs

EXPOSE 8080

CMD ["/app/server"]

# Stage 3: Auth Runtime (Distroless Static Debian 12 without Python3)
FROM gcr.io/distroless/static-debian12 AS auth-runtime

ENV TZ=Asia/Jakarta

WORKDIR /app
USER nonroot:nonroot

COPY --from=builder /workspace/bin/auth /app/auth
COPY --from=builder /workspace/bin/healthcheck /app/healthcheck
COPY --chown=nonroot:nonroot gin/certs /app/certs

EXPOSE 8080 50051

CMD ["/app/auth"]

# Stage 3b: Auth FastHTTP Runtime (Distroless Static Debian 12 without Python3)
FROM gcr.io/distroless/static-debian12 AS auth-fasthttp-runtime

ENV TZ=Asia/Jakarta \
    PORT=8082 \
    JWT_ACCESS_PUBLIC_KEY_PATH=/app/certs/jwt_access_public.pem \
    GOGC=100 \
    GOMEMLIMIT=128MiB

WORKDIR /app

USER nonroot:nonroot

COPY --from=builder /workspace/bin/auth-fasthttp /app/auth-fasthttp
COPY --from=builder /workspace/bin/healthcheck /app/healthcheck
COPY --chown=nonroot:nonroot gin/certs /app/certs

EXPOSE 8082

CMD ["/app/auth-fasthttp"]

# Stage 4: SPA Runtime (Alpine 3.20)
FROM alpine:3.20 AS spa-runtime

RUN apk add --no-cache ca-certificates tzdata

ENV TZ=Asia/Jakarta \
    PORT=80 \
    STATIC_DIR=/app/dist \
    COMPRESSED=auto

WORKDIR /app
USER nonroot:nonroot

USER nonroot:nonroot

COPY --from=builder /workspace/bin/spa /app/spa

EXPOSE 80

CMD ["/app/spa"]

# Stage 5: SPA FastHTTP Runtime (Alpine 3.20)
FROM alpine:3.20 AS spa-fasthttp-runtime

RUN apk add --no-cache ca-certificates tzdata

ENV TZ=Asia/Jakarta \
    PORT=80 \
    STATIC_DIR=/app/dist \
    COMPRESSED=auto

WORKDIR /app
USER nonroot:nonroot

USER nonroot:nonroot

COPY --from=builder /workspace/bin/spa-fasthttp /app/spa-fasthttp

EXPOSE 80

CMD ["/app/spa-fasthttp"]

# ==============================================================================
# ALPINE RUNTIMES (WITH PYTHON3 & OCR TOOLS VIA alpine:3.20)
# ==============================================================================

# Stage 4: Server Runtime with Python3 (Alpine 3.20 + Python3 + Tesseract OCR)
FROM alpine:3.20 AS server-runtime-py

RUN (sed -i 's/dl-cdn.alpinelinux.org/dl-4.alpinelinux.org/g' /etc/apk/repositories || true) && \
    apk add --no-cache ca-certificates tzdata python3 py3-pip py3-pillow py3-cryptography py3-cffi tesseract-ocr tesseract-ocr-data-eng && \
    pip install --no-cache-dir --break-system-packages pdfplumber pytesseract pypdfium2

ENV TZ=Asia/Jakarta

WORKDIR /app
USER nonroot:nonroot

# Copy binary, certs and python scripts from builder
COPY --from=builder /workspace/bin/server /app/server
COPY --from=builder /workspace/bin/healthcheck /app/healthcheck
COPY --chown=nonroot:nonroot gin/certs /app/certs
COPY python /app/python

EXPOSE 8080

CMD ["/app/server"]

# Stage 5: Auth Runtime with Python3 (Alpine 3.20 + Python3)
FROM alpine:3.20 AS auth-runtime-py

RUN apk add --no-cache ca-certificates tzdata python3

ENV TZ=Asia/Jakarta

WORKDIR /app
USER nonroot:nonroot

# Copy binary and certs from builder
COPY --from=builder /workspace/bin/auth /app/auth
COPY --from=builder /workspace/bin/healthcheck /app/healthcheck
COPY --chown=nonroot:nonroot gin/certs /app/certs

EXPOSE 8080 50051

CMD ["/app/auth"]

# Alias runtime to server-runtime for backwards compatibility
FROM server-runtime AS runtime
