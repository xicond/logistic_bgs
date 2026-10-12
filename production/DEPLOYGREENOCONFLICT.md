# Panduan Deploy Green Tanpa Konflik (No-Conflict Canary Deployment)

Dokumen ini menjelaskan prosedur deployment **Green Release tanpa breaking changes** (backward-compatible, bug fixes, optimasi query, minor enhancements) di mana kedua pool (Blue & Green) dapat melayani request tanpa perlu segregasi ketat berdasarkan header `$http_x_client_version`.

Trafik diarahkan menggunakan **persentase murni (Canary Traffic Split)** misalnya **50% Green / 50% Blue** (persentase dapat disesuaikan) selama masa asesmen (misal 1 minggu).

---

## 1. Karakteristik & Kapan Digunakan

| Aspek | Penjelasan |
| :--- | :--- |
| **Tipe Perubahan** | Backward-compatible (tidak ada breaking changes pada kontrak API atau format data). |
| **Routing Mode** | `percentage_only` (mengabaikan versi header `$http_x_client_version`). |
| **Strategi Trafik** | Canary split dinamis (misal 50% Green, 50% Blue, atau 20% Green, 80% Blue). |
| **Masa Asesmen** | Berjalan berdampingan selama periode observasi (misal 7 hari). |
| **Hasil Akhir** | **Opsi A:** Ada isu -> Keep Blue, batalkan Green.<br>**Opsi B:** Sukses -> Keep Green, hancurkan (destroy) Blue. |

---

## 2. Langkah-Langkah Deployment

### Langkah 1: Build Docker Images Versi Green
Build image aplikasi untuk versi target (misal versi `1.1.0` atau `2.0.0`):
```bash
cd production
./deploy.sh build 1.1.0
```

### Langkah 2: Deploy Stack Green ke Docker Swarm
Deploy microservices pool Green berdampingan dengan Blue yang sedang aktif melayani user:
```bash
./deploy.sh green 1.1.0
```
> **Catatan:** Pada tahap ini, stack Green sudah menyala dan sehat di background, namun seluruh trafik publik masih berada di Blue.

### Langkah 3: Verifikasi Healthcheck Internal Green
Pastikan seluruh replica Green (`auth`, `server`, `client`) berjalan normal:
```bash
# Periksa status replika
./deploy.sh status

# Test langsung ke service internal Green via VIP Swarm
docker exec -it $(docker ps -q -f name=bgs_gateway | head -n1) wget -qO- http://bgs_server_green:8080/api/ping
```

---

## 3. Mengaktifkan Traffic Split (Canary Transition)

Gunakan perintah `switch split <persentase> pure` untuk mengalihkan persentase trafik secara acak berdasarkan IP & User-Agent client **tanpa memedulikan header versi**:

### A. Split 50% Green / 50% Blue (Standar)
```bash
./deploy.sh switch split 50 pure
```

### B. Persentase Kustom (Gradual Ramp-Up)
Jika ingin memulai dengan porsi lebih kecil terlebih dahulu:
```bash
# Mulai dengan 10% ke Green, 90% ke Blue
./deploy.sh switch split 10 pure

# Naikkan ke 20% ke Green, 80% ke Blue
./deploy.sh switch split 20 pure

# Naikkan ke 50% Green / 50% Blue
./deploy.sh switch split 50 pure
```

Konfigurasi ini langsung aktif **secara instan dengan zero-downtime** melalui hot-reload HAProxy Gateway.

---

## 4. Masa Asesmen (1 Minggu Observasi)

Selama masa observasi (misal 7 hari), sistem berjalan dengan Blue dan Green aktif bersamaan. Pantau metrik-metrik berikut:

1. **Error Rate & Response Code (5xx / 4xx):**
   ```bash
   # Pantau access log gateway untuk melihat distribusi pool
   docker service logs -f bgs_gateway_gateway --tail 50
   ```
   Setiap log mencatat atribut `pool="green"` atau `pool="blue"`.

2. **Latency & Response Time:**
   Bandingkan response time Green vs Blue pada endpoint berat (misal import quotation, generate proforma).

3. **Database & Redis Concurrency:**
   Pastikan connection pool PostgreSQL stabil dan tidak ada deadlock.

4. **Status Replicas:**
   ```bash
   ./deploy.sh status
   ```

---

## 5. Keputusan Pasca-Asesmen (After Assessment Decision)

Setelah masa asesmen 1 minggu selesai, lakukan salah satu dari dua keputusan berikut:

---

### OPSI A: Ditemukan Masalah / Regresi (Keep Blue, Cancel Green)

Jika ditemukan anomali performa, memory leak, atau bug fungsional pada Green:

1. **Kembalikan 100% Trafik Publik ke Blue (Instant Rollback):**
   ```bash
   ./deploy.sh switch blue
   ```
   *Dalam < 1 detik, seluruh trafik kembali dialihkan sepenuhnya ke Blue tanpa ada downtime bagi user.*

2. **Hentikan dan Hapus Stack Green (Cancel Green):**
   ```bash
   ./deploy.sh stop green
   ```

3. **Verifikasi Status:**
   ```bash
   ./deploy.sh status
   ```
   *Hasil:* Blue tetap aktif melayani 100% trafik publik, resource server Green telah dibersihkan.

---

### OPSI B: Sukses & Stabil (Keep Green, Destroy Blue)

Jika Green terbukti stabil, performa baik, dan tidak ada kendala:

1. **Arahkan 100% Trafik Publik ke Green Permanen:**
   ```bash
   ./deploy.sh switch green
   ```

2. **Hancurkan dan Hapus Stack Blue (Destroy Blue):**
   ```bash
   ./deploy.sh stop blue
   ```

3. **Verifikasi Status:**
   ```bash
   ./deploy.sh status
   ```
   *Hasil:* Green kini menjadi pool produksi tunggal yang aktif melayani 100% trafik, dan resource RAM/CPU stack Blue telah dibebaskan sepenuhnya.

---

## 6. Ringkasan Perintah Penting

```bash
# Deploy Green
./deploy.sh build 1.1.0
./deploy.sh green 1.1.0

# Split 50% / 50% tanpa bergantung version header
./deploy.sh switch split 50 pure

# Pilihan A: Batalkan (Rollback)
./deploy.sh switch blue
./deploy.sh stop green

# Pilihan B: Promosikan (Keep Green & Destroy Blue)
./deploy.sh switch green
./deploy.sh stop blue
```
