# Panduan Menambah Microservice Baru (Add Service)

Dokumen ini menjelaskan langkah demi langkah untuk menambahkan **microservice baru** (contoh: service `billing`, `tracking`, atau `report`) ke dalam arsitektur **Logistic BGS Blue/Green Docker Swarm**.

---

## Ringkasan Alur

```
[1. Golang Apps]           [2. Dockerfile]             [3. Swarm Stacks]          [4. Gateway HAProxy]       [5. Vue Client]
gin/apps/<service>/   ──>  Target Runtime Stage  ──>   docker-stack.blue.yml  ──>  00_maps.conf (Upstream) ──> vue/src/services/
go.work + main.go          build-images.sh             docker-stack.green.yml      default.conf (Location)    api.ts (Auto Header)
```

---

## Langkah 1: Buat Microservice di Golang Workspace

1. **Buat folder module baru di [`gin/apps/<service_name>`](file://./gin/apps):**

   ```bash
   mkdir -p gin/apps/billing
   ```

2. **Daftarkan module ke [gin/go.work](file://./gin/go.work):**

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

4. **Tanam `AppVersion` di [`gin/apps/billing/main.go`](file://./gin/apps/billing/main.go):**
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

5. **Pasang header version middleware di [`gin/apps/billing/router.go`](file://./gin/apps/billing/router.go):**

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

       // Konfigurasi Allow methods mapping per endpoint untuk preflight OPTIONS
       allowMap := map[string]string{
           "/api/ping":            "GET, HEAD, OPTIONS",
           "/api/v1/billing":      "GET, POST, HEAD, OPTIONS",
           "/api/v1/billing/:id":  "GET, PUT, PATCH, DELETE, HEAD, OPTIONS",
       }
       router.Use(middleware.CORSMiddleware(allowMap))

       // Sematkan header X-Server-Version di setiap HTTP response
       router.Use(func(c *gin.Context) {
           c.Header("X-Server-Version", AppVersion)
           c.Next()
       })

       // Handler ringan untuk tandem HEAD
       headHandler := func(c *gin.Context) {
           c.Header("Content-Type", "application/json; charset=utf-8")
           c.Status(http.StatusOK)
       }

       // Healthcheck ping (GET + tandem HEAD)
       router.GET("/api/ping", handlers.Ping)
       router.HEAD("/api/ping", headHandler)

       apiV1 := router.Group("/api/v1/billing")
       {
           // Daftarkan endpoint service dengan tandem HEAD untuk setiap GET:
           apiV1.GET("", billingHandler.List)
           apiV1.HEAD("", headHandler)
           apiV1.GET("/:id", billingHandler.Get)
           apiV1.HEAD("/:id", headHandler)
           apiV1.POST("", billingHandler.Create)
       }

       return router
   }
   ```

---

## Langkah 2: Daftarkan Target Build di Dockerfile & Script

1. **Update [`gin/Dockerfile`](file://./gin/Dockerfile):**
   Tambahkan kompilasi binary di stage `builder` dan runtime stage baru:

   ```dockerfile
   # --- Di dalam stage builder ---
   # Build Billing binary
   WORKDIR /workspace/apps/billing
   RUN --mount=type=cache,target=/go/pkg/mod \
       --mount=type=cache,target=/root/.cache/go-build \
       CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -tags nomsgpack -trimpath -ldflags="-w -s" -o /workspace/bin/billing .

   # --- Pilihan A: Runtime Standar Distroless Tanpa Python (Direkomendasikan) ---
   FROM gcr.io/distroless/static-debian13:nonroot AS billing-runtime
   ENV TZ=Asia/Jakarta
   WORKDIR /app
   COPY --from=builder /workspace/bin/billing /app/billing
   COPY healthcheck/dist/healthcheck /app/healthcheck
   COPY --chown=nonroot:nonroot gin/certs /app/certs
   EXPOSE 8080
   CMD ["/app/billing"]

   # --- Pilihan B: Runtime Alpine Dengan Python3 (Hanya jika service butuh Python) ---
   FROM alpine:3.24 AS billing-runtime-py
   RUN apk add --no-cache ca-certificates tzdata python3
   ENV TZ=Asia/Jakarta
   WORKDIR /app
   COPY --from=builder /workspace/bin/billing /app/billing
   COPY healthcheck/dist/healthcheck /app/healthcheck
   COPY gin/certs /app/certs
   EXPOSE 8080
   CMD ["/app/billing"]
   ```

2. **Daftarkan image baru di [`production/scripts/build-images.sh`](file://./production/scripts/build-images.sh):**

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

### A. [`production/docker-stack.blue.yml`](file://./production/docker-stack.blue.yml)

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
    configs:
      - source: jwt_access_public_pem
        target: /app/certs/jwt_access_public.pem
        mode: 0444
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

### B. [`production/docker-stack.green.yml`](file://./production/docker-stack.green.yml)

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

## Langkah 4: Daftarkan Routing di HAProxy Gateway

1. **Tambahkan routing & backend di [`production/gateway/haproxy.cfg`](file://./production/gateway/haproxy.cfg):**

   Pada section `frontend gateway_http`:

   ```haproxy
   # REST API Billing
   acl is_billing path_beg /api/v1/billing/
   use_backend be_billing_blue if is_billing { var(txn.pool) -m str blue }
   use_backend be_billing_green if is_billing { var(txn.pool) -m str green }

   # Jika microservice melayani gRPC:
   acl is_billing_grpc path_beg /v1.BillingService/
   use_backend be_billing_grpc_blue if is_billing_grpc { var(txn.pool) -m str blue }
   use_backend be_billing_grpc_green if is_billing_grpc { var(txn.pool) -m str green }
   ```

   Pada section `BACKENDS`:

   ```haproxy
   # REST Backends
   backend be_billing_blue
       mode http
       server billing_blue bgs_billing_blue:8080 check resolvers docker init-addr none

   backend be_billing_green
       mode http
       server billing_green bgs_billing_green:8080 check resolvers docker init-addr none

   # gRPC Backends (proto h2)
   backend be_billing_grpc_blue
       mode http
       server billing_blue bgs_billing_blue:50052 check resolvers docker init-addr none proto h2

   backend be_billing_grpc_green
       mode http
       server billing_green bgs_billing_green:50052 check resolvers docker init-addr none proto h2
   ```

2. **Deploy / Reload Gateway tanpa downtime:**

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
