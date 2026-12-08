# Changelog

## \[Done\]

- Removed `gin/apps/spa` & `gin/apps/spa-fasthttp` from Workspace, Git Index, Docker & Production ([go.work](./gin/go.work), [.gitignore](./.gitignore), [docker-compose.yml](./docker-compose.yml), [gin/Dockerfile](./gin/Dockerfile), [release.sh](./production/release.sh), [build-images.sh](./production/scripts/build-images.sh), [push-images.sh](./production/scripts/push-images.sh), [deploy-color.sh](./production/scripts/deploy-color.sh)):
  - Removed `./apps/spa` and `./apps/spa-fasthttp` from [gin/go.work](./gin/go.work), untracked both directories via `git rm -r --cached`, and ignored them in [.gitignore](./.gitignore).
  - Removed `spa-go` / `spa-go-fasthttp` services, compiler targets, and Dockerfile stages from [docker-compose.yml](./docker-compose.yml), [gin/Dockerfile](./gin/Dockerfile), and production scripts.

- Fixed Dependabot v2 configuration ([dependabot.yml](./.github/dependabot.yml)):
  - Replaced invalid comma-separated `package-ecosystem` string and unsupported `workflow_dispatch` key with separate valid Dependabot v2 blocks (`gomod`, `npm`, `docker`, `docker-compose`, `github-actions`, `pip`) using `schedule.interval: "weekly"`.
  - Scoped `gomod` explicitly to `/gin`, `/gin/e2e`, `/gin/pkg`, and `/gin/apps/*` modules, `npm` to `/vue`, `docker` to `/gin` and `/production/gateway`, `docker-compose` and `github-actions` to `/`, and `pip` to `/python`, `/strix`, and `/agy-cli`.

- Stateless Read-After-Write Middleware ([read_after_write.go](./gin/pkg/middleware/read_after_write.go), [read_after_write_test.go](./gin/pkg/middleware/read_after_write_test.go)):
  - Removed `sticky_writer` `SetCookie`/`Cookie` usage so the REST API remains strictly stateless and cookie-free, keeping `X-Read-After-Write` header and per-user writer pinning.

- Removed RSA-OAEP SHA-1 Fallback ([jwt.go](./gin/pkg/jwt/jwt.go), [jwt_test.go](./gin/pkg/jwt/jwt_test.go)):
  - Removed `crypto/sha1` import and `rsa.DecryptOAEP(sha1.New(), ...)` fallback from `DecryptAsymmetricPassword`, enforcing strict `RSA-OAEP` with `SHA-256` only.

- Fixed `403` on `/api/v1/auth/logout` ([auth.service.ts](./vue/src/services/auth.service.ts), [auth.ts](./vue/src/stores/auth.ts)):
  - Passed captured `accessToken` directly to `authService.logout(token)` before `authStorage.clear()` wipes `localStorage`, ensuring the `Authorization: Bearer <token>` header is still sent on logout while keeping local session clearing synchronous.

- Go Linter & High-Impact Struct Field Alignment Hardening ([auth/main.go](./gin/apps/auth/main.go), [server/main.go](./gin/apps/server/main.go), [spa/main.go](./gin/apps/spa/main.go), [auth-fasthttp/main.go](./gin/apps/auth-fasthttp/main.go), [auth-fasthttp/config.go](./gin/apps/auth-fasthttp/config.go), [biff8.go](./gin/apps/server/services/biff8.go), [jwt.go](./gin/pkg/jwt/jwt.go), [ratelimit.go](./gin/pkg/middleware/ratelimit.go), [debouncer.go](./gin/pkg/tasks/debouncer.go), [validator.go](./gin/pkg/validator/validator.go), [invoice.go](./gin/apps/server/models/invoice.go), [proforma.go](./gin/apps/server/models/proforma.go), [activity.go](./gin/apps/server/models/activity.go), [quotation.go](./gin/apps/server/models/quotation.go), [config.go](./gin/pkg/config/config.go)):
  - Fixed `gocritic` (`exitAfterDefer`, `elseif`, `appendAssign`), `gosec` (`G706`), `perfsprint` (`errors.New`, `strconv.FormatUint`/`Itoa`, `strings.Builder` in BIFF8 loop, `+` concatenation), `noctx` (`(&net.ListenConfig{}).Listen`), `nilerr` (`//nolint:nilerr` on intentional gRPC `Valid:false` responses), and `nilnil` (`//nolint:nilnil` on `driver.Valuer` SQL `NULL` returns).
  - Reordered fields for optimal `fieldalignment` (reduced pointer bytes & padding) on high-impact structs: `Invoice`, `InvoiceDetail`, `ProformaActivityRow`, `ProformaResult`, `Activity`, `Quotation`, `QuotationRoute`, `QuotationPricingItem`, `RefreshToken`, `User`, and `Config`.

- Added Go linter configuration ([.golangci.yml](./gin/.golangci.yml)) for `golangci-lint` v2 and tuned container memory/concurrency ([docker-compose.yml](./docker-compose.yml)):
  - Enabled `govet` (with `fieldalignment` analyzer), `prealloc`, `bodyclose`, `sqlclosecheck`, `gocritic`, and `perfsprint` alongside the standard linters.
  - Set `run.concurrency: 2` in [.golangci.yml](./gin/.golangci.yml) and `GOGC: 50`, `GOMEMLIMIT: 1800MiB`, `GOMAXPROCS: 2` in [docker-compose.yml](./docker-compose.yml) to prevent OOM (`signal: killed`) during multi-module `go.work` typechecking on the `kiri` Docker host (~2.92 GiB RAM).
  - Verified full `docker --context=kiri compose run --rm golangci-lint` execution completes without `typecheck` OOM errors (reporting 197 existing lint issues).

- Updated `github.com/gorilla/websocket` to `v1.5.4-0.20240701034025-d67f41855da4` in `gin/apps/worker` ([go.mod](./gin/apps/worker/go.mod), [go.sum](./gin/apps/worker/go.sum)) and synced workspace checksums ([go.work.sum](./gin/go.work.sum)).

- PostgreSQL Query & I/O Latency Optimizations ([migration.go](./gin/apps/server/database/migration.go), [proforma.go](./gin/apps/server/services/proforma.go), [quotation.go](./gin/apps/server/services/quotation.go)):
  - Added `pg_trgm` extension and trigram GIN indexes (`idx_activities_client_trgm`, `idx_activities_instruction_no_trgm`, `idx_activities_or_number_trgm`, `idx_activities_from_loc_trgm`, `idx_activities_to_loc_trgm`, `idx_clients_nama_trgm`, `idx_quotations_no_trgm`, `idx_quotations_client_name_trgm`) plus composite partial indexes (`idx_activities_qclient_due_active`, `idx_activities_client_id_due_active`, `idx_activities_bill_to1_lower_due_active`, `idx_quotations_client_lower_status`, `idx_quotations_lower_client_name_status`).
  - Optimized `resolveQuotationsAndCurrency` in [proforma.go](./gin/apps/server/services/proforma.go) to preload `Routes` without `PricingItems` and batch-load `quotation_pricing_items` only for `matchedRouteIDs`, added `wg.Go` concurrency for `GetHolidayDateMap` alongside quotation resolution, and added a 2-minute TTL `getCommodityRankMap` cache.
  - Added `Select` column projection on `Preload("Client")` in `QuotationService.List` ([quotation.go](./gin/apps/server/services/quotation.go)).

- Refactor `quotations.commodity` to PostgreSQL `TEXT[]` + GIN Index ([string_array.go](./gin/apps/server/models/string_array.go), [quotation.go](./gin/apps/server/models/quotation.go), [migration.go](./gin/apps/server/database/migration.go), [quotation.go](./gin/apps/server/handlers/quotation.go), [quotation.go](./gin/apps/server/services/quotation.go), [quotation_excel.go](./gin/apps/server/services/quotation_excel.go), [proforma.go](./gin/apps/server/services/proforma.go), [quotation.ts](./vue/src/types/quotation.ts), [QuotationManagement.vue](./vue/src/components/QuotationManagement.vue), [collection.json](./gin/docs/postman/collection.json)):
  - Added `models.StringArray` (`text[]` on PostgreSQL, serialized `text` on SQLite for unit tests) with `Value`/`Scan`, `ParseCommodities`, `NormalizeStringArray`, and `Join` helpers.
  - Added idempotent pre-AutoMigrate `migrateQuotationsCommodityToTextArray` (`ALTER TABLE quotations ALTER COLUMN commodity TYPE text[] USING ...` splitting comma/semicolon-separated values, trimming whitespace, and preserving original casing/order), `CREATE INDEX IF NOT EXISTS idx_quotations_commodity_gin ON quotations USING GIN (commodity)`, and updated `is_commodity_match(TEXT[], VARCHAR)`.
  - Updated Quotation JSON API (`[]string`), services, Excel import/export, Vue types/UI (`QuotationManagement.vue`), Postman collection, and unit/E2E tests.

- Unicode & UTF-8 Input Hardening ([sanitize.go](./gin/pkg/validator/sanitize.go), [unicode_sanitize.go](./gin/pkg/middleware/unicode_sanitize.go), [activity.go](./gin/apps/server/services/activity.go), [quotation_excel.go](./gin/apps/server/services/quotation_excel.go), [quotation.go](./gin/apps/server/handlers/quotation.go), [server/router.go](./gin/apps/server/router.go), [auth/router.go](./gin/apps/auth/router.go)):
  - Added `validator.SanitizeUTF8` (zero-alloc ASCII fast path; strips invalid UTF-8, `\x00`, invisible/bidi `unicode.Cf`, and control `unicode.Cc` runes) and `validator.TruncateUTF8` (rune-boundary-safe byte truncation).
  - Added `middleware.SanitizeJSONMiddleware(2 << 20)` on `server` and `auth` routers to sanitize `\u0000`, invalid UTF-8, and invisible/bidi Unicode in JSON request payloads while preserving numeric precision (`UseNumber`).
  - Replaced unsafe `city[:50]` slicing in `ExtractCityAndAddress` with `validator.TruncateUTF8(city, 50)`, updated Excel cell readers (`activity.go`, `quotation_excel.go`) and `ImportPDF` filename sanitization to use `validator.SanitizeUTF8`, and added unit tests in [sanitize_test.go](./gin/pkg/validator/sanitize_test.go), [unicode_sanitize_test.go](./gin/pkg/middleware/unicode_sanitize_test.go), and [activity_test.go](./gin/apps/server/services/activity_test.go).

- Updated [production/README.md](./production/README.md) Architecture Diagram & Matrix:
  - Standardized colored service naming prefixes to `bgs_blue_*` and `bgs_green_*`.
  - Added `auth-fasthttp` (`bgs_blue_auth-fasthttp` / `bgs_green_auth-fasthttp`) as a dedicated pre-auth/RBAC guard layer between HAProxy Gateway and the colored stacks.

- Selective Base-10 Decimal Precision & VAT Summary Alignment ([decimal_helper.go](./gin/apps/server/services/decimal_helper.go), [invoice.go](./gin/apps/server/services/invoice.go), [proforma.go](./gin/apps/server/services/proforma.go), [decimal_helper_test.go](./gin/apps/server/services/decimal_helper_test.go), [decimal.ts](./vue/src/utils/decimal.ts), [ProformaInvoice.vue](./vue/src/components/ProformaInvoice.vue), [InvoiceManagement.vue](./vue/src/components/InvoiceManagement.vue)):
  - Added `github.com/shopspring/decimal` (`v1.6.0`) to `gin/apps/server` and applied it selectively to crucial money/VAT/USD-to-IDR calculations in [invoice.go](./gin/apps/server/services/invoice.go) (`GenerateFromProforma`, `calculateColumnVATDecimal`) and summary-level rounding/totals in [proforma.go](./gin/apps/server/services/proforma.go) without adding heap allocations to per-row hot loops.
  - Added `decimal.js-light` to `vue/package.json` with shared helpers (`mulRound`, `mulCeil`, `addRound`) in [decimal.ts](./vue/src/utils/decimal.ts) and updated summary VAT & Grand Total computations (`vat1_1Amount`, `vat11Amount`, `finalTotal`, `vat1_1InIDR`, `vat11InIDR`, `finalTotalIDR` in [ProformaInvoice.vue](./vue/src/components/ProformaInvoice.vue); `calcVat1_1Amount`, `calcVat11Amount`, `calcSubtotalIDR`, `calcVat1_1AmountIDR`, `calcVat11AmountIDR`, `calcFinalTotalIDR` in [InvoiceManagement.vue](./vue/src/components/InvoiceManagement.vue)) to compute directly from `total_vat_1_1` / `total_vat_11` instead of summing per-column rounded values.
  - Updated `GenerateExcel` in [proforma.go](./gin/apps/server/services/proforma.go) so the `TOTAL` column formulas for `VAT 1.1%`, `VAT 11%`, `VAT 1.1% (IDR)`, and `VAT 11% (IDR)` compute directly from the category subtotal in `subtotalRow` (matching `invoice.go`, `ProformaInvoice.vue`, and `InvoiceManagement.vue`).
  - Added unit tests in [decimal_helper_test.go](./gin/apps/server/services/decimal_helper_test.go) verifying IEEE-754 rounding edge cases (`1.005 -> 1.01`, `0.1 + 0.2 -> 0.3`).

- Gateway Runtime Hardening & CVE Mitigation Record ([docker-stack.gateway.yml](./production/docker-stack.gateway.yml), [SECURITY.md](./production/gateway/SECURITY.md)):
  - Added `read_only: true` and `tmpfs: [/tmp]` (for `/tmp/haproxy.sock`) to the `gateway` service in [docker-stack.gateway.yml](./production/docker-stack.gateway.yml).
  - Documented runtime non-reachability and compensating controls for `glibc` (`CVE-2026-19499`, `CVE-2026-5435`), `zlib` (`CVE-2026-85091`, `CVE-2026-76844`), and `openssl` (`CVE-2026-84786`, `CVE-2026-107494`) on `dhi.io/haproxy:3` in [SECURITY.md](./production/gateway/SECURITY.md), while keeping HTTP gzip compression, TLS/DANE, and QUIC/HTTP/3 disabled and DNS resolution restricted to `127.0.0.11:53`.

- Proforma `awb_notes` Info Popover ([proforma.go](./gin/apps/server/models/proforma.go), [proforma.go](./gin/apps/server/services/proforma.go), [proforma.ts](./vue/src/types/proforma.ts), [ProformaInvoice.vue](./vue/src/components/ProformaInvoice.vue)):
  - Exposed `awb_notes` on `ProformaActivityRow` in backend and frontend types.
  - Added clickable `<InfoFilled />` icon next to `chargeable_weight` in [ProformaInvoice.vue](./vue/src/components/ProformaInvoice.vue) (highlighted red when `Total Gabungan` != `Total Airline`, primary when matched) opening an `<el-popover>` with a breakdown table of combined `instruction_no` weights, `Total Gabungan`, `Total Airline`, and `Match` / `Tidak Match` status tag.

- Extended [release.sh](./production/release.sh) to Support Non-Color `worker` & `gateway` (`latest`):
  - Added per-service version & deployment routing: `worker` builds/pushes `VERSION_WORKER` (`latest`) and deploys via `deploy.sh infra worker`, `postgres`/`redis`/`loki`/`grafana`/`infra` deploy via `deploy.sh infra`, `gateway` builds/pushes `VERSION_GATEWAY` (`latest`) and deploys via `deploy.sh gateway`, while color services (`auth`, `auth-fasthttp`, `server`, `client`) continue deploying via `deploy.sh ${COLOR}` (with strict service validation).
  - Extended [deploy-infra.sh](./production/scripts/deploy-infra.sh) single-service `docker service update` fast-path from `worker`-only to all infra services (`worker`, `postgres`, `redis`, `loki`, `grafana`).
  - Added `--deploy-only` (`DEPLOY_ONLY=true`) flag to skip `build` & `push` and directly deploy existing registry/Docker Hub images and configs to staging & production.

- Multi-Instruction Shared AWB Support for Cargo Track ([activity.go](./gin/apps/server/models/activity.go), [migration.go](./gin/apps/server/database/migration.go), [cargo_track.go](./gin/pkg/tasks/cargo_track.go), [debouncer.go](./gin/pkg/tasks/debouncer.go), [activity_crawl_filter.go](./gin/apps/server/services/activity_crawl_filter.go), [activity.go](./gin/apps/server/services/activity.go), [main.go](./gin/apps/worker/main.go), [worker_pool.go](./gin/apps/worker/pool/worker_pool.go)):
  - Added `awb_notes` (`jsonb` / `datatypes.JSON`) column to `activities` table and `Activity` model.
  - Updated task sender (`FindActivitiesSharingAWB`, `TriggerCargoTrackForActivity`, `TriggerCargoTrackForActivities`) and `CargoTrackDebouncer` (`TriggerMulti` keyed by AWB) to detect multiple instructions sharing the same AWB and enqueue a single task (`IsMultiInstruction: true`, `ActivityIDs`).
  - Updated worker pool (`processMultiInstructionJob`) so multi-instruction AWB tasks do not replace `weight_gross`, and instead write identical `awb_notes` JSON (`{"total":"<3-decimal>","items":[{"<instruction_no>":"<weight_kg_3_decimal>"},...]}` with `Gram` converted to `Kg`) across all active sharing activities; single-instruction tasks continue replacing `weight_gross` and clear `awb_notes`.
  - Added unit tests in [cargo_track_test.go](./gin/pkg/tasks/cargo_track_test.go), [worker_pool_test.go](./gin/apps/worker/pool/worker_pool_test.go), and [activity_crawl_filter_test.go](./gin/apps/server/services/activity_crawl_filter_test.go).

- Removed UoM anomaly detection (`GetUoMBaselineLookup` / `DetectActivityUoMAnomaly`) from `ActivityService.ImportExcel` in [activity.go](./gin/apps/server/services/activity.go) so Excel activity imports no longer emit UoM anomaly warnings and always use/overwrite the `uo_m` value directly from the Excel file (`ProformaService.Generate` continues to use UoM anomaly auto-resolve).

- String Allocation Optimization in [activity.go](./gin/apps/server/services/activity.go) & [proforma.go](./gin/apps/server/services/proforma.go) (100 Go Rules #96):
  - Replaced `strings.ToLower(...) == lowerTarget` loops in `activity.go` (`findClientByField`, `matchClient`) with zero-allocation `strings.EqualFold`.
  - Precomputed `activitySortKey` once in $O(N)$ before `sort.SliceStable` in `proforma.go` (`Generate`), eliminating $O(N \log N)$ `strings.ToLower(strings.TrimSpace(...))` allocations inside the comparator.
  - Replaced repeated per-cell `fmt.Sprintf` formula formatting in `proforma.go` (`GenerateExcel`) footer loops with a reusable `strings.Builder` and `strconv.Itoa`.
  - Ensured SQLite test migrations also create `idx_activities_instruction_no` (`WHERE deleted_at IS NULL`) in [migration.go](./gin/apps/server/database/migration.go).

- UoM Anomaly Detection & Auto-Resolve (`Kg` vs `Gram`) ([uom_detector.go](./gin/apps/server/services/uom_detector.go), [proforma.go](./gin/apps/server/models/proforma.go), [proforma.go](./gin/apps/server/services/proforma.go), [invoice.go](./gin/apps/server/services/invoice.go), [activity.go](./gin/apps/server/services/activity.go), [uom_detector_test.go](./gin/apps/server/services/uom_detector_test.go)):
  - Added bounded Ristretto L1 cache (`MaxCost: 2000`, `NumCounters: 20000`, 30m TTL) + Redis L2 + PostgreSQL `PERCENTILE_CONT(0.5)` aggregation for `UoMBaselineStats` (client+category, global category+metal, global metal fallbacks).
  - Implemented `DetectActivityUoMAnomaly` with Dual-Hypothesis counterfactual verification (auto-resolves `Kg <-> Gram` only when current UoM fails and opposite UoM fits both physical bounds and its baseline).
  - Integrated auto-resolve into `ProformaService.Generate` (covering Proforma Vue, Excel export, and `InvoiceService.CreateFromProforma`), exposing `uom_warning` and `original_uom` (`omitempty`) on `ProformaActivityRow` only when `ShouldAutoResolve` is true (non-auto-resolved rows no longer emit `uom_warning`), plus a summary warning, and adding `ImportWarning` in `ActivityService.ImportExcel`.
  - Added `uom_warning` and `original_uom` fields to [proforma.ts](./vue/src/types/proforma.ts) and rendered `<el-tooltip>` + `<WarningFilled />` next to `chargeable_weight` in [ProformaInvoice.vue](./vue/src/components/ProformaInvoice.vue).
  - Added extreme bullion physical bounds in [uom_detector.go](./gin/apps/server/services/uom_detector.go) (`>= 5,000 Kg/box` or `>= 10,000 Kg` for `Gold`/`Silver`/`Dore` with `UoM = Kg`), `Dore` value-to-weight thresholds, box-scaled `Hand Carried` counterfactual cap (`max(150, box*30) Kg`), `wGross <= 100 Kg` guard preventing `Kg -> Gram` on small package weights (`CGO01260929041`, `CGO01261013028`), and fixed `Gram -> Kg` `convertedKg` check.

- Hardened `DBBreaker` (`PostgresConnectionBreaker`) `IsSuccessful` in [database.go](./gin/pkg/database/database.go) and unit tests in [circuit_breaker_test.go](./gin/pkg/database/circuit_breaker_test.go):
  - Only connection, timeout (`context.DeadlineExceeded`, `i/o timeout`, `connection timed out`), and DB resource/availability errors (`too many clients already`, `remaining connection slots are reserved`, `connection refused`, `connection reset by peer`, `broken pipe`, `dial tcp`, `bad connection`, `database is closed`, `unexpected eof`, etc.) trip the circuit breaker; non-connection SQL/schema errors (such as `ON CONFLICT` constraint mismatches) no longer block all database queries.

- Added [release.sh](./production/release.sh) One-Command Release Script:
  - Automates `build` + `push` via `desktop-linux` (`production/deploy.sh`), followed by sequential deployment & `/api/ping` verification on **staging** (`production/env/staging/.env`) and **production** (`production/env/production/.env`).

- Refactor Unique Indexes across Server & Auth Models/Migrations:
  - Updated `idx_activities_instruction_no`, `idx_quotations_no`, and `idx_users_username` to partial unique indexes (`WHERE deleted_at IS NULL`).
  - Removed redundant/obsolete unique indexes `idx_charge_names_nama_deleted`, `idx_commodities_nama_deleted`, `idx_exchange_rates_kurs_date_curr_deleted`, `idx_invoices_number_active`, and `idx_quotations_no_client` from both migrations and GORM model tags.
  - Altered `idx_quotation_route_carrier` to `(quotation_id, origin_name, origin_post_code, destination_name, dest_post_code, COALESCE(carrier_code, '')) WHERE deleted_at IS NULL`.
  - Added partial unique indexes on `clients` (`nama`, `bill_to_name`, and `npwp` with duplicate `npwp` nulled prior to index creation) and `invoice_details` (`activity_id` where `deleted_at IS NULL`).

- Strict `go mod download && exec go run .` for Go Dev Services (`api`, `worker`, `auth`, `auth-fasthttp`) in [docker-compose.yml](./docker-compose.yml):
  - Removed `/workspace/dist/*` binary checks on `api`, `worker`, `auth`, and `auth-fasthttp` so local development always runs directly from source via `go mod download && exec go run .`.

- Relational Foreign Key Constraints (`ON UPDATE CASCADE ON DELETE SET NULL`) in [migration.go](./gin/apps/server/database/migration.go):
  - Added idempotent PostgreSQL `ensurePostgresForeignKeys` constraints for `invoice_details.client_id`, `invoice_details.quotation_client_id`, `invoices.client_id`, `invoices.bill_to_id`, `quotations.client_id`, `activities.client_id`, and `activities.quotation_client_id` referencing `clients(client_id)`, `invoice_details.activity_id` referencing `activities(id)`, `invoice_details.quotation_id` referencing `quotations(quotation_id)`, and `invoice_details.quotation_route_id` referencing `quotation_routes(route_id)`.
  - Dropped legacy `customer_id` column from `quotations` and `activities` if present.

- Build, Push & Deploy `server` (`0.0.0.1`) to Staging & Production:
  - Built and pushed `10.228.72.4:5000/brinks/server:0.0.0.1` (`sha256:e36b9ae6956baddf47294ae3f0a7d6dbe43ff16538f84dafacfb47fd852c2157`) via `desktop-linux` (`production/deploy.sh`).
  - Deployed `bgs_blue_server` (2/2) to **staging** and verified `http://10.228.73.54:8085/api/ping` returns `{"message":"pong"}`.
  - Deployed `bgs_prod_blue_server` (2/2) to **production** and verified `http://10.228.73.54:8080/api/ping` returns `{"message":"pong"}`.

- Route Matching: AWB Prefix Preferred Carrier Code & Method Fallback ([migration.go](./gin/apps/server/database/migration.go), [activity_crawl_filter.go](./gin/apps/server/services/activity_crawl_filter.go), [proforma_sqlite_matcher_test.go](./gin/apps/server/services/proforma_sqlite_matcher_test.go), [route_matching_postgres_e2e_test.go](./gin/e2e/route_matching_postgres_e2e_test.go)):
  - Menambahkan fungsi PostgreSQL `get_awb_preferred_carrier_codes(TEXT)` di [migration.go](./gin/apps/server/database/migration.go) untuk memetakan prefix AWB pada `activities.awbsmu` ke `carrier_code` (`618` $\to$ `sq`, `126` $\to$ `ga`, `888` $\to$ `ga`, `160` $\to$ `cx`, `176` $\to$ `ek`, `235` $\to$ `tk`), termasuk dukungan multi-AWB yang dipisahkan koma/spasi.
  - Memperbarui stored procedure `match_quotation_routes_by_activity_ids` agar ketika prefix AWB terdeteksi pada salah satu dari 6 kode tersebut:
    - Prioritas 1 (`carrier_priority = 1`): mencocokkan `quotation_routes.carrier_code` dengan `preferred_carrier_code` hasil deteksi AWB.
    - Prioritas 2 (`carrier_priority = 2`): jika tidak ada rute yang cocok dengan `preferred_carrier_code`, mencocokkan `quotation_routes.carrier_code` dengan `activities.method`.
    - Urutan `ORDER BY carrier_priority ASC, precedence_level ASC`, sementara seluruh constraint lainnya (`route_type == shipment`, `quotation.client_id == quotation_client_id`, `commodity`, tanggal/latest `accepted_date`) tetap berlaku normal.
  - Menambahkan `ExtractPreferredCarrierCodes` di [activity_crawl_filter.go](./gin/apps/server/services/activity_crawl_filter.go) dan menyelaraskan `sqliteTestRouteMatcher` di [proforma_sqlite_matcher_test.go](./gin/apps/server/services/proforma_sqlite_matcher_test.go).
  - Menjalankan DDL ke PostgreSQL lokal (`logistic_bgs_postgres`) dan memverifikasi via E2E PostgreSQL test (`TestPostgreSql_MatchQuotationRoutes_AWBPrefixCarrier`, `TestPostgreSql_MatchQuotationRoutesByActivityIDs`) serta unit test (`TestProformaService_AWBPrefixCarrierMatching`), seluruhnya **PASS**.

- Non-Blocking Hit-and-Run Coroutine for `AutoExpireQuotations` (`gin/apps/server/services/quotation.go`, `gin/apps/server/services/proforma.go`, `gin/apps/server/services/quotation_test.go`):
  - Added `AutoExpireQuotationsAsync(db *gorm.DB)` and `(s *quotationServiceImpl) AutoExpireAsync()` guarded by per-DB `atomic.Bool` in-flight lock and a 10-second cooldown (`autoExpireAsyncCooldown`) with a 5-second background context timeout so high-concurrency `GET` paths (`List`, `GetByID`, `GetByQuotationNo`, `ListByClient`, and `proforma.resolveQuotationsAndCurrency`) never block or contend on PostgreSQL `UPDATE` row locks.
  - Added in-memory `applyEffectiveExpiredStatus` normalization on loaded quotation records so read responses immediately reflect `Expired` status even while the async DB sweep runs in the background.
  - Added `TestQuotationService_AutoExpireAsync` and verified `go vet ./services`, `TestQuotationService_LazyAutoExpire`, `TestQuotationService_AutoExpireAsync`, and all `TestProformaService_*` tests pass in `dhi.io/golang:1.27.4`.

- Load-Balance Swarm Replicas via HAProxy `server-template` & `balance leastconn` (`production/gateway/haproxy.cfg`, `production/docker-stack.gateway.yml`, `vue/haproxy.dev.cfg`, `vue/haproxy.prod.cfg`, `vue/nginx.dev.conf`, `vue/nginx.prod.conf`):
  - Replaced single static `server` lines and removed `option prefer-last-server` in `be_grpc_{blue,green}`, `be_auth_fast_{blue,green}`, `be_auth_{blue,green}`, and `be_server_{blue,green}` with `balance leastconn` and `server-template` (`1-4` for auth/grpc, `1-6` for server) using `resolvers docker`.
  - Bumped Swarm config to `gateway_haproxy_cfg_v23` in `production/docker-stack.gateway.yml`, validated via `haproxy:3.1-alpine -c`, and deployed to both **staging** (`bgs_gateway_gateway`, port `8085`) and **production** (`bgs_prod_gateway_gateway`, port `8080`).
  - Verified concurrent `/api/v1/proforma/generate` requests on staging split evenly across `be_server_blue/server_blue1` and `be_server_blue/server_blue2` with `200 OK`.
  - Synced `balance leastconn` + `server-template` (`be_grpc`, `be_auth_fast`, `be_auth`, `be_api`) to `vue/haproxy.dev.cfg` and `vue/haproxy.prod.cfg` (validated with `haproxy:3.1-alpine -c`).
  - Synced upstream timeouts (`proxy_connect_timeout 3s`, `proxy_send_timeout 60s`, `proxy_read_timeout 60s`), `proxy_next_upstream` failover retries (`error timeout http_502 http_503 http_504`), and moved `log_format main_xff` to `http` context in `vue/nginx.dev.conf` and `vue/nginx.prod.conf` (validated with `nginx:alpine nginx -t`).

- Harden k6 Load/Pentest Connection Ramp-up, Timeouts & Explicit `BASE_URL` Handling (`vue/pentest.js`, `docker-compose.yml`):
  - Replaced instantaneous `constant-vus` burst with configurable `ramping-vus` (`RAMP_UP`, default `10s`) and dynamic sequential `startTime` scheduling to avoid millisecond-0 TCP SYN bursts causing `dial: i/o timeout`.
  - Added explicit `REQUEST_TIMEOUT` (default `15s`), `GRACEFUL_STOP` (default `10s`), and `BATCH_PER_HOST` (`batchPerHost`, default `10`) across HTTP requests and batches so k6 does not hang waiting on stalled connections.
  - Updated `resolveBaseUrl()` to use explicitly provided `BASE_URL` directly without probing/falling back to internal container gateways.

- Add Valid Browser `User-Agent` Support to k6 Load/Pentest Runner (`vue/pentest.js`, `docker-compose.yml`):
  - Added configurable `USER_AGENT` env variable (defaulting to a standard Chrome macOS `User-Agent` string) and set `options.userAgent` in `vue/pentest.js`.
  - Included the `User-Agent` header explicitly across `probeGatewayUrl`, `setup()` login, and `getAuthHeaders()` for all API requests and batches.
  - Exposed `USER_AGENT` in `docker-compose.yml` under the `pentest` service environment.

- Build, Push & Deploy `auth`, `auth-fasthttp`, and `server` (`0.0.0.1`) with Memory & Regexp Hardening to Staging & Production:
  - Built and pushed `10.228.72.4:5000/brinks/auth:0.0.0.1`, `10.228.72.4:5000/brinks/auth-fasthttp:0.0.0.1`, and `10.228.72.4:5000/brinks/server:0.0.0.1` via `desktop-linux` (`production/deploy.sh`).
  - Deployed to **staging** (`bgs_blue_auth` 1/1 with `GOMEMLIMIT=96MiB`, `bgs_blue_auth-fasthttp` 2/2, `bgs_blue_server` 2/2) and verified `http://10.228.73.54:8085/api/ping` returns `{"message":"pong"}`.
  - Deployed to **production** (`bgs_prod_blue_auth` 1/1 with `GOMEMLIMIT=96MiB`, `bgs_prod_blue_auth-fasthttp` 2/2, `bgs_prod_blue_server` 2/2) and verified `http://10.228.73.54:8080/api/ping` returns `{"message":"pong"}`.

- Precompile & Cache Location/Company Regex Rules in `gin/apps/server/services/activity.go`:
  - Replaced repeated per-iteration `regexp.MustCompile` calls in `ExtractCityAndAddress` (`knownRouteCities`, `districtCityMap`, comma/dash/digit/postal splitters) and `normalizeCompanyName` with package-level precompiled patterns and cached sorted rules (`cachedKnownRouteCityRules`, `cachedDistrictCityRules`).
  - Added `FastDistrictRule` and `ResolveCityFast` using a cheap case-insensitive `strings.Contains` prefilter before running the precompiled word-boundary regex, deduplicating and sorting rules descending by key length for deterministic greedy matching.
  - Added `TestResolveCityFastAndDistrictMapping` and `BenchmarkExtractCityAndAddress` in `gin/apps/server/services/activity_test.go`.

- Gin Memory Hardening & Bounded Caches (`exchange_rate.go`, `database.go`, `auth_client.go`, `auth_grpc.go`, `redis.go`, `router.go`, `docker-stack.blue.yml`, `docker-stack.green.yml`):
  - **Exchange Rate Deduplication & Bounding (`gin/apps/server/services/exchange_rate.go`)**: Separated `s.history` by `kursType:currency`, deduplicated entries in-place by normalized UTC calendar date, sorted chronologically, capped retained history at 120 dates per series (64 series max), bounded `s.rates` to 2,000 entries, and flushed `s.cache.Wait()` after batch preload/save; verified via `TestExchangeRateService_DedupAndBoundedHistory`.
  - **Safe Bounded GORM Prepared Statement Cache (`gin/pkg/database/database.go`)**: Configured `PrepareStmtMaxSize: 500` and `PrepareStmtTTL: 15 * time.Minute` on `gorm.Config` (relying on GORM's native `stmt_store` LRU + TTL eviction with safe goroutine `Close()` synchronization rather than direct Ristretto caching).
  - **Bounded Ristretto Auth Cache & Logout / Deleted User Invalidation (`gin/apps/server/services/auth_client.go`, `gin/pkg/redis/redis.go`, `gin/apps/auth/handlers/auth.go`, `gin/apps/auth/services/auth_grpc.go`)**: Replaced `CachedAuthServiceClient.l1Cache sync.Map` and `AuthGRPCServer.permCache sync.Map` with bounded `ristretto.Cache` instances (`MaxCost: 10000`), keyed token entries by SHA-256 hash (`redis.HashToken`), added bounded `revokedTokenCache` / `userInvalidCache` plus Redis Pub/Sub channel `auth:cache:invalidate` (`PublishAuthInvalidation`), updated `DeleteCachedJWT` (logout), `InvalidateUserJWT`, and `DeleteAccount` to revoke refresh tokens and broadcast invalidation, and enforced `CheckUserActiveAndNotDeleted` inside `AuthGRPCServer.Validate`; verified via `TestCachedAuthServiceClient_RistrettoAndInvalidation` and `TestAuthGRPCServer_Validate`.
  - **Quotation Update Body Limit (`gin/apps/server/router.go`, `gin/e2e/router.go`)**: Wrapped `PATCH /:id` and `PUT /:id` (`quotationHandler.Update`) with `middleware.LimitBody(1<<20)` to bound `io.ReadAll(c.Request.Body)`; verified via `TestQuotationUpdate_LimitBody_1MB`.
  - **Auth `GOMEMLIMIT` Alignment (`production/docker-stack.blue.yml`, `production/docker-stack.green.yml`)**: Changed `auth` service environment from `GOMEMLIMIT: ${GOMEMLIMIT:-512MiB}` to `GOMEMLIMIT: ${GOMEMLIMIT_AUTH:-96MiB}` to fit inside its `128M` container memory limit while keeping `server` (`1024M` limit) at `${GOMEMLIMIT:-512MiB}`.

- Build, Push & Deploy `auth`, `auth-fasthttp`, and `server` (`0.0.0.1`) to Staging & Production (`production/deploy.sh`):
  - Verified `TestActivityCountCache` and `TestActivityCountCache_BoundedRistrettoFallback` unit tests pass (`PASS`).
  - Built and pushed `10.228.72.4:5000/brinks/auth:0.0.0.1`, `10.228.72.4:5000/brinks/auth-fasthttp:0.0.0.1`, and `10.228.72.4:5000/brinks/server:0.0.0.1` via `desktop-linux`.
  - Deployed to **staging** (`bgs_blue_auth` 1/1, `bgs_blue_auth-fasthttp` 2/2, `bgs_blue_server` 2/2) and verified `http://10.228.73.54:8085/api/ping` returns `200 OK` (`{"message":"pong"}`).
  - Deployed to **production** (`bgs_prod_blue_auth` 1/1, `bgs_prod_blue_auth-fasthttp` 2/2, `bgs_prod_blue_server` 2/2) and verified `http://10.228.73.54:8080/api/ping` returns `200 OK` (`{"message":"pong"}`).

- Replace `activityCountCache` Local Map with Bounded Ristretto Fallback (`gin/apps/server/services/cache.go`, `gin/apps/server/services/cache_test.go`):
  - Removed double-write to local memory in `setCachedActivityCount` when Redis succeeds; local fallback is now written only when Redis is unavailable or returns an error.
  - Updated `getCachedActivityCount` to return a cache miss immediately on `redis.Nil` when Redis is healthy instead of falling back to stale local memory, and to call `markRedisDown()` on Redis transport errors.
  - Replaced unbounded `map[string]activityCountCacheItem` with a bounded `ristretto.Cache` (`NumCounters: 10000`, `MaxCost: 1000`, `BufferItems: 64`, 90s TTL) for automatic W-TinyLFU eviction and TTL expiration.
  - Kept `InvalidateActivityCountCache()` clearing both Redis `activity_count:*` keys and the local Ristretto fallback (`c.Clear()`), and added `TestActivityCountCache_BoundedRistrettoFallback`.

- Fix Multi-Page Printing & Pagination Clipping for Long Invoices (`vue/src/components/InvoiceManagement.vue`):
  - Moved `@media print` rules from `<style scoped>` to a dedicated global unscoped `<style>` block, resolving Vue SFC attribute scoping (`[data-v-*]`) which previously prevented print rules from matching teleported elements (`.el-overlay`, `.el-dialog`) and root tags (`html`, `body`, `#app`).
  - Overrode `.el-popup-parent--hidden { overflow: hidden }` and `main.css` body restrictions during print via `html, body, body.el-popup-parent--hidden { overflow: visible !important; height: auto !important; }`, re-enabling browser paged-media fragmentation.
  - Set `#app { display: none !important; }` in print mode to completely hide background dashboard content and prevent phantom spacing or layout push.
  - Fully unconstrained `.el-overlay`, `.el-overlay-dialog`, `.el-dialog`, `.document-viewport`, `.document-scale-sizer`, and `.document-scale-wrapper` with `position: static !important; overflow: visible !important; height: auto !important; transform: none !important;` so that multi-page tables (such as 400+ instruction details) flow sequentially across all pages.
  - Attached `window.addEventListener('beforeprint', resetPrintScroll)` to reset scroll offsets even when triggered via browser keyboard shortcuts (`Ctrl+P` / `Cmd+P`).

- Fix Print to PDF Clipping & Header Pagination in Invoice Management (`vue/src/components/InvoiceManagement.vue`):
  - Solved print pagination cut-off where the invoice header and upper table rows were clipped off when printing in landscape mode.
  - Eliminated `position: absolute; top: 0; left: 0;` on `.printable-area` inside `@media print` which broke browser multi-page fragmentation and caused documents to be clipped to the dialog's scrolled position.
  - Reset modal dialog hierarchies (`.el-overlay`, `.el-overlay-dialog`, `.el-dialog`, `.document-viewport`, etc.) to `position: static !important; overflow: visible !important; height: auto !important;` during print so the browser naturally paginates from the top of the invoice document.
  - Enforced `display: table-header-group !important;` on table `thead` so table headers automatically repeat on subsequent pages, and `display: table-row-group !important;` on `tfoot` so summary totals render once at the end of the table.
  - Added programmatic scroll reset (`scrollTop = 0`) across dialog and viewport containers in `handlePrint()` before invoking `window.print()`.

- Fix Center Alignment for Table Headers in Invoice Document Preview (`vue/src/components/InvoiceManagement.vue`):
  - Corrected table header alignment in `.doc-print-table.proforma-table th` and `.document-container .super-header-row th`, `.sub-header-row th`, `.sub-header-subrow th`, `.th-vat-group`, `.th-activity-group`, and `.th-total-group` to `text-align: center !important; vertical-align: middle !important;`.
  - Replaced legacy `.doc-print-table th { text-align: left }` rule which previously caused super headers (`INVOICE (VAT 1,1%)`, `INVOICE (VAT 11%)`, `INVOICE (Non VAT)`, `TOTAL`) and column headers to align to the left in Document View / PDF preview.
  - Ensured consistent center alignment across matrix drawer table, document preview, and `@media print`.

- Synchronize Valas Badge & Bank Notes Display Logic in `InvoiceManagement.vue` with `ProformaInvoice.vue`:
  - Updated `shouldShowValasBadge` in `vue/src/components/InvoiceManagement.vue` to strictly check `isBankNotes(row)` before displaying the `valas-badge`, preventing non-bank-note commodities (such as EAI Gold Coin / Precious Metals) from incorrectly displaying the Valas badge.
  - Aligned `isBankNotes(row)` helper to match `ProformaInvoice.vue` checking `bank note`, `banknote`, and `valas` against `category` or `commodity`.
  - Added support for `row.category || row.commodity` in matrix view and print preview, and extended `InvoiceDetail` type in `vue/src/types/invoice.ts`.
  - Included `footerCharges.value?.charge_columns` in the insurance columns check to maintain parity with proforma behavior.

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
