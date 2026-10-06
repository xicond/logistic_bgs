# Logistic BGS

> High-Performance Logistics & Secure Cargo Management Platform for High-Value Goods, Bullion, and Multi-Modal Operations.

Distributed micro-architecture powered by **Go (Gin-Gonic)** and **Vue 3 (TypeScript + Element Plus)**.

---

## Table of Contents

- [Introduction](#introduction)
- [Features](#features)
  - [Logistics Operations Management](#logistics-operations-management)
  - [Dynamic Multi-Tiered Pricing Engine](#dynamic-multi-tiered-pricing-engine)
  - [Proforma Invoice Generator](#proforma-invoice-generator)
  - [Exchange Rate Scraper & Dynamic Currency Engine](#exchange-rate-scraper--dynamic-currency-engine)
  - [Hierarchical Wildcard RBAC](#hierarchical-wildcard-rbac)
  - [Enterprise Security & Auth](#enterprise-security--auth)
  - [High-Performance Frontend (LCP/INP Optimized)](#high-performance-frontend-lcpinp-optimized)
  - [Quotation PDF Parser Pipeline](#quotation-pdf-parser-pipeline)
- [Tech Stacks](#tech-stacks)
- [Project Structure](#project-structure)
- [How To (Getting Started)](#how-to-getting-started)
  - [Prerequisites](#prerequisites)
  - [Quick Start with Docker Compose](#quick-start-with-docker-compose)
  - [Hot-Reload & Development Sync](#hot-reload--development-sync)
  - [Running Locally (Without Docker)](#running-locally-without-docker)
  - [Default Credentials](#default-credentials)
  - [Building Production Binaries](#building-production-binaries)
  - [Running Tests & Quality Checks](#running-tests--quality-checks)
  - [API Testing with Postman](#api-testing-with-postman)
- [Specification & Architecture Rules](#specification--architecture-rules)
- [License](#license)

---

## Introduction

**Logistic BGS** is an enterprise logistics and cargo orchestration system specialized in high-value, sensitive commodities such as gold and silver bullion, bank notes, and secure door-to-door transport. 

The system coordinates multi-leg transit, armed security convoys, airport handling, customs clearance, transit vaulting, and complex tiered freight billing. Built to replace legacy Java JSP systems, this platform maximizes throughput, minimizes GC pressure and memory footprint, and provides sub-millisecond response latency with 100% test coverage.

---

## Features

### Logistics Operations Management
- **End-to-End Transport Execution**: Complete shipment lifecycle tracking from origin collection (e.g. mine sites/smelters) to domestic and international destinations.
- **Airfreight Execution**: Integration with domestic and international airline itineraries (Garuda, Singapore Airlines, Cathay Pacific, chartered sea planes).
- **Packaging, Sealing & Vaulting**: Manifesting tamper-evident seal logs, secure storage overnight holding, and security vault stays.
- **Armed Escorts & Protection**: Deployment planning for armed police guards, armored convoy vehicles, and tarmac security supervision.
- **Customs & Terminal Clearance**: Automated documentation handling for MAWB, origin/destination clearance, and cargo terminal fees.

### Dynamic Multi-Tiered Pricing Engine
- **Base Price per Shipment**: Flat baseline routing fees covering operational overhead.
- **Tiered Handling Brackets**: Weight-bracket handling charges (e.g., `500 kg – 2000 kg`, `2000 kg – 3000 kg`, `3000 kg – 5000 kg+`).
- **Tiered & Flat Airfreight Rates**: Variable per-kilogram scales that step down as weight brackets increase.
- **Value-Based Insurance**: Dynamic valuation formulas with configurable liability surcharge percentages.
- **Duration/Time-Based Pricing**: Vaulting and secure warehousing charges billed per shipment per night.
- **Fixed & Add-On Fees**: Cargo terminal charges, airway bill issuance, and escort surcharges.

### Proforma Invoice Generator
- Instant calculation of multi-leg shipment charges, dynamic tax/VAT (including 1.1% VAT rules), handling tiers, and insurance.
- Support for multi-currency invoicing (USD, IDR, etc.) with real-time conversion rates.
- Snapshot caching and versioning for audited commercial invoices.

### Exchange Rate Scraper & Dynamic Currency Engine
- **Asynchronous Coroutine Scraper**: Automated retrieval of official **KMK (Kementerian Keuangan)** tax rates and **Bank Indonesia JISDOR** exchange rates.
- **Eager Prefetch & Await Architecture**: Scans distinct shipment dates and prefetches missing rates in parallel before calculation, preventing fallback inaccuracies.
- **Redis Rate Caching**: Minimizes external round-trips with TTL-based redis caching.

### Hierarchical Wildcard RBAC
- Granular Role-Based Access Control supporting 3-tier authorization resolution:
  - **Tier 1 (Exact Match)**: e.g., `proforma:read`, `quotation:write`.
  - **Tier 2 (Resource Wildcard)**: e.g., `proforma:*` grants all actions for proforma invoices.
  - **Tier 3 (Superadmin Wildcard)**: `*` grants unrestricted global access across all endpoints.

### Enterprise Security & Auth
- **Asymmetric RS256 JWT**: Access (15m) and Refresh (7d) tokens signed with OpenSSL RSA `.pem` private/public key pairs.
- **Redis Rate Limiter**: Brute-force protection on authentication endpoints.
- **Context-Aware Cancellation**: Every I/O and GORM database operation respects HTTP request contexts (`WithContext`) to terminate dangling queries on client aborts.

### High-Performance Frontend (LCP/INP Optimized)
- Built with **Vue 3 Composition API** + **TypeScript** in strict mode.
- Optimized for Core Web Vitals:
  - **LCP < 1.4s**: Immediate setup data fetching, lazy dialog mounting (`v-if`), and idle scheduling (`requestIdleCallback`).
  - **INP < 100ms**: Progressive virtual batching for heavy route lists, CSS containment (`content-visibility: auto`), and zero heavy GPU compositing overhead.
- **Responsive Layout**: Fluid 2-tier pricing card builder adapting across desktop, tablet, and mobile screens.
- **Dark & Light Modes**: System-synced theme toggle powered by `@vueuse/core`.
- **Keyboard Tab-Index Navigation**: Consistent enterprise keyboard workflows for rapid data entry.

### Quotation PDF Parser Pipeline
- Integrated Python extraction pipeline (`pdfplumber` / `pdfminer`) for parsing legacy quotation PDFs and mapping route structures, weight brackets, and rate tables directly into the database.

---

## Tech Stacks

| Layer | Technologies |
|---|---|
| **Backend API** | Go 1.26+, Gin-Gonic, GORM, `go-playground/validator/v10`, `joho/godotenv` |
| **Microservices / Workspace** | Go Workspace (`go.work`) separating `apps/server`, `apps/auth`, and shared modules |
| **Frontend SPA** | Vue 3, TypeScript (Strict), Vite 6, Element Plus, Pinia, Vue Router 4, VueUse |
| **PWA & Offline** | Vite Plugin PWA, Workbox Window |
| **Databases** | PostgreSQL 16 Alpine (tuned connection pooling, concurrent indexes), Redis 7 Alpine |
| **Auxiliary Parser** | Python 3, `pdfplumber`, `pdfminer.six` |
| **Web Server / Reverse Proxy** | Nginx Alpine |
| **Security & Cryptography** | OpenSSL RSA PKCS#8 PEM (`RS256`), salted asymmetric password hashing |
| **Containerization** | Docker, Docker Compose (multi-stage builds, development watch sync) |
| **Diagnostics & Profiling** | Go `net/http/pprof`, `go test` with coverage profiling |

---

## Project Structure

```text
logistic_bgs/
├── docker-compose.yml              # Primary multi-container production/development setup
├── docker-compose.sync.yml         # Docker Compose watch configuration for hot-reloads
├── docker.sh                       # Background daemon starter script
├── SPECIFICATION.md                # Project architectural standards and rules
├── LICENSE.md                      # Custom proprietary software license & IP agreement
├── CHANGELOG.md                    # Detailed completion history
│
├── gin/                            # Golang Backend Service
│   ├── go.work                     # Go workspace manifest
│   ├── go.work.sum
│   ├── Dockerfile                  # Multi-stage Go build
│   ├── .env.example                # Backend environment configuration template
│   ├── docs/                       # Documentation
│   │   ├── postman/                # Postman test suites & environment configurations
│   │   │   ├── collection.json     # Postman API test suite
│   │   │   └── environment.json    # Postman variables
│   ├── certs/                      # OpenSSL RSA PEM Keys (access & refresh)
│   │   ├── jwt_access_private.pem
│   │   ├── jwt_access_public.pem
│   │   ├── jwt_refresh_private.pem
│   │   └── jwt_refresh_public.pem
│   ├── apps/                       # Go Workspace Microservices
│   │   ├── server/                 # Primary REST API Gateway & Business Engine
│   │   │   ├── main.go
│   │   │   ├── router.go
│   │   │   └── server_test.go      # Integration & test suites
│   │   └── auth/                   # Authentication service
│   ├── pkg/                        # Reusable Modules & Packages
│   │   ├── config/                 # Environment & app configuration
│   │   ├── database/               # PostgreSQL & GORM setup, migrations, RBAC resolution
│   │   ├── handlers/               # Gin HTTP Controllers (Quotation, Activity, Proforma, etc.)
│   │   ├── jwt/                    # RS256 token signing & verification
│   │   ├── middleware/             # Auth, CORS, RBAC, Redis Rate Limiting
│   │   ├── models/                 # GORM Database Entities
│   │   ├── redis/                  # Singleton Redis client
│   │   ├── response/               # Standardized JSON response envelope
│   │   └── services/               # Business logic, pricing calculators, exchange scrapers
│   ├── e2e/                        # End-to-End API test suites
│   └── dist/                       # Output directory for compiled production binaries
│
├── vue/                            # Vue 3 Frontend SPA
│   ├── package.json
│   ├── vite.config.ts
│   ├── Dockerfile                  # Node multi-stage build & development runner
│   ├── nginx.dev.conf              # Nginx reverse proxy configuration
│   └── src/
│       ├── main.ts
│       ├── App.vue
│       ├── views/                  # Top-level route pages (DashboardView, LoginView, PingView)
│       ├── components/             # Business UI components
│       │   ├── QuotationManagement.vue # Responsive tiered route & charge builder
│       │   ├── ActivityManagement.vue  # Shipment and transport execution
│       │   ├── ProformaInvoice.vue     # Dynamic billing & invoice generator
│       │   ├── ClientManagement.vue    # Client directory and profiles
│       │   ├── UserManagement.vue      # User administration
│       │   ├── RoleManagement.vue      # Role definition
│       │   └── RbacManagement.vue      # Permission & wildcard assignment
│       ├── stores/                 # Pinia global stores (auth, user, theme)
│       ├── services/               # Axios API clients grouped by resource
│       ├── router/                 # Vue Router configuration & navigation guards
│       └── types/                  # Strict TypeScript interfaces and schemas
│
├── python/                         # Quotation Document Parser Service
│   ├── parse_quotation.py          # PDF extraction and structure parser
│   ├── requirements.txt            # Python dependencies
│   └── output*.json                # Sample parsed quotation outputs
│
└── data/                           # Data storage and seed templates
```

---

## How To (Getting Started)

### Prerequisites

Ensure you have the following installed on your machine:
- **Docker** (Engine >= 24.0) & **Docker Compose** (>= v2.20)
- *(Optional for bare-metal development)*: **Go** >= 1.26, **Node.js** >= 20, **PostgreSQL** 16, **Redis** 7, **Python** 3.11+.

---

### Quick Start with Docker Compose

The easiest way to start the entire stack is with Docker Compose:

1. **Clone the repository**:
   ```bash
   git clone <repository-url>
   cd logistic_bgs
   ```

2. **Initialize Environment & RSA Certificates**:
   Run the initialization script to copy `.env.example` files (`gin/.env`, `vue/.env`) and generate 2048-bit RSA key pairs in `gin/certs/`:
   ```bash
   ./init.sh
   # Or using bash:
   ./init.bash
   ```
   > **Note on OS compatibility**:
   > - **Windows**: Automatically uses `./gin/bin/generate_cert.exe` (pure Go standard library, zero OpenSSL dependency required).
   > - **Linux & macOS**: Uses standard `openssl`.

   *(Optional)* If you ever need to regenerate RSA keys or re-copy environment templates, use the `--force` flag:
   ```bash
   ./init.sh --force
   ```

   <details>
   <summary><b>Manual Setup Alternative</b></summary>

   If you prefer setting up manually without `init.sh`:
   ```bash
   # Copy environment files
   cp gin/.env.example gin/.env
   cp vue/.env.example vue/.env

   # Generate RSA keys using openssl (Linux/macOS)
   mkdir -p gin/certs
   # Access token keys
   openssl genrsa -out gin/certs/jwt_access_private.pem 2048
   openssl rsa -in gin/certs/jwt_access_private.pem -pubout -out gin/certs/jwt_access_public.pem
   # Refresh token keys
   openssl genrsa -out gin/certs/jwt_refresh_private.pem 2048
   openssl rsa -in gin/certs/jwt_refresh_private.pem -pubout -out gin/certs/jwt_refresh_public.pem

   # Or on Windows using generate_cert.exe:
   ./gin/bin/generate_cert.exe -dir gin/certs
   ```
   </details>

4. **Launch all services**:
   ```bash
   docker compose up -d --build
   ```

5. **Access the applications**:
   - **Frontend Web App (via Nginx)**: [http://localhost](http://localhost) (Port 80)
   - **Vite Dev Server direct**: [http://localhost:5173](http://localhost:5173)
   - **Backend REST API**: [http://localhost:8080](http://localhost:8080)
   - **Health Check Ping**: [http://localhost:8080/ping](http://localhost:8080/ping)

---

### Hot-Reload & Development Sync

To run the backend with live file synchronization and automatic rebuild on code changes:

```bash
docker compose -f docker-compose.yml -f docker-compose.sync.yml up api --watch
```
Or use the background daemon helper:
```bash
./docker.sh
```

---

### Running Locally (Without Docker)

#### 1. Start Database & Cache
Ensure PostgreSQL is running on port `5432` with database `logistic_bgs`, and Redis is running on port `6379`.

#### 2. Start Backend API
```bash
cd gin/apps/server
go run .
```
The server will start listening at `http://localhost:8080`.

#### 3. Start Frontend SPA
```bash
cd vue
npm install
npm run dev
```
The client will start listening at `http://localhost:5173`.

---

### Default Credentials

The database initializes with a default administrative account:

| Field | Value |
|---|---|
| **Username** | `admin` |
| **Password** | `password` |
| **Role** | Superadmin (`*` global permission) |

---

### Building Production Binaries

A dedicated Docker compiler profile is provided to compile zero-dependency, statically-linked Linux binaries:

```bash
docker compose run --rm compiler
```
The generated binary is placed in:
```text
gin/dist/server
```

To compile the Windows RSA certificate generator binary (`generate_cert.exe`):
```bash
docker compose run --rm compile_cert_generator
```
The output binary will be placed in:
```text
gin/bin/generate_cert.exe
```

---

### Running Tests & Quality Checks

Run the automated test suite, `go vet`, and code coverage through Docker:

```bash
docker compose run --rm test
```

Or run tests directly with Go:
```bash
cd gin/apps/server
go vet ./...
go test -v -coverprofile=coverage.out ./...
```

To run end-to-end integration tests:
```bash
cd gin
go test -v ./e2e/...
```

---

### API Testing with Postman

A comprehensive Postman test suite with pre-script authentication and assertion tests is included in the project root:

1. Open Postman.
2. Import `./gin/docs/postman/collection.json`.
3. Import `./gin/docs/postman/environment.json`.
4. Select the **Logistic BGS Environment** and run the test collection. All endpoints support standard `{status: true, data: ...}` or `{status: false, errors: ...}` envelopes.

---

## Specification & Architecture Rules

All development must adhere strictly to the project rules defined in [SPECIFICATION.md](file:///Users/xicond/Workspace/www/logistic_bgs/SPECIFICATION.md):
- **GC & Memory Optimization**: Leverage `sync.Pool`, slice pre-allocation (`make([]T, 0, cap)`), runtime tuning via `GOGC` and `GOMEMLIMIT`.
- **Asynchronous Execution**: Utilize goroutines (`wg.Go`) for independent I/O and scrapers; detect request timeouts with `r.Context()`.
- **Error Consistency**: Standard error envelope `{status: false, errors: {field: ["message"]}}`.
- **Documentation**: Record completed tasks in [CHANGELOG.md](file:///Users/xicond/Workspace/www/logistic_bgs/CHANGELOG.md).

---

## License

This project is governed by a **Custom Proprietary Software License & Intellectual Property Agreement**.
- Single-client commercial license granted exclusively to **Brink's**.
- Foundational Intellectual Property (IP) rights remain with the original Developer.
- Re-development permitted with contributor attribution preserved.
- Neither party may reassign or deploy this software to any third-party client.

See [LICENSE.md](file:///Users/xicond/Workspace/www/logistic_bgs/LICENSE.md) for full terms and conditions.
