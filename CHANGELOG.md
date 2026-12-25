# Changelog

## \[Done\]

- Applied all Go & npm package bumps (`golang.org/x/crypto v0.62.0`, `golang.org/x/net v0.65.0`, `google.golang.org/grpc v1.86.0`, `github.com/grpc-ecosystem/grpc-gateway/v2 v2.35.0`, `github.com/go-playground/validator/v10 v10.30.6`, `github.com/redis/go-redis/v9 v9.24.1`, `vue 3.5.48`, `axios 1.22.0`, `@types/node 26.6.12`) across `pos`, `GuangJiApps`, and `template_go/template` (only updating packages already used by each repo/module, with `go mod tidy`, `go work sync`, and `npm audit --omit=dev` → `0 vulnerabilities`).
- Bumped `axios` to `1.22.0` in `./vue` (`0 vulnerabilities`, `npx vue-tsc --noEmit` passed) and confirmed `golang.org/x/net` at `v0.65.0` across all `./gin` modules using it (`pkg`, `apps/auth`, `apps/server`, `e2e`) with `go mod tidy`, `go work sync`, and refreshed `go.work.sum` via Docker (`--context=kiri`).
- Bumped Go packages across `./gin` workspace (`github.com/go-playground/validator/v10` → `v10.30.6`, `github.com/redis/go-redis/v9` → `v9.24.1`, `google.golang.org/grpc` confirmed `v1.86.0`) with `go mod tidy`, `go work sync`, and regenerated `go.work.sum` via Docker (`--context=kiri`). Bumped npm packages in `./vue`: `vue` → `3.5.48` and `@types/node` → `26.6.12` (`npx vue-tsc --noEmit` passed).
- Bumped `github.com/grpc-ecosystem/grpc-gateway/v2` to `v2.35.0` (from `v2.31.0`) in `pkg`, `apps/auth`, `apps/server`, and `e2e`, ran `go mod tidy`, and regenerated `go.work.sum` via Docker (`--context=kiri`).
- Bumped `google.golang.org/grpc` to `v1.86.0` across all Go workspace modules in `./gin`, ran `go mod tidy`, and regenerated `go.work.sum` via Docker (`--context=kiri`).
- Upgraded `golang.org/x/crypto` to `v0.62.0` across all Go workspace modules in `./gin`, ran `go mod tidy`, and synced `go.work.sum` via Docker (`--context=kiri`).
- Updated default health check URLs in [release.sh](./production/release.sh) to HTTPS port `443`: `https://dev.api.bgs.brinks.co.id/api/ping` for staging and `https://api.bgs.brinks.co.id/api/ping` for production (still overridable via `PING_STAGING_URL`/`PING_PROD_URL` or `PING_HOST`).
- Added PostgreSQL stored function `is_quotation_location_match(route_loc, filter_loc)` in [migration.go](./gin/apps/server/database/migration.go) and updated quotation `origin_name`/`destination_name` filtering in [services/quotation.go](./gin/apps/server/services/quotation.go) (with SQLite mirror + unit test in [quotation_location_filter_test.go](./gin/apps/server/services/quotation_location_filter_test.go)) to support `viseverse = true` and one-way regional expansion (route `jabodetabek`/`jadetabek`/`jabotabek` matches filter `jakarta`/`bogor`/etc., NOT reversed).
- Added E2E test suite [quotation_route_pricing_e2e_test.go](./gin/e2e/quotation_route_pricing_e2e_test.go) and documented all 8 quotation route/pricing atomic endpoints in [Postman collection](./gin/docs/postman/collection.json) (with sample `200`/`201`/`400` responses, login pre-script, and test scripts) and [Insomnia collection](./gin/docs/insomnia/collection.json).
- Added atomic REST sub-resource endpoints for quotation routes and pricing items (`GET/POST /api/v1/quotations/:id/routes`, `PATCH/PUT/DELETE /api/v1/quotations/:id/routes/:route_id`, `GET/POST /api/v1/quotations/:id/routes/:route_id/pricings`, `PATCH/PUT/DELETE /api/v1/quotations/:id/routes/:route_id/pricings/:item_id`) in [services/quotation_route_pricing.go](./gin/apps/server/services/quotation_route_pricing.go), [handlers/quotation_route_pricing.go](./gin/apps/server/handlers/quotation_route_pricing.go), and [router.go](./gin/apps/server/router.go), with unit tests in [quotation_route_pricing_test.go](./gin/apps/server/services/quotation_route_pricing_test.go).
- Guarded `Draft` quotation route removal in [services/quotation.go](./gin/apps/server/services/quotation.go) so routes still referenced by non-deleted `invoice_details.quotation_route_id` are kept intact (without failing the update) and returned as non-blocking warnings in `warnings` ([models/quotation.go](./gin/apps/server/models/quotation.go)) and HTTP response message ([handlers/quotation.go](./gin/apps/server/handlers/quotation.go)).
- Refactored `Draft` quotation update branch in [services/quotation.go](./gin/apps/server/services/quotation.go) to diff/upsert routes and pricing items in-place by `route_id` / `item_id` (update existing, insert only new, hard-delete only removed) so `invoice_details.quotation_route_id` FK links stay intact and sequences do not jump on unchanged/edited rows.
- Fixed Cmd/Ctrl/Shift/Alt/middle-click on sidebar menu items in [SidebarMenuItem.vue](./vue/src/components/SidebarMenuItem.vue) by calling `event.stopPropagation()` on modifier/non-left clicks so `<el-menu router>` no longer navigates the current tab when opening a link in a new tab.
- Added `--ping` (`-p`) flag to [jumpcheck.sh](./jumpcheck.sh) for end-to-end healthcheck (`docker service ls --format '{{.Name}} {{.Replicas}}'` over the active `ControlMaster` socket without opening a new login).
- Added token expiry cache (`~/.ssh/cm/jumpserver_cache.json`, no password stored) to [jumplogin.sh](./jumplogin.sh) (`./jumplogin.sh <uuid> <password> [expired]`) and added [jumpcheck.sh](./jumpcheck.sh) to check token expiration and local `ControlMaster` socket status without attempting SSH login.
- Added [jumplogin.sh](./jumplogin.sh) (`./jumplogin.sh <token> <password>`) to refresh `Host jumpserver-docker` in `~/.ssh/config`, open a persistent SSH `ControlMaster` socket via `expect`, and ensure Docker context `jumpserver` is ready.
- Fixed insurance breakdown rate display in [ProformaInvoice.vue](./vue/src/components/ProformaInvoice.vue) so `insurance_rate` (already in percentage, e.g. `0.0115` for `0.0115%`) is no longer multiplied by `100` again.
- Added `NormalizeActivityCategory` in [activity.go](./gin/apps/server/services/activity.go) (with unit tests in [activity_test.go](./gin/apps/server/services/activity_test.go)) to automatically normalize `Jewelery` / `Jewelry` and `Gold Jewelery` / `Gold Jewelry` to `Jewellery` and `Gold Jewellery` during Activity Create, Update, and Excel Import.
- Improved timeout/cancel error messages in `ScrapeKMK`, `ScrapeJISDOR`, `PrefetchRates` ([exchange_rate.go](./gin/apps/server/services/exchange_rate.go)), `proforma` service ([proforma.go](./gin/apps/server/services/proforma.go)), and HTTP handlers ([handlers/proforma.go](./gin/apps/server/handlers/proforma.go)) to return specific context such as `timeout: when get currency rate from https://fiskal.kemenkeu.go.id/informasi-publik/kurs-pajak?date=YYYY-MM-DD` (HTTP 504 on `DeadlineExceeded`, 408 on `Canceled`).
- Added multi-select `commodity` filter to Proforma Invoice (matches `activities.category` case-insensitively on backend `LOWER(TRIM(COALESCE(category, ''))) IN (...)`, supports repeated/comma-separated query params in `/api/v1/proforma/generate` and `/api/v1/proforma/report`, and adds abortable commodity dropdown in [ProformaInvoice.vue](./vue/src/components/ProformaInvoice.vue) backed by `commodityService.list()`).
- Refactored `clients` to move `weight_type`, `troyounce_rate`, and `inst_combine` into a new `client_shipment` table (`id`, `client_id`, `shipment` enum `export`/`import`/`domestic`, `weight_type`, `troyounce_rate`, `inst_combine`) with automatic backfill of all 3 shipment rows per existing client and column drop on `clients`. Added `shipment` (`shipment_type` enum `export`/`import`/`domestic`, NOT NULL default `domestic`) to `quotations` with automatic backfill from `shipping_method` / `quotation_no` (`EX` -> `export`, `IM` -> `import`). Updated `proforma.go` and `activity_crawl_filter.go` to read per-shipment client config, updated Vue UI ([ClientManagement.vue](./vue/src/components/ClientManagement.vue), [ProformaInvoice.vue](./vue/src/components/ProformaInvoice.vue), [QuotationManagement.vue](./vue/src/components/QuotationManagement.vue), and types), and updated unit/e2e tests.
- Fixed HAProxy 3.5.1 config startup crash (`invalid args in converter 'word' : Empty separators list`) in [production/gateway/haproxy.cfg](./production/gateway/haproxy.cfg) by replacing `var(txn.client_ip),word(1,',')` with `req.hdr_ip(X-Forwarded-For,1)` (trusted proxy) / `src` fallback and guarding `track-sc0` with `{ var(txn.client_ip_clean) -m found }`. Validated with `haproxy -c` (exit 0).
- Added safe HAProxy `stick-table` (`gpc0_rate(10s)`) scanner protection in [production/gateway/haproxy.cfg](./production/gateway/haproxy.cfg) that only counts HAProxy-rejected scanner/probe/no-token requests and never blocks authenticated users, `OPTIONS`, `/auth/login`, `/auth/refresh`, ping endpoints, or backend API 404s.
- Extended HAProxy `is_scanner` and `probe_files` ACLs in [production/gateway/haproxy.cfg](./production/gateway/haproxy.cfg) with scanner extensions (`do|action|ashx|cgi|ini|conf|yml|yaml`) and prefixes (`/h5`, `/wap`, `/mt5`, `/public`, `/static`, `/admin`, `/geweb`) observed in `data/scanner.log`.
- Hardened gateway `/tmp` tmpfs mount (`size=16m`, `mode=01777`) in [production/docker-stack.gateway.yml](./production/docker-stack.gateway.yml) and applied to `bgs_gateway_gateway` and `bgs_prod_gateway_gateway`.
- Fixed HAProxy gateway crash (`Read-only file system [/tmp/haproxy.sock]`) on Swarm by replacing unsupported `tmpfs: [/tmp]` with Swarm-compatible `volumes: [{type: tmpfs, target: /tmp}]` in [production/docker-stack.gateway.yml](./production/docker-stack.gateway.yml) and adding `--mount-add type=tmpfs,destination=/tmp` to both `bgs_gateway_gateway` and `bgs_prod_gateway_gateway`.
- Updated HAProxy scanner tarpit rule in [production/gateway/haproxy.cfg](./production/gateway/haproxy.cfg) to `http-request tarpit deny_status 404 if is_scanner` so blocked scanner probes return `404` instead of default `500`.
- Added [vue/scripts/deploy-expect.sh](./vue/scripts/deploy-expect.sh) for deploying Vue builds via Jump Server SFTP (`expect`, default `akbar.herlambang@10.228.2.26:2222`) with configurable `PREFIX_JUMP` (`/DEFAULT/04-BGS/id-siji-bgs/mnt/webgate/{dev,prod}`).
- Added `--skip-health` flag (`SKIP_HEALTH=true`) to [production/release.sh](./production/release.sh) to allow skipping the post-deploy `curl /api/ping` health check when `PING_HOST` is not directly reachable from the deployer machine.
- Styled `el-select` status filter tags and dropdown options in [vue/src/components/QuotationManagement.vue](./vue/src/components/QuotationManagement.vue) with colored `<el-tag>` matching the table `Status` column (`getStatusTagType`).
- Mapped 21 nested quotations, Service Agreements, Change Orders, LOI, and BOQ from `/Users/xicond/Downloads/Quoatation` (`#228–#248`) into separate Excel workbooks in [data/quotations_batch/](./data/quotations_batch/):
  - [228_802_ANTAM_REVII.xlsx](./data/quotations_batch/228_802_ANTAM_REVII.xlsx) (`802/COM-DOM/I-XII2026/ANTAM-REVII` — PT Aneka Tambang Tbk, 82 routes)
  - [229_346_PEGADAIAN_REV2.xlsx](./data/quotations_batch/229_346_PEGADAIAN_REV2.xlsx) (`346/COM-DOM/X2024/PEGADAIAN – REV II` — PT Pegadaian, 41 routes)
  - [230_655_PELSART_REV1.xlsx](./data/quotations_batch/230_655_PELSART_REV1.xlsx) (`655/COM-DOM/I2026/PTK-REV I` — PT Pelsart Tambang Kencana, 4 routes)
  - [231_7917-1_PELSART_AMD1.xlsx](./data/quotations_batch/231_7917-1_PELSART_AMD1.xlsx) (`7917-1/CRG-PTK/VII/26` — PT Pelsart Tambang Kencana Amd 1, 5 routes)
  - [232_543_VERONIQUE_SUB_JFK.xlsx](./data/quotations_batch/232_543_VERONIQUE_SUB_JFK.xlsx) (`543/COM-EX/VII2025/VERONIQUE` — PT VERONIQUE INDONESIA, 2 routes)
  - [233_568_HARTADINATA_BSI.xlsx](./data/quotations_batch/233_568_HARTADINATA_BSI.xlsx) (`568/COM-DOM/VIII2025/HA` — PT Hartadinata Abadi Tbk, 1 route)
  - [234_980_HARTADINATA_BSI.xlsx](./data/quotations_batch/234_980_HARTADINATA_BSI.xlsx) (`980/COM-DOM/X2026/HA` — PT Hartadinata Abadi Tbk, 2 routes)
  - [235_648_AMNT_SILVER_TRUCKING.xlsx](./data/quotations_batch/235_648_AMNT_SILVER_TRUCKING.xlsx) (`648/COM-DOM/XII2025/AMNT` — PT Amman Mineral Nusa Tenggara, 2 routes)
  - [236_871_AMNT_CO05_GOLD_DOM.xlsx](./data/quotations_batch/236_871_AMNT_CO05_GOLD_DOM.xlsx) (`871/COM-DOM/VII2026/AMNT` — PT Amman Mineral Nusa Tenggara CO#05, 1 route)
  - [237_691_AURORA_SUB_HKG.xlsx](./data/quotations_batch/237_691_AURORA_SUB_HKG.xlsx) (`691/COM-EX/II2026/APM` — Aurora Precious Metal, 1 route)
  - [238_786.1_AURORA_DJ_HKG.xlsx](./data/quotations_batch/238_786.1_AURORA_DJ_HKG.xlsx) (`786.1/COM-EX/XI2026/ARR` — Aurora Precious Metal, 2 routes)
  - [239_795_IGG_REV3.xlsx](./data/quotations_batch/239_795_IGG_REV3.xlsx) (`795/COM-EX/X2026/IGG-REV III` — PT Indo Global Gold, 3 routes)
  - [240_821_IPI_DXB.xlsx](./data/quotations_batch/240_821_IPI_DXB.xlsx) (`821/COM-EX/VI2026/IPI` — PT Indo Prosperity International, 2 routes)
  - [241_767_KINESIS_BTH_CGK.xlsx](./data/quotations_batch/241_767_KINESIS_BTH_CGK.xlsx) (`767/COM-DOM/IV2026/KINESIS` — KINESIS, 1 route)
  - [242_991_KINESIS_BTH_SIN.xlsx](./data/quotations_batch/242_991_KINESIS_BTH_SIN.xlsx) (`991/COM-DOM/X2026/KINESIS` — KINESIS, 2 routes)
  - [243_784_TREASURY_ILP.xlsx](./data/quotations_batch/243_784_TREASURY_ILP.xlsx) (`784/COM-DOM/V2026/TREASURY` — PT Indo Logam Pratama, 14 routes)
  - [244_882_JIN_HUANG_SILVER.xlsx](./data/quotations_batch/244_882_JIN_HUANG_SILVER.xlsx) (`882/COM-EX/VII2026/JH` — Jin Huang, 4 routes)
  - [245_7426_JINSUNG_SA.xlsx](./data/quotations_batch/245_7426_JINSUNG_SA.xlsx) (`7426/CRG-JinSung/IX/24` — Jin Sung International Pte. Ltd., 3 routes)
  - [246_7883_PETS_PANI_SA.xlsx](./data/quotations_batch/246_7883_PETS_PANI_SA.xlsx) (`7883/CRG-PETS/III/26` — PT Puncak Emas Tani Sejahtera, combined with LOI/PETS/014, 4 routes)
  - [247_SM2400171_FREEPORT_CO.xlsx](./data/quotations_batch/247_SM2400171_FREEPORT_CO.xlsx) (`SM2400171-001 (CO#01-03)` — PT Freeport Indonesia, combined CO#01–03, 9 routes)
  - [248_025_EAI_ANTAM_BOQ.xlsx](./data/quotations_batch/248_025_EAI_ANTAM_BOQ.xlsx) (`025/EAI/PROC-TU.308/2026.07` — PT Emas Antam Indonesia, 6 routes)
- Updated `Base Charge` `Charge Matrix` from `per_trip` to `per_shipment` in [Quotation_Mogems_Putri_International_849.xlsx](./data/Quotation_Mogems_Putri_International_849.xlsx) to match Mogems Proforma single `BASE CHARGE` column.
- Documented regional `Origin` / `Destination` aliases (`Jabodetabek`, `Jadetabek`, `Jabotabek`) in [GUIDE.md](./GUIDE.md) and in the exported Excel `Instructions` sheet ([gin/apps/server/services/quotation_excel.go](./gin/apps/server/services/quotation_excel.go)).
- Excluded unchecked selectable activity rows from `SubTotal`, `VAT 1.1%`, `VAT 11%`, `Total`, per-column footer totals, and IDR dual footer in [vue/src/components/ProformaInvoice.vue](./vue/src/components/ProformaInvoice.vue), styling excluded rows with full-row strikethrough and dimmed opacity.
- Mapped quotation images from `Qoutation` sheet of [2026 - Agincourt Resources (Domestic).xlsx](./data/All%20Proforma%20Sample/2026%20-%20Agincourt%20Resources%20(Domestic).xlsx) (`Handling and Transport of Dore and Bullion - AMD - A` & `Temporary Service Order No. 4712/T-CRG-AR/III/14`) to Excel template:
  - [227_4712_AGINCOURT_DOMESTIC.xlsx](./data/quotations_batch/227_4712_AGINCOURT_DOMESTIC.xlsx) (`4712/T-CRG-AR/III/14 (AMD-A)` — PT. Agincourt Resources, 6 routes, 16 rows)
- Added `visibilitychange` (when tab becomes visible) and `online` event listeners in [vue/src/pwa.ts](./vue/src/pwa.ts) to trigger immediate `registration.update()` checks.
- Restored bi-directional `Jabodetabek` regional alias matching and added `Jadetabek` and `Jabotabek` in PostgreSQL `is_city_match` stored function ([gin/apps/server/database/migration.go](./gin/apps/server/database/migration.go)) and updated matching tests.
- Mapped 8 expired quotation & Service Agreement rate files from `/Users/xicond/Downloads/00. quote` (`#219–#226`, plus `447` & `449` AMNT already in `#201` & `#203`) to separate Excel workbooks in [data/quotations_batch/](./data/quotations_batch/):
  - [219_0379_PAMAPERSADA.xlsx](./data/quotations_batch/219_0379_PAMAPERSADA.xlsx) (`0379rev.1/IAY/PMPN-SL(19Loc)/VI/2026` — PT Pamapersada Nusantara, 12 routes)
  - [220_0409_TSC_JKT_CILEGON.xlsx](./data/quotations_batch/220_0409_TSC_JKT_CILEGON.xlsx) (`0409rev.1/IAY/TSC-SL(JKT-CILEGON)/VI/2026` — PT Tirta Samudera Caraka, 1 route)
  - [221_0231_BAHARI_LAJU.xlsx](./data/quotations_batch/221_0231_BAHARI_LAJU.xlsx) (`0231/IAY/BLA-SL/IV/2026` — PT Bahari Laju Anugerah, 1 route)
  - [222_119_PPC_BERKAT.xlsx](./data/quotations_batch/222_119_PPC_BERKAT.xlsx) (`119/COM-IM/V2024/PPC` — PT PPC Berkat Indonesia, 1 route)
  - [223_461_MSM_CRUCIBLE.xlsx](./data/quotations_batch/223_461_MSM_CRUCIBLE.xlsx) (`461/COM-DOM/IV2025/MSM` — PT Meares Soputan Mining, 3 routes)
  - [224_7533_AMNT_SA.xlsx](./data/quotations_batch/224_7533_AMNT_SA.xlsx) (`7533/CRG-AMNT/I/25` — PT Amman Mineral Nusa Tenggara, 20 routes)
  - [225_6622_AGINCOURT_SA.xlsx](./data/quotations_batch/225_6622_AGINCOURT_SA.xlsx) (`6622/INTL-CRG-AR/VI/22` — PT Agincourt Resources, 3 routes)
  - [226_6833_MSM_TTN_SA.xlsx](./data/quotations_batch/226_6833_MSM_TTN_SA.xlsx) (`6833/INTL-CRG-BSI/III/23` — PT Meares Soputan Mining & PT Tambang Todano Nusajaya, 6 routes)
- Mapped 14 non-expired quotation & contract/LOA rate files from `/Users/xicond/Downloads/00. quote` (`#205–#218`, skipping expired quotations/SAs, Proforma Billing `.xlsx`, Official Service Receipt `DomJan.012026.PDF`, empty `Rate` sheet `10. 2026 - Sulawesi Terang Marinusa Final.xlsx`, and legal-only amendments/contracts without rate tables) to separate Excel workbooks in [data/quotations_batch/](./data/quotations_batch/):
  - [205_759_SCC_REV01.xlsx](./data/quotations_batch/205_759_SCC_REV01.xlsx) (`759/COM-DOM/IV2026/SCC. Rev01` — PT SULAWESI CAHAYA CEMERLANG, 17 routes)
  - [206_843_CBDS_REV01.xlsx](./data/quotations_batch/206_843_CBDS_REV01.xlsx) (`843/COM-DOM/VI2026/CBDS.Rev01` — PT CAKRA BESTARI DINAMIKA SWADAYA, 16 routes)
  - [207_848_MOGEMS_REV01.xlsx](./data/quotations_batch/207_848_MOGEMS_REV01.xlsx) (`848/COM-DOM/VI2026/MRA.Rev01` — PT MOGEMS PUTRI INTERNATIONAL, 17 routes)
  - [208_857_CPM_REV01.xlsx](./data/quotations_batch/208_857_CPM_REV01.xlsx) (`857/COM-DOM/VI2026/CPM-REV I` — PT Citra Palu Minerals, 4 routes)
  - [209_878_LUVITASINDO.xlsx](./data/quotations_batch/209_878_LUVITASINDO.xlsx) (`878/COM-DOM/VII2026/LUVITASINDO` — PT LUVITASINDO, 1 route)
  - [210_883_MSM_REV01.xlsx](./data/quotations_batch/210_883_MSM_REV01.xlsx) (`883/COM-DOM/VII2026/MSM – REV I` — PT Meares Soputan Mining, 3 routes)
  - [211_927_MTJ_BDO_DPS.xlsx](./data/quotations_batch/211_927_MTJ_BDO_DPS.xlsx) (`927/COM-DOM/VIII2026/MTJ` — MT Jewellery, 1 route)
  - [212_972_SMM_JKT_VAULT.xlsx](./data/quotations_batch/212_972_SMM_JKT_VAULT.xlsx) (`972/COM-DOM/X2026/SMM` — PT Swarnim Murni Mulia, 1 route)
  - [213_973_MOGEMS_BALI_CILACAP.xlsx](./data/quotations_batch/213_973_MOGEMS_BALI_CILACAP.xlsx) (`973/COM-DOM/X2026/MRA` — PT MOGEMS PUTRI INTERNATIONAL, 1 route)
  - [214_985_BNI_JKT_METRO.xlsx](./data/quotations_batch/214_985_BNI_JKT_METRO.xlsx) (`985/COM-DOM/X2026/BNI` — PT. Bank Negara Indonesia (Persero) Tbk, 2 routes)
  - [215_769_BNP_DELIVERY_VAULT.xlsx](./data/quotations_batch/215_769_BNP_DELIVERY_VAULT.xlsx) (`769/COM-DOM/IV/BNP` — PT Bitmax Nusantara Pratama, 1 route)
  - [216_015_BSI_3RD_AMD.xlsx](./data/quotations_batch/216_015_BSI_3RD_AMD.xlsx) (`015/BSI-SITE/SRVC/III/2022 (3rd Amd)` — PT Bumi Suksesindo, 4 routes)
  - [217_7659_SAMPOERNA_GOLD.xlsx](./data/quotations_batch/217_7659_SAMPOERNA_GOLD.xlsx) (`7659/CRG-SGI/IV/26` — PT SAMPOERNA GOLD INDONESIA, 1 route)
  - [218_26CRS0141_UOB_LOA_CARGO.xlsx](./data/quotations_batch/218_26CRS0141_UOB_LOA_CARGO.xlsx) (`26/CRS/0141` — PT Bank UOB Indonesia, 1,666 cargo delivery routes)
- Updated quotation `status` filter to support array/multi-select (`[]string` in `gin/apps/server`, empty = all statuses without filtering) with default `['Issued', 'Accepted']` in `vue/src/components/QuotationManagement.vue`.
- Mapped 8 PT Amman Mineral Nusa Tenggara (AMNT) quotation PDFs (`#197–#204`) to separate Excel workbooks in [data/quotations_batch/](./data/quotations_batch/):
  - [197_959_AMNT_VAULTING.xlsx](./data/quotations_batch/197_959_AMNT_VAULTING.xlsx) (`959/COM-INT/IX2026/AMNT` — Vaulting & Storage in Dubai, Zurich, and Hong Kong)
  - [198_646-02_AMNT_SILVER_AIR_INTL.xlsx](./data/quotations_batch/198_646-02_AMNT_SILVER_AIR_INTL.xlsx) (`646-02/COM-EX/XII2025/AMNT` — Silver Air International & Interline, 25 routes)
  - [199_264_AMNT_GOLD_EXPORT.xlsx](./data/quotations_batch/199_264_AMNT_GOLD_EXPORT.xlsx) (`264/COM-EX/VIII2024/AMNT` — Gold Export from Jakarta, 7 routes)
  - [200_279_AMNT_GOLD_DOMESTIC.xlsx](./data/quotations_batch/200_279_AMNT_GOLD_DOMESTIC.xlsx) (`279/COM-DOM/VIII2024/AMNT` — Gold Domestic, 11 routes)
  - [201_447_AMNT_AIR_INTL.xlsx](./data/quotations_batch/201_447_AMNT_AIR_INTL.xlsx) (`447/COM-EX/III2025/AMNT` — Silver Air International from Jakarta, 9 routes)
  - [202_448_AMNT_VESSEL_DOM_INTL.xlsx](./data/quotations_batch/202_448_AMNT_VESSEL_DOM_INTL.xlsx) (`448/COM-EX/III2025/AMNT` — Silver Vessel Domestic & International, 23 routes)
  - [203_449_AMNT_AIR_DOMESTIC.xlsx](./data/quotations_batch/203_449_AMNT_AIR_DOMESTIC.xlsx) (`449/COM-DOM/III2025/AMNT` — Silver Air Domestic Benete - Surabaya)
  - [204_526_AMNT_BDO_BENETE.xlsx](./data/quotations_batch/204_526_AMNT_BDO_BENETE.xlsx) (`526/COM-DOM/VI2025/AMNT` — Gold Air Domestic Bandung - Benete)
- Mapped Batch 10 (final 16 unique quotation PDFs from `/Users/xicond/Downloads/QUOTATION`, `#181–#196`, completing all 219 top-level PDFs; skipping `106812300069 POD import UBS glory 10-03-2025.pdf` [POD/HAWB], `407` [already `#42`], `659` [already `#159`], `SIN-BDO-290925-01-01` [already `#170`], `456 SUB-NRT` duplicate, and `404` duplicate) to separate Excel workbooks in [data/quotations_batch/](./data/quotations_batch/):
  - [181_456_BAGONG_SUB_NRT.xlsx](./data/quotations_batch/181_456_BAGONG_SUB_NRT.xlsx) (`456/COM-EX/III2025/BSA` — PT. BAGONG SEJAHTERA ABADI)
  - [182_240_SMM_CGK_BKK.xlsx](./data/quotations_batch/182_240_SMM_CGK_BKK.xlsx) (`240/COM-EX/VII2024/SMM` — PT Swarnim Murni Mulia)
  - [183_599_1_KUM_BKK_BDO.xlsx](./data/quotations_batch/183_599_1_KUM_BKK_BDO.xlsx) (`599-1/COM-IM/XI2025/KUPM` — PT Karya Utama Putra Mandiri (YT Gold))
  - [184_371_FASHION_CGK_AMS.xlsx](./data/quotations_batch/184_371_FASHION_CGK_AMS.xlsx) (`371/COM-EX/2024/FASHION – REV II` — PT PASSION INDONESIA TRADING COMPANY)
  - [185_244_KEB_HANA_ICN_CGK.xlsx](./data/quotations_batch/185_244_KEB_HANA_ICN_CGK.xlsx) (`244/COM-IM/VII2024/KEB` — PT Bank KEB Hana Indonesia)
  - [186_578_CMK_HKG_CGK_REVI.xlsx](./data/quotations_batch/186_578_CMK_HKG_CGK_REVI.xlsx) (`578/COM-IM/IX2025/CMK-REV I` — CENTRAL MEGA KENCANA)
  - [187_622_CPM_SILVER_BKK.xlsx](./data/quotations_batch/187_622_CPM_SILVER_BKK.xlsx) (`622/COM-EX/XI2025/CPM` — PT Citra Palu Minerals)
  - [188_446_LOTUS_BDO_AMM.xlsx](./data/quotations_batch/188_446_LOTUS_BDO_AMM.xlsx) (`446/COM-EX/III2025/LOTUS` — PT Lotus Lingga Pratama)
  - [189_604_BSA_SUB_HKG.xlsx](./data/quotations_batch/189_604_BSA_SUB_HKG.xlsx) (`604/COM-EX/X2025/BSA` — PT Bagong Sejahtera Abadi)
  - [190_SM2400171_001_003_PTFI.xlsx](./data/quotations_batch/190_SM2400171_001_003_PTFI.xlsx) (`SM2400171-001-003` — PT FREEPORT INDONESIA)
  - [191_539_CVPM_SUB_NRT_KIX.xlsx](./data/quotations_batch/191_539_CVPM_SUB_NRT_KIX.xlsx) (`539/COM-EX/VII2025/CVPM` — CV PESONA MUTIARA)
  - [192_621_CPM_GOLD_BKK.xlsx](./data/quotations_batch/192_621_CPM_GOLD_BKK.xlsx) (`621/COM-EX/XI2025/CPM` — PT Citra Palu Minerals)
  - [193_PTFI_SILVER_ARGOR_20250813.xlsx](./data/quotations_batch/193_PTFI_SILVER_ARGOR_20250813.xlsx) (`PTFI-SWIFTRIDER-ARGOR-20250813` — PT Freeport Indonesia)
  - [194_SIN_BDO_170221_LOTUS.xlsx](./data/quotations_batch/194_SIN_BDO_170221_LOTUS.xlsx) (`SIN-BDO-170221-01` — PT Lotus Lingga)
  - [195_1236_BOLLORE_CGK_DIOR.xlsx](./data/quotations_batch/195_1236_BOLLORE_CGK_DIOR.xlsx) (`1236/SS/BLI-SL/XII/2022` — PT Bollore Logistics Indonesia)
  - [196_430_YTGOLD_SIN_BDO.xlsx](./data/quotations_batch/196_430_YTGOLD_SIN_BDO.xlsx) (`430/COM-EX/II2025/YTGold` — YT Gold)
- Mapped Batch 9 (20 quotation PDFs from `/Users/xicond/Downloads/QUOTATION`, `#161–#180`, splitting `jasa kirim brinks_250825_095756.pdf` into `553` & `559`, skipping `FMR-AGX-010` [email thread], `532` unsigned duplicate, `723 Adjusted Rate` & `701 REV II` duplicates, `404 NRT-HKG` duplicate, and already-mapped `594.1`, `341`, `701 REV III`, `613`, `543&700`, `531`, `673`, `696`, `695`, `748/747`, `453`) to separate Excel workbooks in [data/quotations_batch/](./data/quotations_batch/):
  - [161_349_LOTUS_BDO_NRT_REVI.xlsx](./data/quotations_batch/161_349_LOTUS_BDO_NRT_REVI.xlsx) (`349/COM-EX/X2024/LOTUS – REV I` — PT Lotus)
  - [162_542_CATZUKO_ICN_CGK.xlsx](./data/quotations_batch/162_542_CATZUKO_ICN_CGK.xlsx) (`542/COM-IM/VII2025/CATZUKO` — CATZUKO Pte. Ltd.)
  - [163_737_LOTUS_BDO_SGN.xlsx](./data/quotations_batch/163_737_LOTUS_BDO_SGN.xlsx) (`737/COM-EX/IV2026/LOTUS` — PT LOTUS LINGGA PRATAMA)
  - [164_744_WKI_PEK_CGK.xlsx](./data/quotations_batch/164_744_WKI_PEK_CGK.xlsx) (`744/COM-IM/IV2026/WKI` — PT Wahyu Kartumasindo International)
  - [165_575_KINESIS_BTH_SIN.xlsx](./data/quotations_batch/165_575_KINESIS_BTH_SIN.xlsx) (`575/COM-EX/IX2025/KINESIS` — KINESIS)
  - [166_553_ANTAM_JKT_SDA.xlsx](./data/quotations_batch/166_553_ANTAM_JKT_SDA.xlsx) (`553/COM-DOM/VI2025/ANTAM` — PT ANEKA TAMBANG)
  - [167_559_ANTAM_JKT_PNK_KOE_KTG.xlsx](./data/quotations_batch/167_559_ANTAM_JKT_PNK_KOE_KTG.xlsx) (`559/COM-DOM/VIII2025/ANTAM` — PT ANEKA TAMBANG)
  - [168_566_SWARNIM_CGK_ATQ.xlsx](./data/quotations_batch/168_566_SWARNIM_CGK_ATQ.xlsx) (`566/COM-EX/IX2025/SMM` — PT Swarnim Murni Mulia)
  - [169_611_UBS_SUB_DXB.xlsx](./data/quotations_batch/169_611_UBS_SUB_DXB.xlsx) (`611/COM-EX/XI2025/UBS` — PT Untung Bersama Sejahtera)
  - [170_SIN_BDO_290925_LOTUS.xlsx](./data/quotations_batch/170_SIN_BDO_290925_LOTUS.xlsx) (`SIN-BDO-290925-01-01` — PT Lotus Lingga)
  - [171_746_LMN_SIN_SUB.xlsx](./data/quotations_batch/171_746_LMN_SIN_SUB.xlsx) (`746/COM-IM/IV2026/LMN` — PT LOGAM MURNI NUSANTARA)
  - [172_724_KINGHALIM_SUB_DXB_MIA.xlsx](./data/quotations_batch/172_724_KINGHALIM_SUB_DXB_MIA.xlsx) (`724/COM-EX/III2026/KINGHALIM` — KING HALIM)
  - [173_532_PTFMI_DOM_EX_SILVER.xlsx](./data/quotations_batch/173_532_PTFMI_DOM_EX_SILVER.xlsx) (`532/COM-DOM&EX/VII2025/PTFMI` — PT Freeport Mining Indonesia)
  - [174_606_JTU_SIN_CGK.xlsx](./data/quotations_batch/174_606_JTU_SIN_CGK.xlsx) (`606/COM-IM/X2025/JTU` — PT Jardin Traco Utama)
  - [175_333_537_UBS_BACKDATE.xlsx](./data/quotations_batch/175_333_537_UBS_BACKDATE.xlsx) (`333 &537/502/COM-EX/BACKDATE/UBS` — PT UNTUNG BERSAMA SEJAHTERA)
  - [176_708_KUM_BDO_HKG.xlsx](./data/quotations_batch/176_708_KUM_BDO_HKG.xlsx) (`708/COM-EX/III2026/KUM` — PT Karya Utamaputra Mandiri)
  - [177_591_APM_GOLD_CGK_SUB_BDO_HKG.xlsx](./data/quotations_batch/177_591_APM_GOLD_CGK_SUB_BDO_HKG.xlsx) (`591/COM-EX/X2025/APM` — Aurora Precious Metal)
  - [178_489_AGINCOURT_DOM_EXIM.xlsx](./data/quotations_batch/178_489_AGINCOURT_DOM_EXIM.xlsx) (`489/COM-DOM-EXIM/VII2025/AR` — PT Agincourt Resources)
  - [179_584_SWARNIM_CGK_JABODETABEK.xlsx](./data/quotations_batch/179_584_SWARNIM_CGK_JABODETABEK.xlsx) (`584/COM-IM/IX2025/SMM` — PT Swarnim Murni Mulia)
  - [180_404_BAGONG_NRT_HKG.xlsx](./data/quotations_batch/180_404_BAGONG_NRT_HKG.xlsx) (`404/COM-EX/I2025/BSA` — PT Bagong Sejahtera Abadi)
- Mapped Batch 8 (20 quotation PDFs from `/Users/xicond/Downloads/QUOTATION`, `#141–#160`, skipping `Invoice & Packing list rev.pdf` [not a quotation], `QUOTATION 563 - AMNT...pdf` [superseded by signed `(4)` copy], `Quotation 599 - KUM BKK-BDO GOLD.pdf` [duplicate of `#109`], and `740/COM-EX/V2026/ARR` [already mapped]) to separate Excel workbooks in [data/quotations_batch/](./data/quotations_batch/):
  - [141_202_LOTUS_CGK_BDO_Gold.xlsx](./data/quotations_batch/141_202_LOTUS_CGK_BDO_Gold.xlsx) (`202/COM/DOM/V2024/LLP` — PT Lotus Lingga Pratama)
  - [142_StoneX_SUB_ZRH_Gold.xlsx](./data/quotations_batch/142_StoneX_SUB_ZRH_Gold.xlsx) (`16/FEB/2024/STONEX-SUB-ZRH` — StoneX)
  - [143_193_YLG_CGK_SUB_HKG.xlsx](./data/quotations_batch/143_193_YLG_CGK_SUB_HKG.xlsx) (`193/COM-EX/IV2024/YLG` — YLG Bullion Singapore Pte Ltd)
  - [144_144_UBS_SUB_YYZ.xlsx](./data/quotations_batch/144_144_UBS_SUB_YYZ.xlsx) (`144/COM-EX/II2024/UBS` — PT Untung Bersama Sejahtera)
  - [145_863_EMA_CGK_HKG.xlsx](./data/quotations_batch/145_863_EMA_CGK_HKG.xlsx) (`863/COM-EX/XI2026/EMA-REV I` — PT EMAS MURNI ASLI)
  - [146_1003_UBSGOLD_SUB_SDQ.xlsx](./data/quotations_batch/146_1003_UBSGOLD_SUB_SDQ.xlsx) (`1003/COM-EX/XI2026/UBSGOLD.Rev02` — PT UNTUNG BERSAMA SEJAHTERA)
  - [147_688_JH_CGK_KUL.xlsx](./data/quotations_batch/147_688_JH_CGK_KUL.xlsx) (`688/COM-EX/II2026/JH` — Jin Huang Bullion Pte Ltd)
  - [148_723_LOTUS_EXPORT.xlsx](./data/quotations_batch/148_723_LOTUS_EXPORT.xlsx) (`723/COM-EX/III2026/LOTUS` — PT LOTUS LINGGA PRATAMA)
  - [149_519_LOTUS_CGK_BDO.xlsx](./data/quotations_batch/149_519_LOTUS_CGK_BDO.xlsx) (`519/COM-DOM/VI2025/LOTUS` — PT Lotus Lingga Pratama)
  - [150_401_BGS_KOREA_SUB_ICN.xlsx](./data/quotations_batch/150_401_BGS_KOREA_SUB_ICN.xlsx) (`401/COM-EX/I2025/BGS KOREA` — BGS KOREA)
  - [151_538_SJU_HKG_SUB.xlsx](./data/quotations_batch/151_538_SJU_HKG_SUB.xlsx) (`538/COM-IM/VII2025/SJU` — PT SIMBA JAYA UTAMA)
  - [152_739_BAGONG_SUB_NRT.xlsx](./data/quotations_batch/152_739_BAGONG_SUB_NRT.xlsx) (`739/COM-EX/IV2026/BAGONG.Rev01` — PT BAGONG SEJAHTERA ABADI)
  - [153_594_SJU_HKG_SUB_REVI.xlsx](./data/quotations_batch/153_594_SJU_HKG_SUB_REVI.xlsx) (`594/COM-IM/X2025/SJU-REV I` — PT SIMBA JAYA UTAMA)
  - [154_591_APM_CGK_SUB_BDO_HKG.xlsx](./data/quotations_batch/154_591_APM_CGK_SUB_BDO_HKG.xlsx) (`591/COM-EX/X2025/APM` — Aurora Precious Metal)
  - [155_712_JTU_CGK_SIN.xlsx](./data/quotations_batch/155_712_JTU_CGK_SIN.xlsx) (`712/COM-EX/III2026/JTU` — PT Jardin Traco Utama)
  - [156_633_JH_CGK_BDO_BKK_HKG_DXB.xlsx](./data/quotations_batch/156_633_JH_CGK_BDO_BKK_HKG_DXB.xlsx) (`633/COM-EX/XI2025/JH` — Jin Huang Bullion Pte Ltd)
  - [157_587_UBS_SUB_DXB_TIB.xlsx](./data/quotations_batch/157_587_UBS_SUB_DXB_TIB.xlsx) (`587/COM-TIB/IX2025/UBS` — PT Untung Bersama Sejahtera)
  - [158_556_JTU_HKG_CGK_REVI.xlsx](./data/quotations_batch/158_556_JTU_HKG_CGK_REVI.xlsx) (`556/COM-IM/VIII2025/JTU-REV I` — PT Jardin Traco Utama)
  - [159_659_UBS_SUB_VCE_TIB.xlsx](./data/quotations_batch/159_659_UBS_SUB_VCE_TIB.xlsx) (`659/COM-EX(TIB/TEB)/XII2025/UBS` — PT Untung Bersama Sejahtera)
  - [160_563_AMNT_LOP_ZRH.xlsx](./data/quotations_batch/160_563_AMNT_LOP_ZRH.xlsx) (`563/COM-EX/VIII2025/AMNT` — PT AMMAN Mineral Nusa Tenggara, Tbk)
- Mapped Batch 7 (20 quotation PDFs from `/Users/xicond/Downloads/QUOTATION`, `#121–#140`, skipping `Quotation KING HALIM - DXB DTD DTA.pdf` duplicate of `557`, `Quotation Jordan_0001 (1).pdf` duplicate of `416`, and `Quote 248` original superseded by `Quote 248 REV I`) to separate Excel workbooks in [data/quotations_batch/](./data/quotations_batch/):
  - `121_140_CIMB_TNJ_SIN.xlsx` (`140/COM-EX/II2024/CIMB`)
  - `122_286_LOTUS_BDO_KUL.xlsx` (`286/COM-EX/VIII2024/LOTUS`)
  - `123_206_RIM_PKU_ATQ.xlsx` (`206/COM-EX/V2024/RIM`)
  - `124_387_SIMBA_SUB_BKK.xlsx` (`387/COM-EX/XII2024/SJU`)
  - `125_119_PPC_SIN_CGK_JAN2024_REVI.xlsx` (`119/COM-IM/I2024/PPC`)
  - `126_708_KUM_BDO_HKG_DTA.xlsx` (`708/COM-EX/III2026/KUM`)
  - `127_136_MSM_SUB_BDO_BKK.xlsx` (`136/COM-EX/II2024/MSM`)
  - `128_326_JASUINDO_ICN_SUB_REVII.xlsx` (`326/COM-IM/IX2024/Jasuindo – REV II`)
  - `129_792_LOTUS_BDO_YYZ.xlsx` (`792/COM-EX/V2026/LOTUS`)
  - `130_802_KUM_BKK_BDO.xlsx` (`802/COM-IM/V2026/KUM`)
  - `131_572_KINGHALIM_SUB_JFK.xlsx` (`572/COM-EX/VIII2025/KH`)
  - `132_335_BSA_SUB_HKG_REVI.xlsx` (`335/COM-EX/X2024/BSA – REV I`)
  - `133_187_STONEX_SUB_ZRH_REVI.xlsx` (`187/COM-EX/IV2024/StoneX`)
  - `134_797_LOTUS_BDO_NRT_REV01.xlsx` (`797/COM-EX/V2026/LOTUS. Rev01`)
  - `135_137_SGI_CGK_DXB.xlsx` (`137/COM-EX/II2024/SGI`)
  - `136_191_STONEX_CGK_ZRH.xlsx` (`191/COM-EX/IV2024/StoneX`)
  - `137_093_GIMT_CGK_HYD_MAA.xlsx` (`093/COM-EX/XII2023/GIMT`)
  - `138_903_UBSGOLD_SUB_HKG_REV02.xlsx` (`903/COM-EX/VIII2026/UBS.Rev02`)
  - `139_163_BSA_SUB_NRT.xlsx` (`163/COM-EXIM/III2024/BSA`)
  - `140_248_JINSUNG_CGK_BKK_REVI.xlsx` (`248/COM-EX/VI2024/Jin Sung – Rev I`)
- Mapped Batch 6 (20 quotation PDFs from `/Users/xicond/Downloads/QUOTATION`, `#101–#120`, skipping `749` duplicate of `#85` and `Quotation MJKT - DXB_0001 (1).pdf` duplicate of `Quotation KH JKT - DXB_0001 (1).pdf`) to separate Excel workbooks in [data/quotations_batch/](./data/quotations_batch/):
  - `101_099_JTP_PEK_SUB.xlsx` (`099/COM-IM/XII2023/JTP`)
  - `102_601_LLP_HKG_BDO.xlsx` (`601/COM-IM/X2025/LLP`)
  - `103_557_KINGHALIM_MOJOKERTO_DXB.xlsx` (`557/COM-EX/VIII2025/KH`)
  - `104_864_HARTADINATA_BDO_HKG_DDB.xlsx` (`864/COM-EX/VII2026/HRTA`)
  - `105_145_UBS_SUB_YYZ.xlsx` (`145/COM-EX/II2024/UBS`)
  - `106_072_AGINCOURT_CGK_BDO_SUB.xlsx` (`072/COM/DOM/XI2023/PTAR`)
  - `107_764_KUM_BDO_HKG_REV01.xlsx` (`764/COM-EX/IV2026/KUM.Rev01`)
  - `108_189_STONEX_CGK_MEL.xlsx` (`189/COM-EX/IV2024/StoneX`)
  - `109_599_KUM_BKK_BDO.xlsx` (`599/COM-IM/X2025/KUPM`)
  - `110_062_KEBHANA_ICN_CGK.xlsx` (`062/COM-IM/X2023/KEB`)
  - `111_164_GD_CGK_MUC.xlsx` (`164/COM-EX/III2024/G&D`)
  - `112_751_CMK_CGK_HKG_DDB.xlsx` (`751/COM-EX/IV2026/CMK`)
  - `113_807_LOTUS_BDO_HKG_REV02.xlsx` (`807/COM-EX/VII2026/LOTUS. Rev02`)
  - `114_793_LOTUS_BDO_MEX.xlsx` (`793/COM-EX/V2026/LOTUS`)
  - `115_788_UBSGOLD_SUB_SIN_REV02.xlsx` (`788/COM-EX/V2026/UBSGOLD.Rev02`)
  - `116_799_LOTUS_BDO_SUB_LAX.xlsx` (`799/COM-EX/V2026/LOTUS`)
  - `117_770_KINGHALIM_SIN_SUB.xlsx` (`770/COM-IM/IV2026/KINGHALIM`)
  - `118_119_PPC_SIN_CGK_REVI.xlsx` (`119/COM-IM/V2024/PPC`)
  - `119_416_KINGHALIM_MOJOKERTO_AMM.xlsx` (`416/COM-EX/I2025/KH`)
  - `120_656_BSI_CGK_BKK.xlsx` (`656/COM-EX/XII2025/BSI`)
- Mapped Batch 5 (20 quotation PDFs from `/Users/xicond/Downloads/QUOTATION`, `#81–#100`, skipping `333 (1) (1)` duplicate) to separate Excel workbooks in [data/quotations_batch/](./data/quotations_batch/):
  - `81_333_UBS_SUB_AMM.xlsx` (`333/COM-EX/X2024/UBS – REV II`), `82_299_1_BOLLORE_CGK_CDG.xlsx` (`299.1/COM-EX-IM/IX2024/BOLLORE`), `83_249_JINSUNG_CGK_TPE.xlsx` (`249/COM-EX/VI2024/Jin Sung`), `84_807_LOTUS_BDO_HKG.xlsx` (`807/COM-EX/V2026/LLP`), `85_749_BABA_SUB_DARTMOUTH.xlsx` (`749/COM-EX/IV2026/BPM`), `86_315_CITIBANK_DOM.xlsx` (`315/COM-DOM/IX2024/CITI`), `87_228_KUM_BDO_JFK.xlsx` (`228/COM-EX/VI2024/KUM`), `88_969_CEVA_GVA_CDG_REV01.xlsx` (`969/COM-EX/IX2026/CEVA.Rev01`), `89_796_UBS_SUB_SYD_REV01.xlsx` (`796/COM-EX/V2026/UBSGOLD.Rev01`), `90_YLG_18SEP2024_SIN_HKG.xlsx` (`YLG-20240918`), `91_165_GD_MUC_CGK.xlsx` (`165/COM-IM/V2024/G&D`), `92_276_HARTADINATA_BDO_HKG_TIB.xlsx` (`276/COM-EX/VIII2024/HA`), `93_313_YTGOLD_BDO_MXP.xlsx` (`313/COM-IM/IX2024/YTGold – REV I`), `94_190_STONEX_CGK_LHR.xlsx` (`190/COM-EX/IV2024/StoneX`), `95_374_SMM_CGK_BKK.xlsx` (`374/COM-EX/XI2024/SMM`), `96_594_SJU_HKG_SUB.xlsx` (`594/COM-IM/X2025/SJU`), `97_253_MT_JEWELRY_BDO_SIN.xlsx` (`253/COM-EX/VI2024/MT`), `98_766_LOTUS_BCN_SYD_NRT_REV01.xlsx` (`766/COM-EX/IV2026/LOTUS.Rev01`), `99_806_LINO_HKG_CGK_BDO.xlsx` (`806/COM-IM/V2026/LPM`), `100_291_BGSSIN_DPS_SIN.xlsx` (`291/COM-EX/VIII2024/BGSSIN`).

- Mapped Batch 4 (20 quotation PDFs from `/Users/xicond/Downloads/QUOTATION`, `#61–#80`, skipping `453 (1)` duplicate) to separate Excel workbooks in [data/quotations_batch/](./data/quotations_batch/):
  - `61_JKTSIN_01042022_ICBC_GOLD.xlsx` (`JKTSIN-01042022-01-GOLD`), `62_466_HWT_DXB_SUB_REV1.xlsx` (`466/COM-DOM/IV2025/HWT – REV I`), `63_475_TIME_JKT_SUB.xlsx` (`475/COM-DOM/IV2025/TIME`), `64_516_NIKIJOYO_SIN_CGK.xlsx` (`516/COM-IM/VI2025/NIKIJOYO`), `65_SJL_SUB_DPS.xlsx` (`SJL-SUB-DPS-20251201`), `66_454_YTGOLD_CC_CGK_BDO.xlsx` (`454/COM-DOM/III2025/YTGOLD`), `67_350_UBS_SUB_YQB.xlsx` (`350/COM-EX/X2024/UBS`), `68_473_BGSHKG_CGK_HKG.xlsx` (`473/COM-EX/IV2025/BGSHKG`), `69_492_KNI_BTG_FRA.xlsx` (`492/COM-EX/V2025/KNI`), `70_413_UBS_HKG_IST_TIB.xlsx` (`413/COM-EX/I2025/UBS – REV I`), `71_JKTSIN_01042022_ICBC_SILVER.xlsx` (`JKTSIN-01042022-01-SILVER`), `72_543_VERONIQUE_SUB_JFK.xlsx` (`543/COM-EX/VII2025/VERONIQUE`), `73_512_AURORA_CGK_HKG.xlsx` (`512/COM-EX/VI2025/APM`), `74_167_JINHUANG_CGK_HKG.xlsx` (`167/COM-EX/III2024/JIN`), `75_150_SJR_SWQ_JKT.xlsx` (`150/COM/DOM/III2024/SJR`), `76_320_UBS_SUB_CAI.xlsx` (`320/COM-EX/IX2024/UBS`), `77_867_BABA_SUB_YYZ.xlsx` (`867/COM-EX/VII2026/BABA.Rev01`), `78_784_HARTADINATA_BDO_DXB.xlsx` (`784/COM-EX/IV2026/HARTADINATA`), `79_278_UBS_HKG_VCE_TIB.xlsx` (`278/COM-EX/VIII2024/UBS`), `80_168_MIND_CGK_SIN.xlsx` (`168/COM-EX/III2024/MIND`).

- Mapped Batch 3 (20 quotation PDFs from `/Users/xicond/Downloads/QUOTATION`, `#41–#60`, skipping `531` un-revised duplicate & deferring noisy-OCR `RATE FREEPORT EXP DOM.pdf`) to separate Excel workbooks in [data/quotations_batch/](./data/quotations_batch/):
  - `41_161_SIAM_SUB_BDO_BKK.xlsx` (`161/COM-EX/III2024/SIAM`), `42_407_JINHUANG_CGK_DXB.xlsx` (`407/COM-EX/I2026/Jin Huang`), `43_409_UBS_SUB_SOLA_GRATIA.xlsx` (`409/COM-EX/I2025/UBS`), `44_385_UBS_SUB_MIA_SDQ.xlsx` (`385/COM-EX/XII2024/UBS – REV I`), `45_482_HWT_DXB_SUB.xlsx` (`482/COM-DOM/IV2025/HWT – REV I`), `46_571_UBS_SUB_DXB_DTA.xlsx` (`571/COM-EX/VIII2025/UBS`), `47_529_SMM_HKG_DEL.xlsx` (`529/COM-EX/VI2025/SMM`), `48_544_UBS_SUB_SYD.xlsx` (`544/COM-EX/VII2025/UBS – REV I`), `49_453_AURORA_CGK_SUB_SIN.xlsx` (`453/COM-EX/III2025/AURORA`), `50_243_BAGONG_SUB_HKG.xlsx` (`243/COM-EX/VII2024/BAGONG – REV I`), `51_466_HWT_DXB_SUB.xlsx` (`466/COM-DOM/IV2025/HWT`), `52_Quote_Brinks_CGK_DXB_JINHUANG.xlsx` (`Quote_Brinks_CGK_DXB_20260922`), `53_510_LOTUS_SUB_BCN_ZARAGOZA.xlsx` (`510/COM-EX/VI2025/LOTUS`), `54_477_UBS_DOM_SUB.xlsx` (`477/COM-DOM/IV2025/UBS`), `55_422_GEMOPIA_SUB_HKG_TIB.xlsx` (`422/COM-EX/II2025/GEMOPIA – REV I`), `56_497_PTFMI_MANPOWER.xlsx` (`497/COM/DOM/VI2025/PTFMI – REV II`), `57_486_SMM_CGK_BOM_DG.xlsx` (`486/COM-EX/IV2025/SMM – REV I`), `58_277_UBS_SUB_HKG_TIB.xlsx` (`277/COM-EX/VIII2024/UBS`), `59_438_GGSI_CGK_KIX.xlsx` (`438/COM-EX/III2025/GGSI`), `60_535_NIKIJOYO_SIN_SUB.xlsx` (`535/COM-IM/VII2025/NIKIJOYO`).

- Mapped Batch 2 (20 quotation PDFs from `/Users/xicond/Downloads/QUOTATION`, `#21–#40`, skipping `701 REV II` duplicate) to separate Excel workbooks in [data/quotations_batch/](./data/quotations_batch/):
  - `21_962_NIKIJOYO_CGK_SIN.xlsx` (`962/COM-EX/IX2026/NIKIJOYO`), `22_910_1_DWS_HKG_CGK.xlsx` (`910.1/COM-IM/IX2026/DWS`), `23_879_NIKIJOYO_SUB_HKG.xlsx` (`879/COM-EX/VII2026/NIKIJOYO`), `24_791_SMM_SUB_BKK.xlsx` (`791/COM-EX/IV2026/SMM`), `25_740_ARR_BDO_SIN.xlsx` (`740/COM-EX/IV2026/ARR`), `26_594_1_SJU_HKG_SUB.xlsx` (`594.1/COM-IM/I2026/SJU`), `27_341_UBS_HKG_SUB.xlsx` (`341/COM-IM/IV2026/UBS – REV I`), `28_701_SIAM_JEWELRY_BKK_HKG.xlsx` (`701/COM-EX/VIII2026/SJC – REV III`), `29_613_HANABANK_ICN_CGK.xlsx` (`613/COM-IM/XII2025/HANABANK`), `30_543_700_VERONIQUE_HKG_JFK.xlsx` (`543&700/COM-EX/III2026/VERONIQUE – REV I`), `31_531_UBS_SUB_LAX.xlsx` (`531/COM-EX/IV2026/UBS – REV I`), `32_673_CEVA_DOM_JKT.xlsx` (`673/COM-DOM/I2026/CAOI`), `33_696_AURORA_SUB_ZRH.xlsx` (`696/COM-EX/II2026/APM`), `34_695_JTU_HKG_SIN_CGK.xlsx` (`695/COM-IM/II2026/JTU`), `35_748_IPI_CGK_HKG.xlsx` (`748/COM-EX/IV2026/IPI`), `36_659_UBS_SUB_VCE_TIB.xlsx` (`659/COM-EX(TIB/TEB)/XII2025/UBS`), `37_JKTZRH_01012021_INTL_ASIA.xlsx` (`JKTZRH-01012021-01`), `38_496_AURORA_CGK_SUB_DXB.xlsx` (`496/COM-EX/V2025/AURORA`), `39_445_UBS_SUB_BCN_ZARAGOZA.xlsx` (`445/COM-EX/III2025/UBS – REV I`), `40_386_UBS_CAI_SUB.xlsx` (`386/COM-IM/XII2024/UBS`).

- Mapped Batch 1 (20 quotation PDFs from `/Users/xicond/Downloads/QUOTATION`) to separate Excel workbooks in [data/quotations_batch/](./data/quotations_batch/):
  - `01_795_IGG_CGK_DXB.xlsx` (`795/COM-EX/V2026/IGG-REV II`), `02_689_LLP_HKG_BDO.xlsx` (`689/COM-IM/II2026/LLP`), `03_769_BNP_DOM_VAULT.xlsx` (`769/COM-DOM/IV/BNP`), `04_786_ARR_SUB_HKG.xlsx` (`786/COM-EX/IV2026/ARR`), `05_913_JS_CGK_DXB.xlsx` (`913/COM-EX/VIII2026/JS`), `06_908_GIMT_CGK_DXB.xlsx` (`908/COM-EX/VIII2026/GIMT`), `07_995_LMJ_CGK_SIN.xlsx` (`995/COM-EX/X2026/LMJ`), `08_861_CVPM_SUB_HKG.xlsx` (`861/COM-EX/VI2026/CVPM`), `09_809_GEMOPIA_SOC_MEX.xlsx` (`809/COM-EX/V2026/GEMOPIA`), `10_792_SMM_SUB_HKG.xlsx` (`792/COM-EX/IV2026/SMM`), `11_947_1_JINHUANG_BKK.xlsx` (`947.1/COM-EX/IX2026/JH`), `12_786_1_ARR_CGK_SUB_HKG.xlsx` (`786.1/COM-EX/XI2026/ARR`), `13_905_BSI_DXB_HYD.xlsx` (`905/COM-EX/VIII2026/BSI`), `14_BID20260127HKGSUB433_SJU_IMPORT.xlsx` (`BID20260127HKGSUB433`), `15_781_KNI_BTG_FRA.xlsx` (`781/COM-EX/IV2026/KNI`), `16_819_IPI_SUB_BKK_HKG_SIN.xlsx` (`819/COM-EX/V2026/IPI`), `17_747_IIG_SUB_HKG.xlsx` (`747/COM-EX/IV2026/IIG`), `18_780_YLG_SIN_HKG_BKK.xlsx` (`780/COM-EX/IV2026/YLG`), `19_860_CVPM_SUB_KIX.xlsx` (`860/COM-EX/VI2026/CVPM`), `20_895_LHI_ICN_CGK.xlsx` (`895/COM-IM/VII2026/LHI`).

- Updated [authStorage.ts](./vue/src/services/authStorage.ts) (`getAccessToken`) to decode JWT `iat`/`exp` claims, automatically clear the session (`clear()`), and force re-login when an access token is expired or has a legacy TTL `> 24h` (such as the previous 12.5-day / 300h tokens).

- Updated HAProxy auth failure responses in [haproxy.cfg](./production/gateway/haproxy.cfg), [haproxy.dev.cfg](./vue/haproxy.dev.cfg), and [haproxy.prod.cfg](./vue/haproxy.prod.cfg): requests without `Authorization` header or `?token=` return `404 Not Found`, while requests with an expired/invalid token (`has_auth` or `has_token_param` with `!txn.auth_ok`) return `401 Unauthorized` (with `Access-Control-Allow-Origin: *`) so the frontend Axios interceptor logs out cleanly.

- Added `origin_name`, `destination_name`, and `carrier_code` filters to Quotation Management:
  - Backend ([models/quotation.go](./gin/apps/server/models/quotation.go), [handlers/quotation.go](./gin/apps/server/handlers/quotation.go), [services/quotation.go](./gin/apps/server/services/quotation.go)): `List` filters `quotation_routes` via `WHERE EXISTS (SELECT 1 FROM quotation_routes qr WHERE ...)`.
  - Frontend ([types/quotation.ts](./vue/src/types/quotation.ts), [quotation.service.ts](./vue/src/services/quotation.service.ts), [QuotationManagement.vue](./vue/src/components/QuotationManagement.vue)): added `Origin` input, `Destination` input, and `Carrier` dropdown (`filteredCarrierOptions` with `allow-create` & `filterable`), synced with URL query & `resetFilter()`.

- Updated [release.sh](./production/release.sh) to load [production/.env](./production/.env) (and refresh `REGISTRY` from `IMAGE_REGISTRY` per target env while preserving CLI `IMAGE_REGISTRY` overrides) instead of defaulting to `registry.brinks.co.id/bgs-billing`.

- Reordered Proforma Invoice VAT column grouping from `Non-VAT -> VAT 1.1% -> VAT 11%` to `VAT 1.1% -> VAT 11% -> Non-VAT` across [proforma.go](./gin/apps/server/services/proforma.go) (`calculateProformaSummary` and `ExportToExcel`) and [ProformaInvoice.vue](./vue/src/components/ProformaInvoice.vue) so `Base Charge` (`VAT 1.1%`) appears on the left before `Non-VAT` charges (`Insurance`, etc.).

- Updated [GUIDE.md](./GUIDE.md), [data/GUIDE.md](./data/GUIDE.md), and the Excel template `Instructions` sheet in [quotation_excel.go](./gin/apps/server/services/quotation_excel.go) to clearly document all Charge Matrices (`per_shipment`, `per_trip`, `per_kg`, `per_additional_kg`, `per_excess_weight`, `progressive_val_per_base`, `per_base`, `per_value`, `per_vaulting`, `per_night`, `per_night_d2`, `per_month`, `per_holiday`) and explicitly warn that main shipment `Base Price` / `Base Charge` must use `per_shipment` (even when a PDF states `"Per trip"`), while `per_trip` is strictly for trip charges that split into `Collect` & `Delivery` sub-columns. Verified with `go test -v ./services -run 'Excel'` via Docker.

- Fixed PostgreSQL `ERROR: function log(integer, double precision) does not exist (SQLSTATE 42883)` in [uom_detector.go](./gin/apps/server/services/uom_detector.go) by replacing `LOG(10, ...)` with `LOG10(...)` for baseline median/MAD queries.

- Standardized commodity spelling `Jewelery` / `Jewelry` -> `Jewellery`:
  - [string_array.go](./gin/apps/server/models/string_array.go), [quotation.go](./gin/apps/server/services/quotation.go), [quotation_excel.go](./gin/apps/server/services/quotation_excel.go): `NormalizeStringArray` (used by quotation create, update, PDF import, Excel import `ParseCommodities`, and Excel template/export `getCommoditiesList` dropdown/Instructions sheet) now forces `jewelry`/`jewelery` (including compounds like `Gold Jewelry`) to `Jewellery` and deduplicates.
  - [migration.go](./gin/apps/server/database/migration.go): updated `DefaultCommodities` seed list, schema/data migrations for `commodities` and `quotations.commodity` (`TEXT[]`), and `match_quotation_routes_by_activity_ids` `a.category` normalization (`jewel(e)?ry` -> `Jewellery`).

- Added `viseverse` constraint for `export` / `import` quotation routes:
  - Backend ([quotation.go](./gin/apps/server/services/quotation.go), [quotation_test.go](./gin/apps/server/services/quotation_test.go)): `validateQuotationRoutesAndItems` rejects `viseverse: true` when `route_type` is `export` or `import` (`ErrInvalidQuotationData`), while omitting `viseverse` defaults to `false`.
  - Frontend ([QuotationManagement.vue](./vue/src/components/QuotationManagement.vue)): selecting `export` or `import` automatically unticks `viseverse` (`false`), disables the Vice Versa checkbox, and enforces `viseverse: false` on duplicate/submit.

- Updated `vite` to `8.4.2` (with `package-lock.json` updated and production builds verified) across [logistic_bgs/vue](./vue/package.json), `GuangJiApps/vue`, `pos/client`, and `template_go/template/vue`.

- Added `Access-Control-Max-Age: 86400` CORS preflight caching header to [haproxy.dev.cfg](./vue/haproxy.dev.cfg) and [haproxy.prod.cfg](./vue/haproxy.prod.cfg).

- Improved ping latency accuracy in [system.service.ts](./vue/src/services/system.service.ts) (`pingRest`) using `PerformanceResourceTiming` (`responseEnd - requestStart` / `duration`), `credentials: 'same-origin'`, and removing custom `Cache-Control`/`Pragma` request headers so cross-origin `HEAD /probe?_t=...` runs as a simple CORS request without an `OPTIONS` preflight roundtrip; deferred initial `runPingTest()` in [DashboardView.vue](./vue/src/views/DashboardView.vue) past mount/render.

- Updated [useOfflineNotification.ts](./vue/src/composables/useOfflineNotification.ts) (`checkRealInternet`) to use `systemService.pingRest(undefined, 2000)` (matching [PingView.vue](./vue/src/views/PingView.vue)) and check `res.ok` before falling back to Cloudflare `generate_204`.

- Hardened HAProxy Gateway Against HTTP Smuggling & IP Header Spoofing ([haproxy.cfg](./production/gateway/haproxy.cfg)):
  - Blocked `TRACE`/`CONNECT` methods (`405`), duplicate `Content-Length` headers (`req.hdr_cnt(content-length) gt 1`), and `Content-Length` + `Transfer-Encoding` combinations across all HTTP methods.
  - Restricted `X-Forwarded-For` and `X-Real-IP` trust to `is_trusted_proxy` (`127.0.0.0/8`, `172.16.0.0/12`), stripping and overwriting untrusted client-supplied IP headers with `src`.

- Fixed Failing Pre-Existing Go Unit Tests Across Auth & Server ([rbac_test.go](./gin/apps/auth/services/rbac_test.go), [server_test.go](./gin/apps/server/server_test.go), [proforma_test.go](./gin/apps/server/services/proforma_test.go)):
  - Guarded Redis-dependent assertions in `TestRBACService_CacheInvalidationOnRoleMutations` ([rbac_test.go](./gin/apps/auth/services/rbac_test.go)) when Redis is unavailable in `--no-deps` test containers.
  - Updated `TestClientCRUD`, `TestActivityEndpoints`, and `TestQuotationEndpoints_CompleteFlow` ([server_test.go](./gin/apps/server/server_test.go)) to parse `SuccessWithPagination` (`data` array + `pagination.total`), use `commodity` array payload, and include mandatory `From`/`To`/`OR Number` Excel import headers.
  - Updated `TestProformaService_Generate_DomesticAndTiers`, `TestProformaService_Generate_GramUoMDivision`, `TestProformaService_VirtualGroupingAndSorting`, and `TestProformaService_InvoicedActivities_LoadFromInvoiceDetails` ([proforma_test.go](./gin/apps/server/services/proforma_test.go)) with explicit `OriginName`/`DestinationName` and realistic Gold Kg `ValueUSD` so `DetectActivityUoMAnomaly` does not misclassify 400–600 Kg as Grams.
  - Verified full Go test suite (`./pkg/...`, `./apps/auth/...`, `./apps/auth-fasthttp/...`, `./apps/server/...`, `./apps/worker/...`) via `docker --context=kiri compose` with 100% PASS.

- Upgraded `github.com/gorilla/websocket` to `v1.5.4-0.20240701034025-d67f41855da4` ([go.work](./gin/go.work), [go.work.sum](./gin/go.work.sum)):
  - Added workspace `replace` directive in [go.work](./gin/go.work) and regenerated [go.work.sum](./gin/go.work.sum) via `go work sync` so `github.com/gorilla/websocket` resolves to `v1.5.4-0.20240701034025-d67f41855da4` instead of `v0.0.0-20170926233335-4201258b820c`.

- Updated Dashboard Ping Check to Use `pingRest` ([DashboardView.vue](./vue/src/views/DashboardView.vue)):
  - Switched `runPingTest` in [DashboardView.vue](./vue/src/views/DashboardView.vue) from `systemService.ping` to `systemService.pingRest` (matching [PingView.vue](./vue/src/views/PingView.vue)), preserving `pong` status styling and reporting `data.totalMs` latency.

- Upgraded `golang.org/x/crypto` to `v0.61.0` Across All Active Workspace Modules ([pkg/go.mod](./gin/pkg/go.mod), [apps/auth/go.mod](./gin/apps/auth/go.mod), [apps/auth-fasthttp/go.mod](./gin/apps/auth-fasthttp/go.mod), [apps/server/go.mod](./gin/apps/server/go.mod), [apps/worker/go.mod](./gin/apps/worker/go.mod), [e2e/go.mod](./gin/e2e/go.mod)):
  - Ran `go get golang.org/x/crypto@v0.61.0 && go mod tidy` and `go work sync` in `dhi.io/golang:1.27.5`.

- Tuned `auth-fasthttp` DB Pool & `loki`/`auth`/`worker` Memory Limits ([docker-compose.yml](./docker-compose.yml), [docker-stack.blue.yml](./production/docker-stack.blue.yml), [docker-stack.green.yml](./production/docker-stack.green.yml), [docker-stack.infra.yml](./production/docker-stack.infra.yml), [.env.example](./production/.env.example)):
  - Set `auth-fasthttp` defaults to `DB_MAX_OPEN_CONNS=50` and `DB_MAX_IDLE_CONNS=10` across Compose, Blue/Green stacks, and staging/production `.env` files.
  - Tuned `auth` `GOMEMLIMIT` to `80MiB` (`limits.memory: 128M`), `worker` `GOMEMLIMIT` to `256MiB` (`limits.memory: 384M`), and `loki` `GOMEMLIMIT=128MiB` with `limits.memory: 192M` (`reservations.memory: 16M`).

- Added Config-Only Update Workflow (`--update-config`) for Loki & Gateway ([bump-config.sh](./production/scripts/bump-config.sh), [deploy-infra.sh](./production/scripts/deploy-infra.sh), [deploy-gateway.sh](./production/scripts/deploy-gateway.sh), [deploy.sh](./production/deploy.sh), [release.sh](./production/release.sh)):
  - Added [bump-config.sh](./production/scripts/bump-config.sh) to atomically increment `loki_config_vN` in [docker-stack.infra.yml](./production/docker-stack.infra.yml) and `gateway_haproxy_cfg_vN` in [docker-stack.gateway.yml](./production/docker-stack.gateway.yml).
  - Integrated `--update-config` (bump + config swap) and `--apply-config` (config swap only via `docker config create` + `docker service update --config-rm/--config-add`) into [deploy-infra.sh](./production/scripts/deploy-infra.sh), [deploy-gateway.sh](./production/scripts/deploy-gateway.sh), [deploy.sh](./production/deploy.sh), and [release.sh](./production/release.sh).

- Switched Go Runtime Images to `FROM scratch` ([gin/Dockerfile](./gin/Dockerfile), [gin/apps/auth-fasthttp/Dockerfile](./gin/apps/auth-fasthttp/Dockerfile)):
  - Migrated `server-runtime`, `auth-runtime`, `auth-fasthttp-runtime`, and `worker-runtime` from `gcr.io/distroless/static-debian13:nonroot` to `FROM scratch` with `USER 65532:65532` and `COPY --chown=65532:65532`.
  - Added `scratch-assets` stage in [gin/Dockerfile](./gin/Dockerfile) to supply `/usr/share/zoneinfo/Asia/Jakarta` for all 4 services, `/etc/ssl/certs/ca-certificates.crt` only for `server` and `worker` (verified `auth` and `auth-fasthttp` make no outbound HTTPS calls), and writable `/tmp` for `server`.

- Applied `-tags nomsgpack -trimpath -ldflags="-s -w"` to All Go Build Targets ([docker-compose.yml](./docker-compose.yml), [gin/Dockerfile](./gin/Dockerfile), [gin/apps/auth-fasthttp/Dockerfile](./gin/apps/auth-fasthttp/Dockerfile), [build-images.sh](./production/scripts/build-images.sh), [init.bash](./init.bash), [init.sh](./init.sh), [production/init.sh](./production/init.sh)):
  - Updated all `go build` invocations for `auth`, `auth-fasthttp`, `server`, `worker`, and `generate_cert` to use `-tags nomsgpack -trimpath -ldflags="-s -w"`.

- Decoupled SQLite Driver from `pkg/database` Production Builds ([database.go](./gin/pkg/database/database.go), [sqlite.go](./gin/pkg/database/sqlite/sqlite.go)):
  - Removed direct `github.com/glebarez/sqlite` import from [database.go](./gin/pkg/database/database.go) and introduced `DialectorFactory` / `RegisterDialector(driver, factory)`.
  - Added [pkg/database/sqlite/sqlite.go](./gin/pkg/database/sqlite/sqlite.go) to register the `sqlite` dialector only when imported by unit/e2e tests (`_ "logistic_bgs/pkg/database/sqlite"`).
  - Reduced unstripped binary sizes across production apps (`auth`: 58M→53M, `server`: 64M→60M, `worker`: 48M→43M, `auth-fasthttp`: 33M).

- Fixed `release.sh` Build/Push Fallback for Infra Services ([release.sh](./production/release.sh)):
  - Added `needs_build_push` in [release.sh](./production/release.sh) so `postgres`, `redis`, `loki`, `grafana`, and `infra` skip `deploy.sh build` and `deploy.sh push` instead of falling back to `SERVICE="all"` (which previously built all app images).

- Switched Grafana Image to `grafana/grafana:latest-distroless-slim` ([docker-stack.infra.yml](./production/docker-stack.infra.yml), [deploy-infra.sh](./production/scripts/deploy-infra.sh)):
  - Updated `grafana` service image from `grafana/grafana:latest` to `grafana/grafana:latest-distroless-slim` in [docker-stack.infra.yml](./production/docker-stack.infra.yml) and default `GRAFANA_IMAGE` in [deploy-infra.sh](./production/scripts/deploy-infra.sh).

- Fixed Stuck Offline Notification in `useOfflineNotification` ([useOfflineNotification.ts](./vue/src/composables/useOfflineNotification.ts)):
  - Added a `networkCheckSeq` guard to discard stale async `checkRealInternet()` results when `online`/`focus`/`visibilitychange` events fire concurrently.
  - Guarded `onClose` so an older closing `ElNotification` instance cannot null out a newer `offlineNotificationHandle`, and tracked all active offline notification handles in `activeOfflineHandles` so `closeOfflineNotifications()` always dismisses every open warning.

- Expanded Leaf Permissions & Deduplicated Auth Login/Refresh Responses ([auth.go](./gin/apps/auth/handlers/auth.go), [auth_test.go](./gin/apps/auth/handlers/auth_test.go), [router_test.go](./gin/apps/auth/router_test.go), [collection.json](./gin/docs/postman/collection.json)):
  - Removed duplicate top-level `roles`, `permissions`, and `menus` from `LoginResponseData` in [auth.go](./gin/apps/auth/handlers/auth.go) so `data.user` is the single source of truth on both `/login` and `/refresh`.
  - Added `AuthHandler.resolveLeafPermissions` to expand wildcard permissions (`*`, `resource:*`) into deduplicated, concrete lowest-level permissions from the `permissions` table (including for System Admin) across `/login`, `/refresh`, and `/me`.
  - Updated [auth_test.go](./gin/apps/auth/handlers/auth_test.go), [router_test.go](./gin/apps/auth/router_test.go), and Postman sample responses in [collection.json](./gin/docs/postman/collection.json).

- Updated Loki Retention & Compaction Settings ([loki-config.yaml](./production/loki/loki-config.yaml), [docker-stack.infra.yml](./production/docker-stack.infra.yml)):
  - Increased `limits_config.retention_period` from `72h` to `168h` (7 days), set `compactor.compaction_interval` to `1h`, and added `compactor.retention_delete_worker_count: 20` in [loki-config.yaml](./production/loki/loki-config.yaml).
  - Bumped Swarm config version from `loki_config_v6` to `loki_config_v7` in [docker-stack.infra.yml](./production/docker-stack.infra.yml).

- Disabled `refresh_token` Delivery on Login & Forced `localStorage` Cleanup ([auth.go](./gin/apps/auth/handlers/auth.go), [auth_test.go](./gin/apps/auth/handlers/auth_test.go), [auth.ts](./vue/src/types/auth.ts), [authStorage.ts](./vue/src/services/authStorage.ts), [auth.ts](./vue/src/stores/auth.ts)):
  - Commented out refresh token persistence and `refresh_token` response delivery in `AuthHandler.Login` ([auth.go](./gin/apps/auth/handlers/auth.go)) and marked `LoginResponseData.RefreshToken` with `omitempty` (preparing for WebAuthn remember-me migration).
  - Updated `LoginResponseData.refresh_token` to optional in [vue/src/types/auth.ts](./vue/src/types/auth.ts), added `authStorage.removeRefreshToken()` in [authStorage.ts](./vue/src/services/authStorage.ts), and forced removal of `refresh_token` from `localStorage` on store init, `updateSession`, `syncFromStorage`, and `saveSession`.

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
  - Built and pushed `registry.brinks.co.id/bgs-billing/server:0.0.0.1` (`sha256:e36b9ae6956baddf47294ae3f0a7d6dbe43ff16538f84dafacfb47fd852c2157`) via `desktop-linux` (`production/deploy.sh`).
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
  - Added `TestQuotationService_AutoExpireAsync` and verified `go vet ./services`, `TestQuotationService_LazyAutoExpire`, `TestQuotationService_AutoExpireAsync`, and all `TestProformaService_*` tests pass in `dhi.io/golang:1.27.5`.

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
  - Built and pushed `registry.brinks.co.id/bgs-billing/auth:0.0.0.1`, `registry.brinks.co.id/bgs-billing/auth-fasthttp:0.0.0.1`, and `registry.brinks.co.id/bgs-billing/server:0.0.0.1` via `desktop-linux` (`production/deploy.sh`).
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
  - Built and pushed `registry.brinks.co.id/bgs-billing/auth:0.0.0.1`, `registry.brinks.co.id/bgs-billing/auth-fasthttp:0.0.0.1`, and `registry.brinks.co.id/bgs-billing/server:0.0.0.1` via `desktop-linux`.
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

- Direct `dhi.io/golang:1.27.5` Runner in `docker-compose.yml`:
  - Commented out custom image build `gin/Dockerfile.runner` for services `api`, `auth`, `auth-fasthttp`, and `worker` in `docker-compose.yml`, while preserving the multi-stage Python/OCR definition in `gin/Dockerfile.runner` for future reference.
  - Services now use `image: dhi.io/golang:1.27.5` directly with `user: "0:0"`.
  - Verified container startup, `/api/ping`, `/api/v1/auth/login`, and `/api/v1/clients/list` running on pure `dhi.io/golang:1.27.5`.

- Multi-Stage Python & OCR Runtime in `gin/Dockerfile.runner`:
  - Implemented multi-stage build in `gin/Dockerfile.runner` using `debian:trixie-slim` (matching the same Debian 13 / glibc 2.41 base as `dhi.io/golang:1.27.5`).
  - Bundled `python3`, `python3-pip`, `pdfplumber`, `pytesseract`, `pypdfium2`, and `tesseract-ocr` along with all required shared libraries (`/usr/lib/x86_64-linux-gnu`) and tessdata models into the `dhi.io/golang:1.27.5` base runner.
  - Verified `python3`, `tesseract`, and Python library imports (`pdfplumber`, `pytesseract`, `pypdfium2`) inside `logistic_bgs_api` container, ensuring quotation PDF import features work seamlessly while maintaining the hardened Go runner.

  - Updated `gin/Dockerfile.runner` strictly to `dhi.io/golang:1.27.5` with `USER 0:0` (root UID) to resolve file permission issues on mounted compiler cache volumes (`go-compiler-cache`, `go-modules-cache`).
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
