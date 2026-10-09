# Panduan Menambah Microservice Baru (Add Service)

Dokumen ini menjelaskan langkah demi langkah untuk menambahkan **microservice baru** (contoh: service `billing`, `tracking`, atau `report`) ke dalam arsitektur **Logistic BGS Blue/Green Docker Swarm**.

---

## Ringkasan Alur

```
[1. Golang Apps]           [2. Dockerfile]             [3. Swarm Stacks]          [4. Gateway Nginx]         [5. Vue Client]
gin/apps/<service>/   ──>  Target Runtime Stage  ──>   docker-stack.blue.yml  ──>  00_maps.conf (Upstream) ──> vue/src/services/
go.work + main.go          build-images.sh             docker-stack.green.yml      default.conf (Location)    api.ts (Auto Header)
```

---

## Langkah 1: Buat Microservice di Golang Workspace

1. **Buat folder module baru di [`gin/apps/<service_name>`](file:///Users/xicond/Workspace/www/logistic_bgs/gin/apps):**
   ```bash
   mkdir -p gin/apps/billing
   ```

2. **Daftarkan module ke [gin/go.work](file:///Users/xicond/Workspace/www/logistic_bgs/gin/go.work):**
   ```go
   go 1.26.8

   use (
       ./apps/auth
       ./apps/server
       ./apps/billing   // <-- Daftarkan service baru di sini
       ./e2e
       ./pkg
   )
   ```

3. **Inisialisasi `go.mod` (jika module mandiri):**
   ```bash
   cd gin/apps/billing
   go mod init logistic_bgs/apps/billing
   ```

4. **Tanam `AppVersion` di [`gin/apps/billing/main.go`](file:///Users/xicond/Workspace/www/logistic_bgs/gin/apps/billing/main.go):**
   Setiap microservice **wajib** menanam konstanta versi:
   ```go
   package main

   import (
       "fmt"
       "log"
       "net/http"
       "logistic_bgs/pkg/config"
       "logistic_bgs/pkg/database"
   )

   // AppVersion mendefinisikan semantic version microservice ini
   const AppVersion = "1.0.0"

   func main() {
       cfg := config.LoadConfig()
       log.Printf("[Billing] Initializing Billing Microservice v%s on port %s", AppVersion, cfg.ServerPort)

       dbInstance, err := database.Connect(cfg)
       if err != nil {
           log.Fatalf("Database connection failed: %v", err)
       }

       router := SetupRouter(cfg, dbInstance)

       serverAddr := fmt.Sprintf(":%s", cfg.ServerPort)
       srv := &http.Server{
           Addr:    serverAddr,
           Handler: router,
       }
       if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
           log.Fatalf("Server listen failed: %v", err)
       }
   }
   ```

5. **Pasang header version middleware di [`gin/apps/billing/router.go`](file:///Users/xicond/Workspace/www/logistic_bgs/gin/apps/billing/router.go):**
   ```go
   package main

   import (
       "logistic_bgs/pkg/config"
       "logistic_bgs/pkg/database"
       "logistic_bgs/pkg/handlers"
       "logistic_bgs/pkg/middleware"
       "github.com/gin-gonic/gin"
   )

   func SetupRouter(cfg *config.Config, db *database.DBInstance) *gin.Engine {
       router := gin.New()
       router.Use(gin.Recovery())
       router.Use(middleware.CORSMiddleware())

       // Sematkan header X-Server-Version di setiap HTTP response
       router.Use(func(c *gin.Context) {
           c.Header("X-Server-Version", AppVersion)
           c.Next()
       })

       // Healthcheck ping
       router.GET("/ping", handlers.Ping)

       apiV1 := router.Group("/api/v1/billing")
       {
           // daftarkan endpoint service di sini
       }

       return router
   }
   ```

---

## Langkah 2: Daftarkan Target Build di Dockerfile & Script

1. **Update [`gin/Dockerfile`](file:///Users/xicond/Workspace/www/logistic_bgs/gin/Dockerfile):**
   Tambahkan kompilasi binary di stage `builder` dan runtime stage baru:

   ```dockerfile
   # --- Di dalam stage builder ---
   # Build Billing binary
   WORKDIR /workspace/apps/billing
   RUN --mount=type=cache,target=/go/pkg/mod \
       --mount=type=cache,target=/root/.cache/go-build \
       CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-w -s" -o /workspace/bin/billing .

   # --- Pilihan A: Runtime Standar Distroless Tanpa Python (Direkomendasikan) ---
   FROM gcr.io/distroless/static-debian12 AS billing-runtime
   ENV TZ=Asia/Jakarta
   WORKDIR /app
   COPY --from=builder /workspace/bin/billing /app/billing
   COPY --from=builder /workspace/bin/healthcheck /app/healthcheck
   COPY gin/certs /app/certs
   EXPOSE 8080
   CMD ["/app/billing"]

   # --- Pilihan B: Runtime Alpine Dengan Python3 (Hanya jika service butuh Python) ---
   FROM alpine:3.20 AS billing-runtime-py
   RUN apk add --no-cache ca-certificates tzdata python3
   ENV TZ=Asia/Jakarta
   WORKDIR /app
   COPY --from=builder /workspace/bin/billing /app/billing
   COPY --from=builder /workspace/bin/healthcheck /app/healthcheck
   COPY gin/certs /app/certs
   EXPOSE 8080
   CMD ["/app/billing"]
   ```

2. **Daftarkan image baru di [`production/scripts/build-images.sh`](file:///Users/xicond/Workspace/www/logistic_bgs/production/scripts/build-images.sh):**
   ```bash
   echo "==> Building Billing Microservice (${AUTH_TARGET:-billing-runtime})..."
   docker build \
     -t "${REGISTRY}/billing:${VERSION}" \
     --target billing-runtime \
     -f "${ROOT_DIR}/gin/Dockerfile" \
     "${ROOT_DIR}"
   ```

---

## Langkah 3: Daftarkan Service di Docker Swarm Stack

Tambahkan definisi service ke kedua file stack:

### A. [`production/docker-stack.blue.yml`](file:///Users/xicond/Workspace/www/logistic_bgs/production/docker-stack.blue.yml)
```yaml
  # Blue Billing Microservice
  billing:
    image: ${IMAGE_REGISTRY:-logistic_bgs}/billing:${VERSION_BLUE:-1.0.0}
    environment:
      PORT: 8080
      APP_ENV: ${APP_ENV:-production}
      DB_HOST: postgres
      DB_PORT: 5432
      DB_USER: ${DB_USER:-bgs_admin}
      DB_PASSWORD: ${DB_PASSWORD}
      DB_NAME: ${DB_NAME:-logistic_bgs_prod}
      REDIS_HOST: redis
      REDIS_PORT: 6379
      GOGC: ${GOGC:-100}
      GOMEMLIMIT: ${GOMEMLIMIT:-512MiB}
    networks:
      bgs-net:
        aliases:
          - bgs_billing_blue
    deploy:
      mode: replicated
      replicas: ${REPLICAS_BILLING:-2}
      update_config:
        parallelism: 1
        delay: 5s
        failure_action: rollback
        order: start-first
      restart_policy:
        condition: on-failure
      resources:
        limits:
          cpus: "1.0"
          memory: 512M
    healthcheck:
      test: [ "CMD", "/app/healthcheck" ]
      interval: 10s
      timeout: 3s
      retries: 3
```

### B. [`production/docker-stack.green.yml`](file:///Users/xicond/Workspace/www/logistic_bgs/production/docker-stack.green.yml)
Salin konfigurasi yang sama, ubah versi dan alias network:
```yaml
  billing:
    image: ${IMAGE_REGISTRY:-logistic_bgs}/billing:${VERSION_GREEN:-2.0.0}
    ...
    networks:
      bgs-net:
        aliases:
          - bgs_billing_green
```

---

## Langkah 4: Daftarkan Routing di Nginx Gateway

1. **Tambahkan mapping upstream di [`production/gateway/conf.d/00_maps.conf`](file:///Users/xicond/Workspace/www/logistic_bgs/production/gateway/conf.d/00_maps.conf):**
   ```nginx
   map $backend_pool $billing_upstream {
       "blue"         http://bgs_billing_blue:8080;
       "green"        http://bgs_billing_green:8080;
       default        http://bgs_billing_green:8080;
   }
   ```

   # Jika microservice juga melayani gRPC (misal port 50051/50052):
   map $backend_pool $billing_grpc_upstream {
       "blue"         grpc://bgs_billing_blue:50052;
       "green"        grpc://bgs_billing_green:50052;
       default        grpc://bgs_billing_green:50052;
   }
   ```

2. **Tambahkan location block di [`production/gateway/conf.d/default.conf`](file:///Users/xicond/Workspace/www/logistic_bgs/production/gateway/conf.d/default.conf):**
   ```nginx
   location /api/v1/billing/ {
       proxy_pass $billing_upstream;
       proxy_http_version 1.1;
       proxy_set_header Connection "";
       proxy_set_header Host $host;
       proxy_set_header X-Real-IP $remote_addr;
       proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
       proxy_set_header X-Forwarded-Proto $scheme;
       proxy_set_header X-Client-Version $http_x_client_version;
   }

   # Jika microservice melayani gRPC:
   location /v1.BillingService/ {
       grpc_connect_timeout 5s;
       grpc_read_timeout 30s;
       grpc_send_timeout 30s;
       grpc_pass $billing_grpc_upstream;
       grpc_set_header Host $host;
       grpc_set_header X-Client-Version $http_x_client_version;
   }
   ```

3. **Reload Gateway tanpa downtime:**
   ```bash
   cd production
   ./deploy.sh gateway
   ```

---

## Verifikasi Service Baru

Setelah dideploy, Anda bisa memverifikasi service baru secara terpisah:

```bash
# 1. Test ke pool Blue
curl -i -H "X-Client-Version: 1.0.0" http://localhost/api/v1/billing/ping

# 2. Test ke pool Green
curl -i -H "X-Client-Version: 2.0.0" http://localhost/api/v1/billing/ping
```
Respon akan mengembalikan header:
```http
HTTP/1.1 200 OK
X-Served-By-Pool: green (atau blue)
X-Server-Version: 1.0.0
```
