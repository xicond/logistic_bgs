# Insomnia Collection & gRPC Workspace — Logistic BGS

Koleksi Insomnia versi terbaru ini menyediakan integrasi lengkap antara **REST API** dan **Native gRPC Service (`v1.AuthService`)** dalam satu workspace yang portabel dan dapat langsung di-import secara offline, dilengkapi dengan **Environment Variables** dan **Automated Test Scripts (`preRequestScript` & `afterResponseScript`)**.

---

## 📌 Mengapa Insomnia vs Postman untuk gRPC?

| Fitur | Postman (v2.1 Format) | Insomnia (v4/v5 Format) |
|---|---|---|
| **Ekspor / Impor Offline** | ❌ **Tidak mendukung portable gRPC export**. Request gRPC di Postman terikat ke Cloud Workspace / API Builder. Saat di-export ke JSON, definisi method dan schema Protobuf sering kali hilang/rusak. | ✅ **Native portable export**. Seluruh request gRPC (`grpc_request`), schema Protobuf (`proto_file`), dan environment variables tersimpan utuh dalam satu file JSON. |
| **gRPC Server Reflection** | Memerlukan login cloud atau konfigurasi manual per session. | ✅ **1-Click Reflection**: Cukup masukkan URL server `localhost:50051` lalu klik method dropdown untuk auto-discover. |
| **Penyimpanan Schema Proto** | Terpisah di Postman API Registry (Cloud). | ✅ Disimpan embedded di dalam workspace (`auth.proto`) atau bisa load file lokal langsung. |
| **Environment Variable Chaining** | Variabel gRPC terbatas. | ✅ Variabel environment (`{{ _.grpcUrl }}`, `{{ _.accessToken }}`) terintegrasi penuh antara REST dan gRPC secara otomatis via test script. |
| **Test Scripts & Assertions** | Menggunakan sandbox `pm.*`. | ✅ Mendukung `insomnia.*` dan Postman syntax `pm.*` via Universal Compatibility Shim. |

---

## 📁 File yang Tersedia

1. **[`collection.json`](./collection.json)**  
   File ekspor Insomnia v4 lengkap yang berisi:
   - **Workspace**: `Logistic BGS - API & gRPC Collection`
   - **Environments**:
     - `Base Environment`: `baseUrl: http://localhost:8080`, `authUrl: http://localhost:8081`, `grpcUrl: localhost:50051`, `adminUsername: admin`, `adminPassword: password`
     - `Docker Gateway / Nginx`: `baseUrl: http://localhost:80`, `grpcUrl: localhost:50051`
   - **Protobuf Embedded**: Definisi proto `auth.proto` bawaan.
   - **Folder gRPC**: `v1.AuthService (gRPC)` dengan 3 varian pengujian (`Valid Token`, `Invalid Token`, `Empty Token`).
   - **Folder REST**: 45 request REST (Health Check, Auth & Session, Profile, Client, Role Permissions, User Roles, User Management, Activity, Quotations, Proforma Invoice).
   - **Test Scripts & Assertions**: Seluruh 45 request dilengkapi `afterResponseScript` dan `preRequestScript`.
2. **[`environment.json`](./environment.json)**  
   File konfigurasi environment mandiri yang bisa di-import terpisah jika ingin memperbarui environment saja.
3. **[`auth.proto`](./auth.proto)**  
   Symlink relatif ke [`gin/proto/v1/auth.proto`](../proto/v1/auth.proto) sebagai *single source of truth*, siap digunakan jika ingin memuat schema manual di Insomnia atau BloomRPC/Postman.

---

## 🔧 Environment Variables yang Disediakan

| Variabel | Default (Base) | Default (Docker Nginx) | Keterangan |
|---|---|---|---|
| `baseUrl` | `http://localhost:8080` | `http://localhost:80` | Root URL HTTP REST API server |
| `authUrl` | `http://localhost:8081` | `http://localhost:8081` | URL REST Auth microservice |
| `grpcUrl` | `localhost:50051` | `localhost:50051` | Host & Port native gRPC service |
| `adminUsername` | `admin` | `admin` | Username login default |
| `adminPassword` | `password` | `password` | Password login default |
| `accessToken` | *Otomatis diisi* | *Otomatis diisi* | JWT Bearer token (di-set otomatis setelah Login) |
| `refreshToken` | *Otomatis diisi* | *Otomatis diisi* | Refresh token (di-set otomatis setelah Login) |
| `clientId` | `1` | `1` | Client ID aktif (di-update otomatis saat Create Client) |
| `activityId` | `1` | `1` | Activity ID aktif (di-update otomatis saat Create Activity) |
| `quotationId` | `1` | `1` | Quotation ID aktif (di-update otomatis saat Create Quotation) |

---

## 🧪 Test Scripts & Automatic Variable Chaining

Koleksi ini menggunakan **Universal Compatibility Shim** yang kompatibel dengan runtime Insomnia (`insomnia.*`) maupun Postman (`pm.*`).

### 1. Auto-Login pada Pre-Request Script (Jika `accessToken` Kosong)
Setiap endpoint yang membutuhkan otentikasi dilengkapi dengan **Pre-Request Script**:
- Skrip memeriksa apakah `accessToken` di environment masih kosong atau belum diset.
- Jika kosong, skrip **otomatis memanggil `POST /api/v1/auth/login`** menggunakan kredensial `adminUsername` & `adminPassword`.
- Token yang diperoleh (`access_token` dan `refresh_token`) **otomatis disimpan ke Environment Variables** (`accessToken` dan `refreshToken`).
- Request saat ini langsung dieksekusi menggunakan token baru tersebut tanpa intervensi pengguna!

### 2. Auto Re-Login & Re-Request pada After-Response Script (Jika Respon 401)
Jika token kadaluwarsa atau terjadi status **401 Unauthorized**:
- **After-Response Script** langsung mendeteksi kode `401`.
- Skrip secara otomatis melakukan re-login ke `/api/v1/auth/login`.
- Memperbarui `accessToken` & `refreshToken` baru di Environment Variables.
- **Melakukan Re-Request otomatis** terhadap request yang gagal tadi dengan header `Authorization: Bearer <new_token>`.

### 3. Auto Entity ID Chaining
- `[POST] Create Client` ➔ otomatis menyimpan `jsonData.data.client_id` ke variabel `clientId`.
- `[POST] Create Activity` ➔ otomatis menyimpan `jsonData.data.id` ke variabel `activityId`.
- `[POST] Create Quotation` ➔ otomatis menyimpan `jsonData.data.quotation_id` ke variabel `quotationId`.

---

## 🚀 Cara Import ke Insomnia

### Langkah 1: Buka Insomnia dan Import
1. Buka aplikasi **Insomnia** (versi 10.x / 11.x / terbaru).
2. Klik tombol **Preferences** (ikon Gear di kanan atas) atau buka menu **Dashboard**.
3. Pilih **Import** ➔ **From File**.
4. Pilih file [`gin/docs/insomnia/collection.json`](./collection.json).
5. Insomnia akan membuat Workspace baru bernama **`Logistic BGS - API & gRPC Collection`**.

---

## ⚡ Cara Menjalankan & Menguji gRPC di Insomnia

### Opsi A: Menggunakan Embedded Proto (Otomatis dari Import)
1. Di sidebar kiri, buka folder **`v1.AuthService (gRPC)`**.
2. Klik request **`[gRPC] Validate Token - Valid Token`**.
3. Pastikan environment aktif adalah **`Base Environment`** atau **`Docker Gateway`**.
4. URL otomatis terisi: `{{ _.grpcUrl }}` (`localhost:50051`).
5. Method otomatis terpilih: `/v1.AuthService/Validate`.
6. Klik tombol **Send**.
7. Response gRPC binary akan di-decode secara otomatis menjadi JSON:
   ```json
   {
     "valid": true,
     "user_id": "1",
     "permissions": ["*"],
     "expires_in": "1079999",
     "errors": {}
   }
   ```

### Opsi B: Menggunakan gRPC Server Reflection (Auto-Discovery)
Server Go `apps/auth` sudah dilengkapi **gRPC Server Reflection** bawaan (`google.golang.org/grpc/reflection`).
1. Buat request baru di Insomnia, pilih tipe **gRPC**.
2. Masukkan URL: `localhost:50051` (atau `{{ _.grpcUrl }}`).
3. Pada dropdown **Select Method**, pilih **Use Server Reflection**.
4. Insomnia akan langsung membaca schema dari server `auth:50051` dan menampilkan method:
   - `v1.AuthService` ➔ `Validate`
5. Masukkan JSON payload di tab Body:
   ```json
   {
     "access_token": "{{ _.accessToken }}"
   }
   ```
6. Klik **Send**.

---

## 🔄 Alur Uji Coba Cepat (End-to-End)

1. Pastikan docker aktif:
   ```bash
   docker compose up -d
   ```
2. Buka folder **`Authentication & Session`** ➔ jalankan **`[POST] Login`** ➔ klik **Send**.
   - Status 200 OK.
   - Script otomatis mengisi `accessToken`.
3. Buka folder **`v1.AuthService (gRPC)`** ➔ jalankan **`[gRPC] Validate Token - Valid Token`** ➔ klik **Send**.
   - Validasi gRPC binary berjalan ultra-cepat (<1µs via L1 cache / Redis).
   - Menghasilkan `valid: true` dan permissions user.
