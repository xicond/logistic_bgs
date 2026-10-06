# Blue/Green Microservices Deployment with Docker Swarm

This directory contains the production-grade deployment infrastructure for **Logistic BGS** utilizing **Docker Swarm**, **Nginx Gateway Traffic Routing**, and dual-pool **Blue/Green zero-downtime rollouts**.

---

## 1. Architecture Overview

```
                      Internet / Browser / PWA Client
                                    │
                                    ▼
                     ┌──────────────────────────────┐
                     │     Nginx Gateway Router     │
                     │  (Docker Swarm: bgs_gateway) │
                     └──────────────┬───────────────┘
                                    │
         ┌──────────────────────────┴──────────────────────────┐
         │ Header: X-Client-Version = 1.x                      │ Header: X-Client-Version = 2.x
         │ (or Default when active_pool=blue)                  │ (or Default when active_pool=green)
         ▼                                                     ▼
┌──────────────────────────────┐                      ┌──────────────────────────────┐
│       BLUE STACK (v1.x)      │                      │      GREEN STACK (v2.x)      │
│  Stack Name: bgs_blue        │                      │  Stack Name: bgs_green       │
├──────────────────────────────┤                      ├──────────────────────────────┤
│ • bgs_auth_blue   (replicas) │                      │ • bgs_auth_green  (replicas) │
│ • bgs_server_blue (replicas) │                      │ • bgs_server_green(replicas) │
│ • bgs_client_blue (replicas) │                      │ • bgs_client_green(replicas) │
└──────────────┬───────────────┘                      └──────────────┬───────────────┘
               │                                                     │
               └──────────────────────┬──────────────────────────────┘
                                      │
                                      ▼
                     ┌──────────────────────────────┐
                     │     INFRASTRUCTURE STACK     │
                     │  (Docker Swarm: bgs_infra)   │
                     ├──────────────────────────────┤
                     │ • postgres (16-alpine)       │
                     │ • redis    (7-alpine)        │
                     │ • overlay: bgs-net           │
                     └──────────────────────────────┘
```

### Microservices Split
1. **Auth Service (`auth`)**: Dedicated Go Gin microservice handling JWT creation, tokens, profile updates, and login rate limiting.
2. **Server Service (`server`)**: Core Go Gin microservice handling quotations, proformas, clients, and role-based access control (RBAC).
3. **Client Service (`client`)**: Vue 3 TypeScript PWA & SPA served via optimized Nginx with Brotli/Gzip, offline Service Worker handling, and client-version state preservation.
4. **Gateway Router (`gateway`)**: High-performance reverse proxy that inspects `$http_x_client_version` and dynamically routes to the appropriate Blue or Green pool.
5. **Shared Infra (`infra`)**: High-throughput PostgreSQL with write-ahead log optimizations and Redis caching singleton.

---

## 2. Versioning & Routing Strategy

### A. Version Definitions
- **Vue Client (PWA/SPA)**: Defined in `vue/package.json` (`"version": "1.0.0"`). Automatically injected into build artifacts via Vite define (`__APP_VERSION__`).
- **Gin Microservices**: Defined as `const AppVersion = "1.0.0"` in `apps/server/main.go` and `apps/auth/main.go`. Exposed on all HTTP responses via `X-Server-Version` header.

### B. Header & Cookie Inspection Matrix
The Nginx Gateway evaluates requests using the following precedence:

| Condition / Header | Target Pool | Microservice Targets |
| :--- | :--- | :--- |
| `X-Client-Version: 1.x.x` | **BLUE** | `bgs_auth_blue`, `bgs_server_blue`, `bgs_client_blue` |
| `X-Client-Version: 2.x.x` | **GREEN** | `bgs_auth_green`, `bgs_server_green`, `bgs_client_green` |
| Cookie `client_version=1.x.x` | **BLUE** | Preserves session pool during page reloads |
| Cookie `client_version=2.x.x` | **GREEN** | Preserves session pool during page reloads |
| *No Version Header/Cookie* | **ACTIVE POOL** | Routes to active default (`green`, `blue`, or 50/50 split) |

### C. Seamless PWA / SPA Asset Fallback
When a new Green version is activated while existing users have the Blue SPA loaded, subsequent requests for cached chunk files (`/assets/*.js`) that do not exist on Green will automatically fall back to Blue via Nginx `error_page 404 = @fallback_asset`. This completely eliminates `ChunkLoadError` disruptions.

---

## 3. Directory Structure

```
production/
├── .env.production.example     # Configuration template
├── docker-stack.infra.yml       # Swarm stack: Postgres + Redis + Overlay Network
├── docker-stack.gateway.yml     # Swarm stack: Nginx Ingress Gateway
├── docker-stack.blue.yml        # Swarm stack: Blue Microservices (v1.0.0)
├── docker-stack.green.yml       # Swarm stack: Green Microservices (v2.0.0)
├── gateway/
│   ├── Dockerfile
│   ├── nginx.conf               # High-concurrency Nginx tuning
│   └── conf.d/
│       ├── 00_maps.conf         # Version mapping and routing rules
│       ├── active_pool.conf     # Dynamic active pool selector
│       └── default.conf         # Upstream proxy blocks and fallback locations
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
├── Makefile                    # Make targets for zero-friction operations
└── README.md                   # This documentation
```

---

## 4. Quickstart: Step-by-Step Deployment

### Step 1: Initialize Swarm Cluster & Configuration
```bash
cd production
./deploy.sh init
cp .env.production.example .env.production
# Adjust passwords and secrets in .env.production as needed
```

### Step 2: Build Version 1.0.0 Images
```bash
./deploy.sh build 1.0.0
```

### Step 3: Deploy Shared Infrastructure
```bash
./deploy.sh infra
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
curl -i -H "X-Client-Version: 2.0.0" http://localhost/ping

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
The gateway hot-reloads Nginx instantly without dropping open connections.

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
curl -sI http://localhost/ping | grep -E "X-Served-By-Pool|X-Server-Version"

# 2. Force request to Blue pool
curl -sI -H "X-Client-Version: 1.0.0" http://localhost/ping | grep -E "X-Served-By-Pool|X-Server-Version"

# 3. Force request to Green pool
curl -sI -H "X-Client-Version: 2.0.0" http://localhost/ping | grep -E "X-Served-By-Pool|X-Server-Version"
```
