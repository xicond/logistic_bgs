# Sistem Spesifikasi & Arsitektur Teknis Logistic BGS (SPEC.md)

Dokumen ini merupakan spesifikasi arsitektur teknis, aturan sistem, batasan operasional, dan pedoman implementasi hasil kompresi dan konsolidasi dari riwayat pengembangan sistem Logistic BGS. Dokumen ini dirancang sebagai referensi arsitektur dan instruksi sistem (*system prompt* / *specification guide*).

---

## 1. Ringkasan Sistem & Topologi Arsitektur

Logistic BGS adalah platform manajemen logistik bernilai tinggi (*high-value cargo logistics*, seperti emas, perak, dan mata uang tunai) yang dimigrasikan dari arsitektur monolitik (JSP + Jasper) ke arsitektur *microservices* berbasis **Go (Gin Gonic + FastHTTP)** dan **Vue 3 PWA (TypeScript + Element Plus)**.

```text
[ Klien / Browser (Vue 3 PWA) ]
                |
                v
[ Edge Gateway: HAProxy (:8080 prod / :8085 staging) ]
        |                              |
        | (Lua Subrequest:             | (Reverse Proxy setelah lulus Auth)
        |  check_auth.lua)             v
        +-------------------> [ Auth Guard: FastHTTP (:8081) ]
                                       |
                                       +---> [ Redis (Cache Role, Token Blacklist) ]
                                       v
                     [ Core API: Gin Gonic (:8080 internal) ]
                                       |
                   +-------------------+-------------------+
                   |                                       |
                   v                                       v
      [ PostgreSQL DB (:5432) ]               [ Redis Singleton (:6379) ]
```

### 1.1 Komponen Microservices & Runtime

- **Core API (`apps/server`)**: RESTful service menggunakan framework Gin Gonic (`go.work` modular). Bertanggung jawab atas seluruh logika bisnis: Client, Cargo Activity, Quotation, Proforma Invoice, Real Invoice, Exchange Rate, dan Master Data. Target Go runtime `>= 1.26.8` (local build via Docker multi-stage).
- **Auth Microservice (`apps/auth`)**: Mengelola pendaftaran, autentikasi login, penerbitan JWT asimetris RS256 (`.pem`), rotasi token, dan manajemen user.
- **Auth FastHTTP Guard (`apps/auth-fasthttp`)**: Microservice ultra-low-latency berbasis FastHTTP. Berfungsi sebagai gatekeeper otorisasi yang dieksekusi oleh HAProxy Lua script (`check_auth.lua`) sebelum request diteruskan ke backend API. Seluruh pengecekan izin RBAC dilakukan di level ini melalui in-memory matcher (`matcher.go`) dan Redis cache.
- **SPA Static Asset Server (`apps/spa` / `apps/spa-fasthttp`)**: Layanan statis independen berkecepatan tinggi untuk melayani bundle frontend Vue SPA jika tidak dilayani via Nginx/Webgate.
- **Database Layer**: PostgreSQL dengan integrasi GORM concurrent, stored procedures teroptimasi (misal: `match_quotation_routes_by_activity_ids`), custom enum types, dan partial indexes.
- **Caching & Session Tier**: Redis Singleton. Digunakan untuk caching hierarki RBAC, token blacklist/invalidation, scraping lock, serta rate limiting.
- **Centralized Logging (Grafana Loki & Grafana)**:
  - Layanan Loki dan Grafana dikonsolidasikan terpusat di stack staging (`bgs_infra_loki` pada port `:3100` mode host).
  - Instance Loki & Grafana pada stack Production dimatikan (`REPLICAS_LOKI=0`, `REPLICAS_GRAFANA=0`) untuk menghemat resource.
  - Semua container microservice (Staging dan Production: `blue`, `green`, `gateway`) mengirimkan log melalui Docker Loki logging driver ke `http://127.0.0.1:3100/loki/api/v1/push`.
- **Deployment & Cluster Orchestration**:
  - Docker Swarm multi-context dengan deployment script berbasis variabel `DEPLOY_CONTEXT` (misal: `DEPLOY_CONTEXT=staging ./production/scripts/status.sh`).
  - Arsitektur rilis Blue/Green dengan zero-downtime traffic switching di level HAProxy gateway (`switch-traffic.sh`, `rollback.sh`).
  - Jaringan overlay terisolasi `bgs_net`.

---

## 2. Kapabilitas Utama & Logika Bisnis Domain

### 2.1 Autentikasi, Sesi, dan RBAC (Role-Based Access Control)

- **Token Asimetris RS256**: Menggunakan pasangan kunci privat/publik dalam format `.pem` (`JWT_SECRET` dan `REFRESH_SECRET`).
- **Hierarchical Wildcard RBAC**:
  - Format permission mendukung wildcard bertingkat: contoh `quotation:*`, `quotation:read`, `quotation:write`, `quotation:import`, `quotation:admin`.
  - **Rantai Dependensi Aksi**: `generate` memerlukan `write` -> `write` memerlukan `read`; `import` memerlukan `write`.
- **Soft-Delete pada Role**: Tabel `roles` memiliki kolom `deleted_at TIMESTAMP WITH TIME ZONE` dengan partial unique index `idx_roles_name_active ON roles (name) WHERE deleted_at IS NULL`.
- **Validasi Role Aktif Ketat**: Pengguna yang tidak memiliki role aktif (atau seluruh role asosiasinya telah di-soft-delete) otomatis diblokir saat login dan refresh token dengan status **HTTP 403 Forbidden**. Fallback string legacy dilarang keras.
- **Invalidasi Cache Real-Time**:
  - Setiap mutasi role (Create, Update, Rename, Delete) langsung menginvalidasi cache Redis: `role:perms:<lowercase_role>` dan memicu pembatalan token JWT pengguna terdampak (`redis.InvalidateUserJWT`).
  - Jika nama role di-rename, kedua cache key (nama lama dan nama baru) dibersihkan secara atomik.
- **Case-Insensitive Role Matching**: Query PostgreSQL menggunakan `LOWER(roles.name) = LOWER(?)`, dan Redis key dinormalisasi ke huruf kecil.
- **Security Audit Logging**: FastHTTP auth mencatat log `[INFO]` untuk penolakan HTTP 401/403 khusus pada request dengan signature JWT valid, belum kedaluwarsa, dan memiliki `userID > 0` (mencegah spam log dari bot/scanner liar).
- **Bypass WAF dengan Endpoint Duplikat**: Rute `/api/probe` dan `/probe` disediakan berdampingan dengan `/api/ping` untuk menghindari *false positive* pemblokiran kata `ping` oleh firewall korporat intranet.

### 2.2 Manajemen Kuotasi (Quotation Subsystem)

- **State Machine Status Kuotasi**:
  - Status yang valid: `Draft`, `Issued`, `Accepted`, `Rejected`, `Expired`, `Archived`.
  - **Aturan Transisi**: Status `Archived` hanya boleh dicapai dari status `Expired`.
  - **Imutabilitas Expired**: Ketika berstatus `Expired`, seluruh modifikasi terhadap header, rute, dan pricing items dibekukan.
  - **Hak Akses Hapus**: Hanya status `Draft` dan `Rejected` yang dapat dihapus oleh user umum; pengguna dengan permission `quotation:admin` dapat mem-bypass batasan ini.
- **Excel Import / Export Eksklusif**:
  - Alur impor PDF dinonaktifkan dari UI; sistem sepenuhnya menggunakan alur Excel (format *Form-at-Top*).
  - **Deteksi Nilai Negatif**: Nilai negatif pada kolom numerik (`Min Tier`, `Max Tier`, `Rate Amount`) tidak menggagalkan impor, melainkan dinolkan (`0.00`) ke database, dan sistem mengembalikan daftar `warnings` informatif lengkap dengan baris, rute, dan charge name.
  - **Dukungan Vice Versa (⇄)**: Kolom F pada template Excel mendukung rute bolak-balik (`Yes`/`No`), disimpan pada `QuotationRoute.Viseverse`. Rute dengan vice versa berbeda dikelompokkan secara terpisah.
  - **Validasi Dropdown Carrier Code**: Kolom B menyediakan pilihan standar (`SQ`, `GA`, `CX`, `EK`, `TK`, `Hand Carried`, `Air Cargo`) dengan flag `ShowErrorMessage = false` agar carrier kustom tetap diterima.
  - **Master Komoditas & Charge Name Dinamis**: Dropdown header komoditas (37 standar) dan charge name (18 standar) mendukung pengetikan nama kustom baru.
- **Soft-Delete & Auto-Restorasi Re-import**:
  - Mengingat adanya unique index `idx_quotations_no` pada `quotation_no`, re-import Excel menggunakan pencarian `tx.Unscoped()`.
  - Jika nomor kuotasi lama berstatus *soft-deleted*, sistem otomatis merestorasi baris tersebut (`deleted_at = NULL`), mereset status ke `Draft`, membersihkan `accepted_date`, dan melakukan *clean replace* pada rute dan pricing items.
- **Aturan Modifikasi Re-import**:
  - Re-import kuotasi yang sudah ada di database hanya diizinkan jika statusnya `Draft` atau `Issued` (status dipertahankan). Status `Accepted`, `Rejected`, `Expired`, atau `Archived` ditolak secara ketat.

### 2.3 Kalkulasi Proforma & Invoice

- **Strict Ideal Route Matching (Tanpa Fallback Kosong)**:
  - Penghapusan Precedence Level 9 (*Fallback Domestic Default*). Seluruh rute kargo domestik wajib memiliki kecocokan eksplisit kode pos (`PostCode`) atau nama rute (`Name`) pada level presedensi 1-8. Tidak ada lagi pencocokan diam-diam berbasis origin/destination kosong.
- **Metode & Formula Perhitungan (Charge Matrix & Denom)**:
  - Base Price per Shipment (Flat tarif dasar).
  - Tiered Weight Brackets (Biaya penanganan berjenjang berdasarkan berat total).
  - Tiered Airfreight Rate per Kg (Biaya kargo udara per kg berjenjang).
  - Flat Rate per Kg.
  - Value-Based Percentage with Surcharge (Asuransi transit berbasis persentase nilai deklarasi barang + surcharge).
  - Time-Based Duration (Biaya penyimpanan vaulting per malam).
  - Fixed Add-On Fees (MAWB Fee, Cargo Terminal Fee per kg).
  - Perhitungan khusus untuk kategori Bank Notes dan Cur Amount.
- **Holiday Matrix Calculation**:
  - Model dan tabel `holidays` ramping untuk mendeteksi penjemputan/pengantaran pada hari libur nasional atau akhir pekan.
  - Mendukung formula `per_holiday_base` dan `per_additional_kg`.
- **Kombinasi Instruksi (`inst_combine_type`)**:
  - Enum PostgreSQL: `split_flat`, `base_additional`, `unique_trip_commodity_precedence`.
- **Scraper Nilai Tukar Dinamis (KMK & JISDOR)**:
  - Engine asinkron (coroutine) untuk mengambil kurs Kemenkeu (KMK) dan Bank Indonesia (JISDOR).
  - Dilengkapi mekanisme memoization dan Redis caching untuk mencegah request HTTP sinkron terblokir saat scraping eksternal.

### 2.4 Frontend Architecture & Client-Side UX (Vue 3 PWA)

- **Prinsip Sentralisasi LocalStorage**:
  - Seluruh manipulasi `localStorage` wajib melalui Pinia store terpusat.
  - Pemanggilan langsung `localStorage.getItem` / `setItem` di views atau komponen dilarang keras.
- **Abortable Requests**:
  - Seluruh service HTTP frontend wajib mengintegrasikan `AbortController`. Request yang tertunda dibatalkan secara otomatis saat filter berubah atau user berpindah rute untuk menghemat bandwidth dan CPU.
- **Auto-Recovery Lazy Import Chunk**:
  - Penanganan error chunk `router.onError` otomatis mendeteksi `ChunkLoadError` akibat build baru dan me-reload halaman secara aman menggunakan session guard.
- **Native Document Print & PDF Export**:
  - Export dokumen Quotation dan Invoice menggunakan dialog cetak native browser (`window.print()`).
  - Menggunakan logo vektor inline SVG Brink's (`BrandLogo`) dengan aturan `@media print` (`print-color-adjust: exact !important` dan `break-inside: avoid`) tanpa membebani backend dengan rendering PDF berbasis server.
- **Penomoran Rute Otomatis**: Helper frontend memformat nomor sequence rute `1.`, `2.`, dst., serta membersihkan duplikasi nomor yang tersimpan di database.

---

## 3. Batasan Sistem & Aturan Ketat (Strict Restrictions)

1. **Zero Silent Fallback**: Dilarang mengimplementasikan fallback diam-diam untuk perutean atau penghitungan biaya. Jika tidak ada kecocokan eksplisit atau kondisi tidak ideal, sistem wajib mengembalikan status gagal atau konfirmasi eksplisit.
2. **Imutabilitas Status Expired**: Quotation dengan status `Expired` dilarang menerima pembaruan pada header, rute, maupun rincian item biaya.
3. **Pembatasan Transisi Status**: Transisi ke `Archived` hanya diizinkan dari status `Expired`. Transisi langsung dari status aktif lainnya ditolak.
4. **Isolasi Role Aktif**: Pengguna tanpa role aktif atau pengguna yang hanya memiliki role berstatus soft-deleted dilarang keras login atau memperbarui JWT refresh token.
5. **Akses Direct LocalStorage**: Dilarang keras melakukan manipulasi `localStorage` di dalam file komponen Vue (`.vue`). Seluruh persistensi wajib berada di Pinia store.
6. **Deploy Asset Kumulatif (Anti-404)**: Transfer aset frontend pada proses deploy (`vue/scripts/deploy.sh`) dilarang menggunakan flag `--delete` pada direktori `assets/`. File chunk lama wajib dipertahankan agar pengguna yang sedang membuka aplikasi tidak mengalami broken chunks.
7. **Flag Port SCP/SFTP**: Dalam otomasi bash deployment, flag port untuk perintah `scp` dan `sftp` wajib menggunakan `-P` (kapital), bukan `-p` (yang merupakan flag preserve file attributes).

---

## 4. Hal-Hal Kritis & Perhatian Khusus (Gotchas & Watch-outs)

1. **Konfigurasi Resource Loki & GC Thrashing**:
   - Jangan menyetel `GOMEMLIMIT` terlalu rendah pada Grafana Loki (misal: `<= 24MiB`) atau `GOGC <= 20`. Hal tersebut memicu *GC thrashing* di mana runtime Go menghabiskan 20%-25% CPU terus menerus. Konfigurasi stabil yang terbukti lean adalah `GOMEMLIMIT=64MiB`, `GOGC=80`, `chunk_target_size: 131072` (128KB), dan `max_chunk_age: 10m`.
2. **PostgreSQL Partial Unique Indexes vs GORM Soft Delete**:
   - Saat membuat unique index pada tabel yang menerapkan soft delete (`roles`, `quotations`, `charge_names`), selalu gunakan partial index: `CREATE UNIQUE INDEX ... WHERE deleted_at IS NULL`.
   - Pada operasi upsert atau re-import, query lookup wajib menggunakan `tx.Unscoped()` untuk mendeteksi record yang sedang ter-soft-delete guna mencegah error `violates unique constraint (SQLSTATE 23505)`.
3. **Subquery Caching Trap pada `gorm-caches`**:
   - Hindari penggunaan raw subquery yang menghasilkan `Dest: nil` pada model/query yang dibungkus oleh plugin `gorm-caches`. Hal ini menyebabkan panic dereference pointer di runtime. Gunakan query join eksplisit atau isolasi query otorisasi dari level ORM cache.
4. **Nil Pointer Dereference pada FlexFloat / Optional Tiers**:
   - Method pointer conversion seperti `.FloatPtr()` pada tipe data kustom (`FlexFloat`) wajib didefinisikan dengan pointer receiver atau menangani nilai nil sebelum didereferensikan.
5. **Context Cancellation Handling pada Gin & PostgreSQL**:
   - Request HTTP yang dibatalkan oleh pengguna (misal dari abort controller frontend) menghasilkan error `context.Canceled` atau error database terkait.
   - Handler backend wajib memeriksa helper `isContextCanceled(err, ctx)` agar pembatalan tersebut tidak menghasilkan log alarm `[ERROR]` atau status HTTP 500, melainkan ditangani secara wajar (HTTP 408 / silent abort).
6. **Autentikasi Private Docker Registry di Swarm**:
   - Saat men-deploy stack infrastruktur yang menggunakan image dari private registry internal (`10.228.72.4:5000`), perintah `docker stack deploy` wajib menyertakan flag `--with-registry-auth`. Tanpa flag ini, node worker Swarm akan menolak task dengan error `no basic auth credentials`.
7. **Swarm Endpoint Mode untuk Layanan Stateful (Redis)**:
   - Gunakan `endpoint_mode: vip` (Virtual IP) pada service Redis di Swarm, bukan `dnsrr`. Mode VIP menjamin alamat IP internal tetap persisten bagi koneksi klien Go selama rolling restart atau update service, mencegah putusnya pool koneksi.
8. **Date Range Filter & SQLSTATE 22008**:
   - Saat memfilter rentang tanggal cargo activity atau proforma, pastikan parsing waktu mencakup batas akhir hari secara penuh (`23:59:59.999`) dan terikat pada zona waktu yang konsisten untuk menghindari error format timestamp PostgreSQL (`SQLSTATE 22008`).
