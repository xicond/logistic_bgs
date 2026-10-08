# Logistic BGS API & Architecture Documentation

Kumpulan dokumentasi teknis, kontrak API, spesifikasi microservice, dan panduan integrasi sistem backend Logistic BGS.

---

## Daftar Dokumentasi

| Dokumen | Deskripsi |
| :--- | :--- |
| [**AUTH_GRPC_SERVICE.md**](./AUTH_GRPC_SERVICE.md) | Spesifikasi lengkap gRPC `v1.AuthService.Validate`, stubs gRPC-Gateway, topologi dual-port (`:50051` & `:8081`), Nginx reverse proxy routes, dan panduan integrasi multi-language (Go, Rust, Zig). |
| [**postman/collection.json**](./postman/collection.json) | Postman Collection v2.1.0 lengkap dengan pre-script authentication, unit assertion tests, dan response sample 200 & 400 untuk semua endpoint. |
| [**postman/environment.json**](./postman/environment.json) | Konfigurasi variabel environment Postman untuk local testing (`baseUrl`, credentials, tokens). |

---

## Arsitektur Singkat

```
Frontend (Vue3 / Element Plus) ─┐
                                ├─> Nginx Gateway (:80) ──┬─> /api/*        ──> Server Core (:8080)
External (Rust / Zig Microsvc) ─┘                         ├─> /v1/auth/*    ──> Auth Gateway (:8081)
                                                          └─> /v1.Auth*     ──> Auth gRPC (:50051)
```
