# ==============================================================================
# SPA Go FastHTTP - High-Throughput Zero-Copy Static Asset & SPA Server
# Multi-stage Dockerfile: Builds Vue Vite assets & Go FastHTTP SPA into lean runtime
# ==============================================================================

# Stage 1: Build Vue Vite assets
FROM node:22-alpine AS vue-builder

WORKDIR /app

# Install dependencies with caching
COPY vue/package*.json ./
RUN npm ci

# Copy Vue source and build production bundle
COPY vue/ ./
ARG APP_VERSION=1.0.0
ENV VITE_APP_VERSION=$APP_VERSION
RUN npm run build

# Stage 2: Build Go FastHTTP SPA Server binary
FROM golang:1.27.2-alpine3.24 AS go-builder

WORKDIR /workspace/apps/spa-fasthttp

# Copy only spa-fasthttp module files
COPY gin/apps/spa-fasthttp ./

RUN --mount=type=cache,target=/go/pkg/mod \
  --mount=type=cache,target=/root/.cache/go-build \
  CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOWORK=off go build -ldflags="-w -s" -o /workspace/bin/spa-fasthttp .

# Stage 3: Ultra-lean Production Runtime
FROM gcr.io/distroless/static-debian12 AS runtime

ENV TZ=Asia/Jakarta \
  PORT=80 \
  STATIC_DIR=/app/dist \
  COMPRESSED=auto \
  GOGC=100 \
  GOMEMLIMIT=256MiB

WORKDIR /app

# Copy binary from go-builder
COPY --from=go-builder /workspace/bin/spa-fasthttp /app/spa-fasthttp

# Copy compiled Vue static assets from vue-builder
COPY --from=vue-builder /app/dist /app/dist

EXPOSE 80

USER nonroot:nonroot

# WAJIB: Karena Distroless tidak punya shell (/bin/sh)
# ENTRYPOINT ["/app/spa-fasthttp"]

HEALTHCHECK --interval=10s --timeout=3s --retries=3 \
  CMD wget --no-verbose --tries=1 --spider http://127.0.0.1:80/healthz || exit 1

CMD ["/app/spa-fasthttp"]
