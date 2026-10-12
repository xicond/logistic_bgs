# Panduan Deploy Green Dengan Konflik Versi (Breaking Change Version Conflict Deployment)

Dokumen ini menjelaskan prosedur deployment **Green Release dengan perubahan mayor / breaking changes** (perubahan schema payload API, breaking changes data, redesign UI, atau major migration dari v1.x ke v2.x).

Pada skenario ini, **klien lama (v1.x) dan klien baru (v2.x) tidak kompatibel jika tertukar pool**. Sistem memanfaatkan header `X-Client-Version`, cookie `client_version`, dan fallback aset HAProxy Gateway untuk memastikan transisi berjalan mulus tanpa mengganggu pengguna aktif.

---

## 1. Karakteristik & Arsitektur Routing

```
                  Request dari Browser / PWA Client
                                 │
                 ┌───────────────┴───────────────┐
                 │ Cek Header: X-Client-Version  │
                 │ atau Cookie: client_version   │
                 └───────────────┬───────────────┘
                                 │
            ┌────────────────────┴────────────────────┐
            ▼                                         ▼
   Versi 1.x.x (Client Lama)                 Versi 2.x.x (Client Baru / Default)
            │                                         │
            ▼                                         ▼
┌───────────────────────────────┐         ┌───────────────────────────────┐
│       BLUE POOL (v1.0.0)      │         │      GREEN POOL (v2.0.0)      │
│  Stack Name: bgs_blue         │         │  Stack Name: bgs_green        │
├───────────────────────────────┤         ├───────────────────────────────┤
│ • bgs_auth_blue               │         │ • bgs_auth_green              │
│ • bgs_server_blue             │         │ • bgs_server_green            │
│ • bgs_client_blue             │         │ • bgs_client_green            │
└───────────────────────────────┘         └───────────────────────────────┘
```

---

## 2. Langkah-Langkah Perubahan Kode (Version Bumping)

### Langkah 1: Naikkan Versi Frontend di `vue/package.json`
Buka [`vue/package.json`](file:///Users/xicond/Workspace/www/logistic_bgs/vue/package.json) dan naikkan nomor versinya (misalnya dari `1.0.0` ke `2.0.0`):
```json
{
  "name": "logistic-bgs-vue",
  "version": "2.0.0",
  ...
}
```
> **Dampak:** Vite build akan menginjeksi konstanta `__APP_VERSION__ = "2.0.0"`. Axios request interceptor di [`vue/src/services/api.ts`](file:///Users/xicond/Workspace/www/logistic_bgs/vue/src/services/api.ts) otomatis menyematkan header `X-Client-Version: 2.0.0`, dan [`vue/src/main.ts`](file:///Users/xicond/Workspace/www/logistic_bgs/vue/src/main.ts) mencatat cookie `client_version=2.0.0`.

---

### Langkah 2: Naikkan Konstanta Versi di Golang Microservices
Ubah konstanta `const AppVersion` di setiap workspace microservice di [`gin/apps`](file:///Users/xicond/Workspace/www/logistic_bgs/gin/apps):

1. **[`gin/apps/server/main.go`](file:///Users/xicond/Workspace/www/logistic_bgs/gin/apps/server/main.go):**
   ```go
   // Ubah dari "1.0.0" menjadi "2.0.0"
   const AppVersion = "2.0.0"
   ```

2. **[`gin/apps/auth/main.go`](file:///Users/xicond/Workspace/www/logistic_bgs/gin/apps/auth/main.go):**
   ```go
   // Ubah dari "1.0.0" menjadi "2.0.0"
   const AppVersion = "2.0.0"
   ```

3. *(Jika ada service baru lainnya di `gin/apps/*`, lakukan hal yang sama).*

---

## 3. Langkah-Langkah Deployment

### Langkah 1: Build Docker Images Versi Baru (2.0.0)
Eksekusi build untuk seluruh microservice dan frontend dengan tag `2.0.0`:
```bash
cd production
./deploy.sh build 2.0.0
```

### Langkah 2: Deploy Stack Green ke Docker Swarm
Jalankan stack Green versi `2.0.0` berdampingan dengan stack Blue yang masih aktif:
```bash
./deploy.sh green 2.0.0
```

### Langkah 3: Verifikasi Green Pool Secara Terisolasi
Uji endpoint Green secara spesifik menggunakan header `X-Client-Version: 2.0.0` sebelum mengarahkan user umum:
```bash
# Verifikasi server microservice Green
curl -i -H "X-Client-Version: 2.0.0" http://localhost/api/ping

# Cek response header:
# X-Served-By-Pool: green
# X-Server-Version: 2.0.0
```

### Langkah 4: Alihkan Trafik Default ke Green
Arahkan trafik standar (user baru / tanpa header khusus) ke Green:
```bash
./deploy.sh switch green
```

> **Bagaimana sistem menangani konflik versi saat ini?**
> 1. **Client Baru (v2.x):** Mengirim header `X-Client-Version: 2.0.0` -> Masuk ke **Green**.
> 2. **Client Lama (v1.x):** PWA user yang masih terbuka di browser lama tetap mengirim `X-Client-Version: 1.0.0` -> Dipaksa masuk ke **Blue** tanpa error.
> 3. **Aset Chunk Lama:** Jika user lama meminta `/assets/old-chunk-v1.js`, Gateway HAProxy otomatis fallback (`retry-on 404 backup`) ke Blue jika Green mengembalikan 404, mencegah `ChunkLoadError`.

---

## 4. Masa Asesmen (1 Minggu Observasi)

Biarkan kedua pool Blue (v1.0.0) dan Green (v2.0.0) berjalan bersamaan selama 7 hari.

### Apa yang Dipantau:
1. **Migrasi Pengguna:**
   Periksa log Gateway untuk melihat transisi traffic dari `pool="blue"` ke `pool="green"`:
   ```bash
   docker service logs -f bgs_gateway_gateway --tail 100 | grep pool=
   ```
   Seiring berjalannya hari, request ke Blue akan menurun karena PWA service worker mendeteksi versi baru dan mengupdate cache user saat navigasi route.

2. **Error Rate & Breaking Change Validation:**
   Pastikan tidak ada laporan API incompatibilities atau bug kritis pada Green.

---

## 5. Keputusan Pasca-Asesmen (After Assessment Decision)

Setelah asesmen 1 minggu:

---

### OPSI A: Ditemukan Masalah Kritis pada v2.0.0 (Keep Blue, Cancel Green)

Jika Green v2.0.0 memiliki bug fatal atau breaking change yang tidak dapat ditoleransi:

1. **Kembalikan Trafik Default ke Blue (Instant Rollback):**
   ```bash
   ./deploy.sh switch blue
   ```
   *Seluruh trafik standar langsung kembali dilayani oleh Blue v1.0.0.*

2. **Hentikan dan Hapus Stack Green:**
   ```bash
   ./deploy.sh stop green
   ```

3. **Verifikasi:**
   ```bash
   ./deploy.sh status
   ```
   *Hasil:* Blue v1.0.0 tetap aman melayani sistem, Green dibatalkan. Tim dapat merevisi kode sebelum deploy ulang.

---

### OPSI B: Sukses & Transisi Selesai (Keep Green, Destroy Blue)

Jika Green v2.0.0 stabil dan seluruh klien telah bertransisi ke versi baru:

1. **Pastikan 100% Trafik pada Green:**
   ```bash
   ./deploy.sh switch green
   ```

2. **Hancurkan Stack Blue (Destroy Blue):**
   ```bash
   ./deploy.sh stop blue
   ```

3. **Verifikasi Status Swarm:**
   ```bash
   ./deploy.sh status
   ```
   *Hasil:* Stack Blue v1.0.0 berhasil dihancurkan, resource memory & CPU dibebaskan, dan Green v2.0.0 kini menjadi sistem produksi tunggal yang aktif.

---

## 6. Ringkasan Perintah

```bash
# 1. Bump version di package.json dan main.go ke 2.0.0

# 2. Build & Deploy Green
./deploy.sh build 2.0.0
./deploy.sh green 2.0.0

# 3. Test & Switch default traffic ke Green
curl -i -H "X-Client-Version: 2.0.0" http://localhost/api/ping
./deploy.sh switch green

# 4. Asesmen 1 Minggu...

# Pilihan A: Rollback (Keep Blue, Cancel Green)
./deploy.sh switch blue
./deploy.sh stop green

# Pilihan B: Finalisasi (Keep Green, Destroy Blue)
./deploy.sh switch green
./deploy.sh stop blue
```
