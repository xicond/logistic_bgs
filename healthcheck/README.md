# Healthcheck Micro-Utility (Zig)

Program healthcheck statis berukuran ultra-lean (~850 KB) berbasis **Zig** (`x86_64-linux-musl`), dirancang khusus untuk container Distroless (`gcr.io/distroless/static-debian12`) dan Alpine tanpa ketergantungan shell (`/bin/sh`) atau runtime dinamis libc.

## Fitur
- **Ultra-lean**: Binary berukuran ~850 KB (jauh lebih kecil dibandingkan Go ~8–10 MB).
- **Zero Dependencies**: Dicompile statis (`musl`, stripped), langsung berjalan di container distroless murni.
- **Configurable Target**: Menerima argument URL (misal: `http://127.0.0.1:8080/api/ping` atau `http://127.0.0.1:8082/healthz`).
- **Default Fallback**: Default URL `http://127.0.0.1:8080/api/ping`. Jika target menghasilkan status `404 Not Found`, otomatis mencoba fallback ke `/api/ping`.
- **Exit Codes**: Exit `0` jika status respons `< 400`, dan exit `1` jika request gagal / status `>= 400`.

## Cara Kompilasi

### 1. Menggunakan Docker Compose (Direkomendasikan)
```bash
docker compose run --rm compile_healthcheck
```
Output binary akan dibuat di `healthcheck/dist/healthcheck`.

### 2. Menggunakan Zig CLI Lokal (Jika terinstall)
```bash
zig build-exe main.zig -O ReleaseSmall -fstrip -target x86_64-linux-musl -femit-bin=dist/healthcheck
```
atau menggunakan `build.zig`:
```bash
zig build -Doptimize=ReleaseSmall -Dtarget=x86_64-linux-musl --prefix dist
```
