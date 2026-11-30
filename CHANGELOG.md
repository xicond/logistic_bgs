# Changelog

## \[Done\]

- Direct `dhi.io/golang:1.27.4` Runner in `docker-compose.yml`:
  - Commented out custom image build `gin/Dockerfile.runner` for services `api`, `auth`, `auth-fasthttp`, and `worker` in `docker-compose.yml`, while preserving the multi-stage Python/OCR definition in `gin/Dockerfile.runner` for future reference.
  - Services now use `image: dhi.io/golang:1.27.4` directly with `user: "0:0"`.
  - Verified container startup, `/api/ping`, `/api/v1/auth/login`, and `/api/v1/clients/list` running on pure `dhi.io/golang:1.27.4`.

- Multi-Stage Python & OCR Runtime in `gin/Dockerfile.runner`:
  - Implemented multi-stage build in `gin/Dockerfile.runner` using `debian:trixie-slim` (matching the same Debian 13 / glibc 2.41 base as `dhi.io/golang:1.27.4`).
  - Bundled `python3`, `python3-pip`, `pdfplumber`, `pytesseract`, `pypdfium2`, and `tesseract-ocr` along with all required shared libraries (`/usr/lib/x86_64-linux-gnu`) and tessdata models into the `dhi.io/golang:1.27.4` base runner.
  - Verified `python3`, `tesseract`, and Python library imports (`pdfplumber`, `pytesseract`, `pypdfium2`) inside `logistic_bgs_api` container, ensuring quotation PDF import features work seamlessly while maintaining the hardened Go runner.

  - Updated `gin/Dockerfile.runner` strictly to `dhi.io/golang:1.27.4` with `USER 0:0` (root UID) to resolve file permission issues on mounted compiler cache volumes (`go-compiler-cache`, `go-modules-cache`).
  - Added `user: "0:0"` to `compiler` service to ensure clean binary generation to `/workspace/dist/`.
  - Configured services `api`, `auth`, `auth-fasthttp`, and `worker` in `docker-compose.yml` to automatically execute precompiled binaries from `/workspace/dist/` when present, falling back to `go run .` when needed.
  - Eliminated high memory pressure and swap thrashing on limited-memory Docker environments (e.g. Kiri VM 3GB limit), reducing per-container memory usage from ~1.2GB during parallel JIT compilation to ~25-45MB RSS and ~0% idle CPU with instant startup.
  - Verified local dev environment health: `auth`, `auth-fasthttp`, `api`, `worker`, `postgres`, `redis`, and `client_ha` running smoothly; verified `/api/ping`, `/api/v1/auth/login`, and `/api/v1/clients/list` responses.

- Refactor Offline Notification Network Ping (`vue/src/composables/useOfflineNotification.ts`):
  - Replaced raw `fetch('/api/ping')` with centralized `systemService.ping(controller.signal)` from `@/services/system.service`.
  - Ensures proper baseUrl normalization, abort signal propagation, and unified network client configuration.
  - Retained graceful timeout (2000ms) and fallback connectivity check via Cloudflare generate_204 endpoint.

- Standardized Pagination Response Schema & Dropdown Pagination (`gin/`, `vue/`, `gin/docs/`):
  - Standardized JSON envelope pagination across backend list endpoints (`GET /api/v1/clients/list`, `GET /api/v1/clients`, `GET /api/v1/activities`, `GET /api/v1/quotations`, `GET /api/v1/invoices`, `GET /api/v1/users`):
    - Removed redundant nested wrapping (`data.data` vs `data.items`). Payloads now return `data: [...]` with top-level `pagination: { page, limit, total, total_pages }`.
    - Added `response.SuccessWithPagination` helper in `gin/pkg/response/response.go` with zero-allocation pooling.
    - Updated `ListReference` in `gin/apps/server/services/client.go` and `gin/apps/server/handlers/client.go` to support pagination (`page` and `limit`, default 20, max 100) with concurrent `Count` and `Find` goroutines to eliminate ~500ms slow queries.
  - Implemented dropdown pagination & remote search across Vue components:
    - Added pagination controls (prev/next page, page summary, total counts) to dropdown footers in `QuotationManagement.vue`, `ProformaInvoice.vue`, and `ActivityManagement.vue`.
    - Updated frontend API services (`client.service.ts`, `activity.service.ts`, `quotation.service.ts`, `invoice.service.ts`, `user.service.ts`) and TypeScript types (`auth.ts`, `client.ts`).
  - Synchronized and verified API test collections in Postman (`gin/docs/postman/collection.json`) and Insomnia (`gin/docs/insomnia/collection.json`).
  - Tested and passed unit tests (`client_test.go`), E2E integration suites (`e2e_test.go`), and full TypeScript build (`vue-tsc && vite build`).

- Lightweight Zig Speedtest WebSocket Microservice (`speedtest/`, `docker-compose.yml`, `vue/haproxy.dev.cfg`, `production/gateway/haproxy.cfg`):
  - Created standalone ultra-lightweight WebSocket echo/speedtest service in Zig using zero-copy memory buffers and static allocations (<1 MB RSS).
  - Implemented 10-second hard cutoff, graceful client close frame handling (code 1000), and path traversal security guards (`..` and `//`).
  - Added `compile_speedtest` Docker build target using `alpine-ziglang` producing static `x86_64-linux-musl` binary, run with distroless container image.
  - Configured HAProxy frontend routing for `GET /api/speedtest` with `Upgrade: websocket` to `be_speedtest` (port 9001).
  - Whitelisted `/api/speedtest` from scanner defense `bad_ua` silent-drop rule and RBAC subrequest auth check.

- HAProxy Healthcheck Access Log Silencing (`vue/haproxy.dev.cfg`, `vue/haproxy.prod.cfg`, `production/gateway/haproxy.cfg`, `production/docker-stack.gateway.yml`):
  - Excluded periodic container healthcheck probes (`/gateway-healthz` and `/healthz`) from HAProxy access logs using `http-request set-log-level silent` across local development, staging, and production environments.
  - Eliminates repetitive log noise in HAProxy stdout and Grafana Loki while maintaining immediate 200 responses (`gateway-ok` / `healthy`) for orchestrator health checks.
  - Deployed live and verified on staging (port 8085) and production (port 8080) Swarm clusters.

- Precise Latency Breakdown & Millisecond Metrics in `test-upload-limit.sh` (`production/scripts/test-upload-limit.sh`):
  - Upgraded upload payload limit probe script to display all latencies strictly in milliseconds (`ms`).
  - Separated curl transfer timings into individual stages: `CONNECTED (ms)` (TCP handshake & TLS connect), `SRV WAIT (ms)` (TTFB server processing), and `DOWNLOAD (ms)` (response stream) alongside `TOTAL (ms)`.
  - Added support for sub-megabyte decimal test sizes (e.g. 0.1 MB, 0.5 MB) via streaming `dd`.

- Explicit Route Method Mapping in CORS (`Allow` / `Access-Control-Allow-Methods`) & Tandem HEAD Handlers:
  - Enhanced `CORSMiddleware(allowByPath map[string]string)` in `gin/pkg/middleware/auth.go` to evaluate route path patterns (exact match and parameterized `:param` segments). Sets specific `Allow` and `Access-Control-Allow-Methods` headers for OPTIONS preflight with safe fallback.
  - Implemented comprehensive endpoint route mappings in `gin/apps/server/router.go` (`buildServerAllowMap`), `gin/apps/auth/router.go` (`buildAuthAllowMap`), and `gin/e2e/router.go` (`buildE2EAllowMap`).
  - Added lightweight tandem HEAD handlers across all GET endpoints in `apps/server`, `apps/auth`, and `e2e` routers, setting proper `Content-Type` headers and HTTP 200 without payload body.
  - Updated guide in `production/ADDSERVICE.md` with best practices for new microservices.
  - Added test coverage in `gin/pkg/middleware/auth_test.go` verifying OPTIONS mapping, wildcard parameter matching, and tandem HEAD execution.

- Lightweight Client Reference Endpoint & UI Dropdown Refactoring:
  - Added new endpoint `GET /api/v1/clients/list` (`gin/apps/server/services/client.go`, `gin/apps/server/handlers/client.go`, `gin/apps/server/dtos/client.go`):
    - Optimized for dropdowns and autocompletes, returning only `client_id`, `nama`, and `kurs`.
    - Supports exact filtering by `client_id` and case-insensitive LIKE search on `nama` (with fallback aliases `search`, `q`, `name`).
    - Configured gateway matcher (`gin/apps/auth-fasthttp/matcher.go`) to allow any authenticated user with a valid token to access `/api/v1/clients/list` without requiring specific permission.
  - Refactored frontend dropdown and autocomplete selectors across Vue components (`vue/src/components/ActivityManagement.vue`, `vue/src/components/QuotationManagement.vue`, `vue/src/components/ProformaInvoice.vue`):
    - Replaced heavy paginated `clientService.list` calls with lightweight `clientService.listReference`.
    - Cleaned up unused pagination states and ensured full type-safety with `vue-tsc`.
  - Added backend unit tests (`gin/apps/server/services/client_test.go`), gateway matcher tests (`gin/apps/auth-fasthttp/matcher_test.go`), and end-to-end integration tests (`gin/e2e/e2e_test.go`).
  - Documented endpoint and synchronized API collections in Postman (`gin/docs/postman/collection.json`) and Insomnia (`gin/docs/insomnia/collection.json`).

- Strict Header & Template Validation on Quotation Excel Import (`gin/apps/server/services/quotation_excel.go`, `gin/apps/server/services/quotation_test.go`, `vue/src/components/QuotationManagement.vue`):
  - Strict Form-at-Top Layout Enforcement: Validates official Quotation Template header format and completely rejects non-template Excel files (e.g. Activity, Invoice, or arbitrary spreadsheets).
  - Multi-layer Signature Check:
    - Form Header: Ensures existence of `Quotation No` and `Client Name` labels in top rows (rows 1-9) and verifies that both values are non-empty.
    - Table Columns: Verifies presence of mandatory route & pricing columns (`Route Name`, `Charge Name`, `Rate Amount`, `Charge Matrix`).
    - Data Content: Ensures at least one valid route/pricing item row exists under the table header.
  - Eliminated loose fallback to flat legacy tables to prevent accidental ingestion of non-quotation workbooks.
  - Returns descriptive HTTP 400 Bad Request explaining the exact missing components and directing users to download the official template.
  - Frontend Vue alert: Displays modal `ElMessageBox.alert` with detailed rejection reason when an invalid/non-template file is uploaded.
  - Added unit test `TestQuotationService_ExcelImport_RejectNonTemplate` verifying early rejection of random Excels, missing Quotation No, and missing table columns. All 4 Excel quotation tests PASS.

- Strict Header Signature Validation on Activity Excel Import (`gin/apps/server/services/activity.go`, `gin/apps/server/services/activity_test.go`):
  - Added `ValidateActivityHeaders` to scan initial rows (up to 15 rows) for mandatory Cargo Activity header columns (`Instruction No`, `Client`, `From`, `To`, `OR Number`).
  - Strict early rejection: completely aborts import and returns HTTP 400 Bad Request error if uploaded Excel file does not match Cargo Activity structure (prevents accidental processing of Quotation, Proforma, Invoice, or arbitrary spreadsheets).
  - Works seamlessly with both Activity styles: Style 1 (From/To city names only) and Style 2 (From/To full addresses with street & postal code).
  - Added unit test suite `TestValidateActivityHeaders` and `TestActivityServiceImportExcel_RejectNonActivityFile` verifying valid formats, missing columns, and non-activity template rejections.
- Gateway Anti-DDoS: Instant TCP Reject pada HAProxy (`production/gateway/haproxy.cfg`, `vue/haproxy.dev.cfg`, `vue/haproxy.prod.cfg`, `docker-stack.gateway.yml`) untuk:
  - Request API privat tanpa token (`!has_auth !has_token_param`).
  - Request bermetode `GET`, `HEAD`, `OPTIONS` yang membawa request body (`Content-Length > 0` atau `Transfer-Encoding: chunked`).
  - Request ke endpoint `/api/v1/auth/login` dan `/api/v1/auth/refresh` dengan payload body melebihi **1 MB** (`> 1048576` bytes) atau menggunakan chunked transfer encoding.
  - Seluruh koneksi yang melanggar langsung diputus seketika via `TCP RST` di layer header tanpa membaca stream request body dan tanpa memanggil VM Lua subrequest auth.
- Removed unused DTO type aliases `CreateActivityRequest` and `UpdateActivityRequest` from `gin/apps/server/dtos/activity.go`.
- Removed dead helper method `AllowsTierValues` from `ChargeMatrix` in `gin/apps/server/models/quotation.go`.
- Updated references in `gin/apps/server/services/activity_test.go` to use `dtos.ActivityRequest` directly.
