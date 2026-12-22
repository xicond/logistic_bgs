# Blue/Green Microservices Deployment with Docker Swarm

This directory contains the production-grade deployment infrastructure for **Logistic BGS** utilizing **Docker Swarm**, **HAProxy Gateway Traffic Routing**, and dual-pool **Blue/Green zero-downtime rollouts**.

---

## 1. Architecture Overview

```
                      External Reverse Proxy / Client (Port 80)
                         (HTTP/1.1 or Cleartext HTTP/2 h2c)
                                     │
                                     ▼
                      ┌──────────────────────────────┐
                      │    HAProxy Gateway Router    │
                      │  (Docker Swarm: bgs_gateway) │
                      │         Port 80 Only         │
                      └──────────────┬───────────────┘
                                     │
                                     ▼ (Lua subrequest pre-auth)
                      ┌──────────────────────────────┐
                      │   Auth-FastHTTP Guard Layer  │
                      │  (bgs_blue_auth-fasthttp /   │
                      │   bgs_green_auth-fasthttp)   │
                      │  RS256 + Redis JWT + RBAC    │
                      └──────────────┬───────────────┘
                                     │ (X-User-Id, X-User-Role, X-User-Name)
         ┌───────────────────────────┴───────────────────────────┐
         │ Header: X-Client-Version = 1.x                        │ Header: X-Client-Version = 2.x
         │ (or Default when active_pool=blue)                    │ (or Default when active_pool=green)
         ▼                                                       ▼
┌───────────────────────────────┐                       ┌───────────────────────────────┐
│       BLUE STACK (v1.x)       │                       │      GREEN STACK (v2.x)       │
│  Stack Name: bgs_blue         │                       │  Stack Name: bgs_green        │
├───────────────────────────────┤                       ├───────────────────────────────┤
│ • bgs_blue_auth    (replicas) │                       │ • bgs_green_auth   (replicas) │
│ • bgs_blue_server  (replicas) │                       │ • bgs_green_server (replicas) │
│ • bgs_blue_client  (replicas) │                       │ • bgs_green_client (replicas) │
└──────────────┬────────────────┘                       └──────────────┬────────────────┘
               │                                                       │
               └───────────────────────┬───────────────────────────────┘
                                       │
                                       ▼
                      ┌──────────────────────────────┐
                      │     INFRASTRUCTURE STACK     │
                      │  (Docker Swarm: bgs_infra)   │
                      ├──────────────────────────────┤
                      │ • postgres (19-alpine)       │
                      │ • redis    (8-alpine)        │
                      │ • worker   (asynq & crawler) │
                      │ • overlay: bgs-net           │
                      └──────────────────────────────┘
```

### Microservices Split

1. **Auth-FastHTTP Service (`auth-fasthttp`)**: Ultra-fast zero-copy pre-authentication & RBAC edge guard invoked by HAProxy (`be_auth_fast_blue` / `be_auth_fast_green`) before routing to colored services, verifying JWT via Redis cache or RS256 public key and injecting `X-User-Id`, `X-User-Role`, and `X-User-Name`.
2. **Auth Service (`auth`)**: Dedicated Go Gin microservice handling JWT creation, tokens, profile updates, login rate limiting, and gRPC token validation (`:50051`).
3. **Server Service (`server`)**: Core Go Gin microservice handling quotations, proformas, clients, and role-based access control (RBAC).
4. **Client Service (`client`)**: Vue 3 TypeScript PWA & SPA served with Brotli/Gzip, offline Service Worker handling, and client-version state preservation.
5. **Gateway Router (`gateway`)**: High-performance HAProxy 2.8 LTS reverse proxy on **Port 80 only** supporting **h2c** (cleartext HTTP/2) and automatic fallback to **HTTP/1.1** when fronted by another reverse proxy (Cloudflare, Traefik, AWS ALB, Nginx).
6. **Shared Infra (`infra`)**: High-throughput PostgreSQL with write-ahead log optimizations, Redis caching singleton, and Asynq background task worker (`worker` with Asynqmon Web UI on port `:8088`).

---

## 2. Versioning & Routing Strategy

### A. Version Definitions

- **Vue Client (PWA/SPA)**: Defined in `vue/package.json` (`"version": "1.0.0"`). Automatically injected into build artifacts via Vite define (`__APP_VERSION__`).
- **Gin Microservices**: Defined as `const AppVersion = "1.0.0"` in `apps/server/main.go` and `apps/auth/main.go`. Exposed on all HTTP responses via `X-Server-Version` header.

### B. Header & Cookie Inspection Matrix

The HAProxy Gateway evaluates requests using the following precedence:

| Condition / Header | Target Pool | Microservice Targets |
| :--- | :--- | :--- |
| `X-Client-Version: 1.x.x` | **BLUE** | `bgs_blue_auth-fasthttp`, `bgs_blue_auth`, `bgs_blue_server`, `bgs_blue_client` |
| `X-Client-Version: 2.x.x` | **GREEN** | `bgs_green_auth-fasthttp`, `bgs_green_auth`, `bgs_green_server`, `bgs_green_client` |
| Cookie `client_version=1.x.x` | **BLUE** | Preserves session pool during page reloads |
| Cookie `client_version=2.x.x` | **GREEN** | Preserves session pool during page reloads |
| *No Version Header/Cookie* | **ACTIVE POOL** | Routes to active default (`green`, `blue`, or canary split) |

### C. Seamless PWA / SPA Asset Fallback

When a new Green version is activated while existing users have the Blue SPA loaded, subsequent requests for cached chunk files (`/assets/*.js`) that do not exist on Green will automatically fall back to Blue via HAProxy `retry-on 404` and `backup` server directives. This completely eliminates `ChunkLoadError` disruptions.

---

## 3. Directory Structure

```
production/
├── .env.example                # Configuration template
├── docker-stack.infra.yml       # Swarm stack: Postgres + Redis + Overlay Network
├── docker-stack.gateway.yml     # Swarm stack: HAProxy Ingress Gateway (Port 80)
├── docker-stack.blue.yml        # Swarm stack: Blue Microservices (v1.0.0)
├── docker-stack.green.yml       # Swarm stack: Green Microservices (v2.0.0)
├── gateway/
│   ├── Dockerfile              # HAProxy 2.8 LTS Alpine
│   ├── haproxy.cfg             # HAProxy configuration (h2c, gRPC proto h2, REST)
│   ├── entrypoint.sh           # Safe startup initializing dynamic maps
│   └── maps/
│       ├── active_pool.map     # Dynamic active pool selector (green, blue, split)
│       └── canary.map          # Sticky client hash distribution (0-100)
├── scripts/
│   ├── init-swarm.sh           # Initialize Swarm & overlay network
│   ├── build-images.sh         # Build and tag microservice images
│   ├── deploy-infra.sh         # Deploy Postgres & Redis
│   ├── deploy-gateway.sh       # Deploy Gateway router
│   ├── deploy-color.sh         # Deploy Blue or Green stack
│   ├── switch-traffic.sh       # Switch active pool (green/blue/split)
│   ├── rollback.sh             # Instant emergency rollback
│   └── status.sh               # Show Swarm health and active pool
├── deploy.sh                   # Main CLI orchestration tool
├── release.sh                  # Automated build, push, and staging -> production release wrapper
├── Makefile                    # Make targets for zero-friction operations
└── README.md                   # This documentation
```

---

## 4. Quickstart: Step-by-Step Deployment

### Fast Path: One-Command Release (`release.sh`)

For routine releases that build, push, and sequentially roll out to **Staging** (`production/env/staging/.env`) and **Production** (`production/env/production/.env`) with automatic `/api/ping` verification, use `release.sh`:

```bash
# Default: build, push, and deploy 'server' (v0.0.0.1, pool=blue)
./production/release.sh

# Release multiple colored microservices together
./production/release.sh auth auth-fasthttp server

# Release non-color services (automatically uses 'latest' tag and infra/gateway scripts)
./production/release.sh worker gateway

# Mix colored and non-colored services in one run
./production/release.sh server worker gateway

# Skip build & push (deploy existing registry or Docker Hub images / updated configs directly)
./production/release.sh --deploy-only gateway
./production/release.sh --deploy-only postgres

# Config-only update (auto-bumps Swarm config version once, skips build/push, swaps config on Staging & Production)
./production/release.sh loki --update-config
./production/release.sh gateway --update-config

# Single-environment config-only update via deploy.sh (auto-bumps Swarm config version + swaps config on target service)
./production/deploy.sh infra loki --update-config
./production/deploy.sh gateway --update-config

# Custom version or pool color
VERSION=0.0.0.2 COLOR=green ./production/release.sh server
```

**How `release.sh` routes services:**

- **Colored services** (`auth`, `auth-fasthttp`, `server`, `client`): builds/pushes `VERSION` (default `0.0.0.1`) and deploys via `deploy.sh <color> <version> <service> <registry>`.
- **Non-color infra services** (`worker`, `postgres`, `redis`, `loki`, `grafana`, `infra`): `worker` builds/pushes `VERSION_WORKER` (default `latest`); all individual infra services update via `deploy.sh infra <service>` (`docker service update` when already running).
- **Gateway** (`gateway`): builds/pushes `VERSION_GATEWAY` (default `latest`) and deploys via `deploy.sh gateway <registry>`.
- **Flags & Overrides**: `--deploy-only` (or `DEPLOY_ONLY=true`), `--update-config` (for `loki` and `gateway`: bumps `loki_config_vN` / `gateway_haproxy_cfg_vN` via `scripts/bump-config.sh` and swaps the Swarm config via `docker service update --config-rm/--config-add`), `DOCKER_BUILD_CONTEXT` / `DOCKER_PUSH_CONTEXT` (default `desktop-linux`), `IMAGE_REGISTRY` (default `registry.brinks.co.id/bgs-billing`).

---

### Step 1: Initialize Swarm Cluster & Configuration

```bash
cd production
./deploy.sh init
cp .env.example .env
# Adjust passwords and secrets in .env as needed
```

### Step 2: Build Version 1.0.0 Images

```bash
./deploy.sh build 1.0.0
```

### Step 3: Deploy Shared Infrastructure

```bash
./deploy.sh infra
# Atau deploy/update langsung via Docker Stack (sertakan --with-registry-auth untuk private registry worker):
docker stack deploy --with-registry-auth -c docker-stack.infra.yml bgs_infra
```

### Step 4: Deploy Blue Stack (v1.0.0)

```bash
./deploy.sh blue 1.0.0
```

### Step 5: Deploy Gateway Router & Direct Traffic to Blue

```bash
./deploy.sh gateway
./deploy.sh switch blue
```

At this point, 100% of public traffic routes to the **Blue** stack.

---

## 5. Zero-Downtime Green Rollout (v2.0.0)

When releasing a new version:

### 1. Build Version 2.0.0 Images

```bash
./deploy.sh build 2.0.0
```

### 2. Deploy Green Stack Alongside Blue

```bash
./deploy.sh green 2.0.0
```

*Note: Public users are still completely on Blue. Green is running concurrently.*

### 3. Verify Green Stack Before Switching Traffic

Test Green internally or using the version header:

```bash
# Test Ping endpoint directed to Green
curl -i -H "X-Client-Version: 2.0.0" http://localhost/api/ping

# Check response headers:
# X-Served-By-Pool: green
# X-Server-Version: 2.0.0
```

### 4. Optional: Canary 50/50 Traffic Transition

To ramp up traffic progressively:

```bash
./deploy.sh switch split
```

50% of traffic without an explicit version header will route to Green, while 50% routes to Blue.

### 5. Final Switch: 100% Traffic to Green

```bash
./deploy.sh switch green
```

The gateway hot-reloads HAProxy instantly via master-worker mode (`kill -USR2 1`) without dropping open connections.

### 6. Emergency Rollback (If Needed)

If any anomaly is detected on Green:

```bash
./deploy.sh rollback
# Or explicitly:
./deploy.sh switch blue
```

Traffic instantly reverts to Blue with zero downtime.

---

## 6. Verification and Inspection Commands

### Check Deployment Health & Active Pool

```bash
./deploy.sh status
```

### Direct Verification via curl

```bash
# 1. Standard request (routes to configured ACTIVE_POOL)
curl -sI http://localhost/api/ping | grep -E "X-Served-By-Pool|X-Server-Version"

# 2. Force request to Blue pool
curl -sI -H "X-Client-Version: 1.0.0" http://localhost/api/ping | grep -E "X-Served-By-Pool|X-Server-Version"

# 3. Force request to Green pool
curl -sI -H "X-Client-Version: 2.0.0" http://localhost/api/ping | grep -E "X-Served-By-Pool|X-Server-Version"
```

---

## 7. Port 80, h2c, and Reverse Proxy Fallback Support

The Gateway is configured for **Port 80 only**:

### Protocols & Transport

| Protocol | Transport | Port | Destination | Notes |
| :--- | :--- | :--- | :--- | :--- |
| **HTTP/1.1** | TCP | `80` | Client / APIs | Standard HTTP/1.1 reverse proxy fallback |
| **HTTP/2 Cleartext (`h2c`)** | TCP | `80` | Client / APIs / gRPC | Cleartext HTTP/2 prior knowledge (`PRI * HTTP/2.0...`) |
| **gRPC (`/v1.AuthService/`)** | HTTP/2 Cleartext | `80` | `bgs_auth_<pool>:50051` | Upstream uses `proto h2` for native gRPC |

### Fronting by Another Reverse Proxy

If another reverse proxy is deployed in front of HAProxy (e.g., Cloudflare, Traefik, AWS ALB, Nginx with TLS termination):

- If the upstream reverse proxy connects using **HTTP/1.1**, HAProxy accepts and parses it as HTTP/1.1.
- If the upstream reverse proxy connects using **cleartext HTTP/2 (h2c)**, HAProxy auto-detects the HTTP/2 connection preface and communicates over HTTP/2.
- HAProxy forwards `X-Forwarded-For`, `X-Forwarded-Proto`, and `Host` headers to downstream microservices.

### Testing h2c & HTTP/1.1 Locally

#### Test Standard HTTP/1.1

```bash
curl -i http://localhost/gateway-healthz
# Returns: HTTP/1.1 200 OK
```

#### Test Cleartext HTTP/2 (h2c)

```bash
curl -i --http2-prior-knowledge http://localhost/gateway-healthz
# Returns: HTTP/2 200
```

---

## 8. Troubleshooting Guide

Saat melakukan deployment (`./deploy.sh blue`, `green`, `gateway`, atau `infra`), Anda dapat memantau status swarm service menggunakan:

```bash
./deploy.sh status
# atau
docker service ls
```

### Masalah 1: Replicas Tertahan di `0/1`, `0/2`, atau `Pending`

Contoh tampilan di `docker service ls`:

```text
ID             NAME                 MODE         REPLICAS   IMAGE
j2w0qtclv73t   bgs_prod_blue_auth   replicated   0/1        registry.brinks.co.id/bgs-billing/auth:0.0.1
```

#### Langkah 1: Cek Alasan Task Gagal / Pending (`docker service ps`)

Jalankan perintah ini menggunakan Service ID atau Service Name dengan flag `--no-trunc` agar pesan error tidak terpotong:

```bash
# Menggunakan ID service:
docker service ps j2w0qtclv73t --no-trunc

# Atau menggunakan nama service:
docker service ps bgs_prod_blue_auth --no-trunc
```

Perhatikan kolom **`CURRENT STATE`** dan **`ERROR`**:

- **`"no suitable node (insufficient resources on 1 node)"`**:
  Host kehabisan RAM atau CPU reservation. Cek alokasi resources di `docker-stack.blue.yml` atau gunakan perintah `docker node inspect self --pretty` untuk melihat kapasitas node.
- **`"starting container failed: ... connection refused"` atau `"containerd/shim failure"`**:
  Container crash saat bootstrap. Periksa logs container di bawah ini.
- **`"invalid mount config ... config not found"`**:
  Docker Swarm Config (misal certs `.pem` atau map HAProxy) belum terbuat atau path file salah.

#### Langkah 2: Cek Logs Container / Microservice (`docker service logs`)

Untuk melihat log error spesifik aplikasi (misal DB connection failure, panic, port bentrok):

```bash
# 100 baris log terakhir:
docker service logs --tail 100 j2w0qtclv73t

# Atau follow log secara realtime:
docker service logs -f bgs_prod_blue_auth
```

---

### Masalah 2: Error Database Connection / DNS Resolver (`no such host`)

Contoh log error:

```text
failed to connect to `user=... host=postgres`: lookup postgres on 127.0.0.11:53: no such host
```

**Penyebab & Solusi:**

1. **Network Overlay Belum Terhubung:**
   Pastikan service terhubung ke overlay network yang sama (`SWARM_NETWORK` di `.env`):

   ```bash
   docker network ls --filter "driver=overlay"
   ```

2. **Postgres Service Belum Berjalan:**
   Pastikan stack infrastruktur sudah aktif:

   ```bash
   ./deploy.sh infra
   # Atau deploy/update langsung via Docker Stack:
   docker stack deploy --with-registry-auth -c docker-stack.infra.yml bgs_infra
   docker service ls --filter "name=postgres"
   ```

---

### Masalah 3: Image Baru Tidak Ter-update (Stale Image Tag)

Jika Anda push update image dengan tag yang sama (misal `0.0.1` atau `latest`), Docker Swarm secara default mungkin tidak menarik layer baru jika image lokal sudah ada.

**Solusi:**
Deploy ulang dengan flag `--force` & resolve-image:

```bash
# Deploy per service:
./deploy.sh blue 0.0.1 auth

# Atau paksa update langsung ke Swarm service:
docker service update --force --with-registry-auth --image registry.brinks.co.id/bgs-billing/auth:0.0.1 bgs_prod_blue_auth
```

---

### Masalah 4: Cek Konfigurasi dan Status Task Detail

```bash
# 1. Cek detail konfigurasi service (environment variables, mounts, limits):
docker service inspect --pretty bgs_prod_blue_auth

# 2. Cek task container aktif di node saat ini:
docker ps --filter "name=bgs_prod_blue_auth"

# 3. Masuk ke dalam container yang sedang berjalan untuk debug langsung:
docker exec -it <CONTAINER_ID> sh
```

---

### Masalah 5: Changing or Update yml / Scaling Service Mengikuti .env

Jika Anda memperbarui konfigurasi di file `.env` (misalnya replika `REPLICAS_LOKI=1`) atau mengubah spec pada file compose stack:

```bash
# 1. Update/scale stack infrastruktur (Postgres, Redis, Loki, Grafana) mengikuti nilai .env:
# Catatan: 'docker stack deploy' bawaan Docker Swarm TIDAK membaca file .env secara otomatis.
# Gunakan pipe compose config atau source .env agar variabel (seperti REPLICAS_GRAFANA=0) terbaca:
docker compose -f docker-stack.infra.yml config | docker stack deploy -c - bgs_infra
# Atau: set -a && source .env && set +a && docker stack deploy --with-registry-auth -c docker-stack.infra.yml bgs_infra
# Atau gunakan: ./deploy.sh infra

# 2. Update stack microservice (Blue):
./deploy.sh blue 0.0.1

# 3. Command ini hanya eksekusi docker service update --image ...
./deploy.sh blue 0.0.1 auth
```
