# AuthService gRPC & gRPC-Gateway Specification

Dokumentasi arsitektur, integrasi lintas bahasa (Go, Rust, Zig), dan konfigurasi reverse proxy untuk microservice autentikasi Logistic BGS.

---

## 1. Arsitektur & Topologi

Service Auth (`gin/apps/auth`) berjalan sebagai microservice mandiri yang melayani dua protokol secara konkuren:
1. **gRPC Server** (`GRPC_PORT=50051`): Untuk komunikasi internal RPC antar-microservice / lintas workspace (Rust, Zig, Go).
2. **RESTful HTTP / gRPC-Gateway** (`REST_PORT=8081` atau `:8080`): Reverse proxy JSON standar untuk frontend Vue3 atau HTTP client.

```mermaid
flowchart TD
    Client["Browser / Vue Client"] -->|HTTP / :80| Nginx["Nginx Gateway (:80)"]
    RustZig["External Service (Rust / Zig)"] -->|gRPC / :50051| Nginx
    
    subgraph Docker Network [logistic_bgs_default]
        Nginx -->|/v1/auth/*, /api/v1/auth/*| AuthREST["Auth HTTP Gateway (:8081)"]
        Nginx -->|/v1.AuthService/*| AuthGRPC["Auth gRPC Service (:50051)"]
        RustZig -.->|Internal direct gRPC| AuthGRPC
        
        AuthGRPC --> L1["L1 In-Memory Cache (sync.Map <1µs)"]
        AuthGRPC --> L2["L2 Redis Cache (user:perms:<id>)"]
        AuthGRPC --> DB["PostgreSQL Database (User Roles & Permissions)"]
    end
```

---

## 2. Nginx Reverse Proxy Configuration (`vue/nginx.dev.conf`)

Reverse proxy di Nginx dikonfigurasi untuk merutekan request HTTP REST, gRPC-Gateway, dan cleartext gRPC langsung ke backend service:

```nginx
upstream auth_backend {
    server auth:8081;
    keepalive 32;
}

upstream auth_grpc {
    server auth:50051;
}

server {
    listen 80;
    server_name localhost;

    # 1. Reverse proxy untuk Auth REST API & gRPC-Gateway
    location /v1/auth/ {
        proxy_pass http://auth_backend/v1/auth/;
        proxy_http_version 1.1;
        proxy_set_header Connection "";
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }

    location /api/v1/auth/ {
        proxy_pass http://auth_backend/api/v1/auth/;
        proxy_http_version 1.1;
        proxy_set_header Connection "";
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }

    # 2. gRPC Proxy untuk v1.AuthService
    location /v1.AuthService/ {
        grpc_pass grpc://auth_grpc;
        grpc_set_header Host $host;
        grpc_set_header X-Real-IP $remote_addr;
        grpc_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    }
}
```

---

## 3. Kontrak Protocol Buffers (`v1/auth.proto`)

File definisi protobuf berada di [`gin/proto/v1/auth.proto`](file:///Users/xicond/Workspace/www/logistic_bgs/gin/proto/v1/auth.proto):

```protobuf
syntax = "proto3";

package v1;

import "google/api/annotations.proto";

option go_package = "logistic_bgs/pkg/proto/v1;v1";

service AuthService {
  // Validate memverifikasi validitas token dan mengembalikan user ID, permissions, serta masa berlaku.
  rpc Validate (ValidateRequest) returns (ValidateResponse) {
    option (google.api.http) = {
      post: "/v1/auth/validate"
      body: "*"
    };
  }
}

message ValidateRequest {
  string access_token = 1;
}

message ErrorList {
  repeated string errors = 1;
}

message ValidateResponse {
  bool valid = 1;
  uint64 user_id = 2;
  repeated string permissions = 3;
  int64 expires_in = 4;
  map<string, ErrorList> errors = 5;
}
```

---

## 4. Format Payload Request & Response

### A. Token Valid (200 OK)
**Request**:
```json
POST /v1/auth/validate
Content-Type: application/json

{
  "access_token": "eyJhbGciOiJSUzI1NiIsInR5cCI6IkpXVCJ9..."
}
```
*Catatan: Nilai `access_token` dapat berupa JWT mentah maupun diawali prefix `Bearer `.*

**Response**:
```json
{
  "valid": true,
  "user_id": "1",
  "permissions": [
    "*"
  ],
  "expires_in": 86395,
  "errors": null
}
```

### B. Token Tidak Valid atau Expired (200 OK)
**Response**:
```json
{
  "valid": false,
  "user_id": "0",
  "permissions": [],
  "expires_in": 0,
  "errors": {
    "access_token": {
      "errors": [
        "invalid or expired token"
      ]
    }
  }
}
```

### C. Token Kosong / Missing (200 OK)
**Response**:
```json
{
  "valid": false,
  "user_id": "0",
  "permissions": [],
  "expires_in": 0,
  "errors": {
    "access_token": {
      "errors": [
        "access_token is required"
      ]
    }
  }
}
```

---

## 5. Panduan Integrasi Lintas Bahasa & Workspace

### A. Go (Client gRPC)
```go
package main

import (
	"context"
	"log"
	"time"

	v1 "logistic_bgs/pkg/proto/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func main() {
	conn, err := grpc.Dial("auth:50051", grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatalf("Failed to connect: %v", err)
	}
	defer conn.Close()

	client := v1.NewAuthServiceClient(conn)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	resp, err := client.Validate(ctx, &v1.ValidateRequest{
		AccessToken: "Bearer <YOUR_TOKEN>",
	})
	if err != nil {
		log.Fatalf("RPC error: %v", err)
	}

	if resp.Valid {
		log.Printf("User ID: %d, Permissions: %v, Expires In: %ds", resp.UserId, resp.Permissions, resp.ExpiresIn)
	} else {
		log.Printf("Invalid token: %v", resp.Errors)
	}
}
```

---

### B. Rust (Tonic & Prost)
Tambahkan dependency di `Cargo.toml`:
```toml
[dependencies]
tonic = "0.12"
prost = "0.13"
tokio = { version = "1.0", features = ["full"] }

[build-dependencies]
tonic-build = "0.12"
```

Di `build.rs`:
```rust
fn main() -> Result<(), Box<dyn std::error::Error>> {
    tonic_build::compile_protos("proto/v1/auth.proto")?;
    Ok(())
}
```

Di `src/main.rs`:
```rust
pub mod v1 {
    tonic::include_proto!("v1");
}

use v1::auth_service_client::AuthServiceClient;
use v1::ValidateRequest;

#[tokio::main]
async fn main() -> Result<(), Box<dyn std::error::Error>> {
    let mut client = AuthServiceClient::connect("http://auth:50051").await?;

    let request = tonic::Request::new(ValidateRequest {
        access_token: "eyJhbGciOi...".to_string(),
    });

    let response = client.validate(request).await?;
    let resp = response.into_inner();

    if resp.valid {
        println!("User {} is valid with permissions: {:?}", resp.user_id, resp.permissions);
    } else {
        println!("Invalid token: {:?}", resp.errors);
    }

    Ok(())
}
```

---

### C. Zig (Via HTTP Gateway atau C-gRPC Wrapper)
Untuk Zig, cara paling ringan tanpa external dependencies C++ yang berat adalah memanfaatkan endpoint HTTP gRPC-Gateway melalui `std.http.Client`:
```zig
const std = @import("std");

pub fn validateToken(allocator: std.mem.Allocator, token: []const u8) !bool {
    var client = std.http.Client{ .allocator = allocator };
    defer client.deinit();

    const uri = try std.Uri.parse("http://auth:8081/v1/auth/validate");
    var buf: [512]u8 = undefined;
    const body = try std.fmt.bufPrint(&buf, "{{\"access_token\":\"{s}\"}}", .{token});

    var server_header_buffer: [4096]u8 = undefined;
    var req = try client.open(.POST, uri, .{
        .server_header_buffer = &server_header_buffer,
        .extra_headers = &.{.{ .name = "content-type", .value = "application/json" }},
    });
    defer req.deinit();

    req.transfer_encoding = .{ .content_length = body.len };
    try req.send();
    try req.writeAll(body);
    try req.finish();
    try req.wait();

    return req.response.status == .ok;
}
```

---

### D. cURL / HTTP REST (Pengujian Cepat)
```bash
curl -X POST http://localhost/v1/auth/validate \
  -H "Content-Type: application/json" \
  -d '{"access_token": "eyJhbGciOiJSUzI1NiIs..."}'
```

---

## 6. Arsitektur Latensi Rendah (Low Latency)

Untuk memastikan respons instan (<1ms) saat ribuan request memvalidasi token bersamaan:
1. **Asymmetric RS256 Verification di RAM**: Token diverifikasi menggunakan public key OpenSSL yang sudah dimuat di memory tanpa query database.
2. **L1 In-Memory Cache (`sync.Map`)**: Permission user disimpan selama 1 menit di RAM instance lokal. Benchmark unit test menghasilkan latensi pembacaan **`185.323µs`**.
3. **L2 Redis Cache**: Key `user:perms:<user_id>` (TTL 5 menit) untuk berbagi permission cache antar replika instance.
4. **In-Process gRPC-Gateway**: Di `apps/auth/router.go`, gRPC-Gateway didaftarkan via `v1.RegisterAuthServiceHandlerServer` sehingga translasi JSON ke struct Go berjalan tanpa overhead loopback TCP network.
