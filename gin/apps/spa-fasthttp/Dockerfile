ARG BINARY_SOURCE=dist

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
ARG VITE_API_BASE_URL=
ENV VITE_APP_VERSION=$APP_VERSION
ENV VITE_API_BASE_URL=$VITE_API_BASE_URL
RUN npm run build

# Stage 2a: In-container fallback builder (used when BINARY_SOURCE=builder)
FROM golang:1.27.4-alpine3.23 AS go-source-builder

WORKDIR /workspace/apps/spa-fasthttp

# Copy only spa-fasthttp module files
COPY gin/apps/spa-fasthttp ./

RUN --mount=type=cache,target=/go/pkg/mod \
  --mount=type=cache,target=/root/.cache/go-build \
  CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOWORK=off go build -ldflags="-w -s" -o /workspace/bin/spa-fasthttp .

# Stage 2b: Pre-compiled binary stage (default: ultra-fast via go-compiler-cache & go-modules-cache)
FROM scratch AS go-source-dist
COPY gin/dist/spa-fasthttp /workspace/bin/spa-fasthttp

# Stage 2: Selected builder stage
ARG BINARY_SOURCE=dist
FROM go-source-${BINARY_SOURCE} AS go-builder


# Stage 3: Ultra-lean Production Runtime
FROM gcr.io/distroless/static-debian13 AS runtime

ENV TZ=Asia/Jakarta \
  PORT=80 \
  STATIC_DIR=/app/dist \
  COMPRESSED=auto \
  GOGC=100 \
  GOMEMLIMIT=256MiB

WORKDIR /app

# Copy binary and healthcheck from go-builder
COPY --from=go-builder /workspace/bin/spa-fasthttp /app/spa-fasthttp
COPY healthcheck/dist/healthcheck /app/healthcheck

# Copy compiled Vue static assets from vue-builder
COPY --from=vue-builder /app/dist /app/dist

EXPOSE 80

USER nonroot:nonroot

CMD ["/app/spa-fasthttp"]
