package main

import (
	"context"
	"errors"
	"log"
	"net"
	"os"
	"os/signal"
	"runtime/debug"
	"strconv"
	"sync/atomic"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/valyala/fasthttp"

	"logistic_bgs/pkg/database"
	"logistic_bgs/pkg/redis"
)

// main initializes runtime garbage collection parameters, loads OpenSSL RSA public key,
// starts the ultra-low latency FastHTTP auth validation server, and coordinates graceful shutdown.
func main() {
	cfg, err := LoadConfig()
	if err != nil {
		log.Fatalf("[Auth-FastHTTP] Initialization failed: %v", err)
	}

	// Runtime tuning per SPECIFICATION.md
	if gogcVal, err := strconv.Atoi(cfg.GOGC); err == nil && gogcVal > 0 {
		debug.SetGCPercent(gogcVal)
		log.Printf("[Auth-FastHTTP] Runtime GOGC tuned to %d%%", gogcVal)
	}

	ctx, cancel := context.WithCancel(context.Background())

	// Initialize Redis Singleton for JWT and RBAC caching (non-blocking graceful fallback)
	if cfg.PkgConfig != nil {
		_ = redis.GetRedisClient(cfg.PkgConfig)
		log.Println("[Auth-FastHTTP] Initialized Redis singleton for JWT and RBAC caching")
	}

	authServer := NewAuthFastHTTPServer(cfg, nil)

	// Connect to database asynchronously in the background so FastHTTP listener starts immediately
	if cfg.PkgConfig != nil && cfg.PkgConfig.DBHost != "" {
		go func() {
			for {
				select {
				case <-ctx.Done():
					return
				default:
				}

				db, err := database.Connect(cfg.PkgConfig)
				if err == nil {
					authServer.SetDBInstance(db)
					log.Println("[Auth-FastHTTP] Connected to database with RBAC permission cache enabled")
					return
				}
				log.Printf("[Auth-FastHTTP] Warning: DB connection unavailable: %v. Retrying in 3s...", err)

				select {
				case <-ctx.Done():
					return
				case <-time.After(3 * time.Second):
				}
			}
		}()
	}

	// ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	addr := ":" + cfg.Port

	// Konfigurasi ListenConfig dengan SO_REUSEPORT
	lc := net.ListenConfig{
		Control: func(network, address string, c syscall.RawConn) error {
			var opErr error
			err := c.Control(func(fd uintptr) {
				opErr = unix.SetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_REUSEPORT, 1)
			})
			if err != nil {
				return err
			}
			return opErr
		},
	}

	ln, err := lc.Listen(ctx, "tcp", addr)
	if err != nil {
		cancel()
		log.Fatalf("[Auth-FastHTTP] Failed to listen on %s: %v", addr, err)
	}

	server := &fasthttp.Server{
		Handler:                       authServer.HandleRequest,
		Name:                          "Auth-FastHTTP/" + AppVersion,
		ReadTimeout:                   5 * time.Second,
		WriteTimeout:                  5 * time.Second,
		IdleTimeout:                   60 * time.Second,
		MaxConnsPerIP:                 0,
		MaxRequestsPerConn:            0,
		TCPKeepalive:                  true,
		TCPKeepalivePeriod:            1 * time.Minute,
		DisableHeaderNamesNormalizing: false,
	}

	// server := &fasthttp.Server{
	// 	Handler:                       authServer.HandleRequest,
	// 	Name:                          "Auth-FastHTTP/" + AppVersion,
	// 	ReadTimeout:                   5 * time.Second,
	// 	WriteTimeout:                  5 * time.Second,
	// 	IdleTimeout:                   60 * time.Second,
	// 	MaxConnsPerIP:                 0,
	// 	MaxRequestsPerConn:            0,
	// 	TCPKeepalive:                  true,
	// 	TCPKeepalivePeriod:            1 * time.Minute,
	// 	DisableHeaderNamesNormalizing: false,
	// }

	// // Bind TCP listener synchronously so port is listening immediately on process start
	// ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", addr)
	// if err != nil {
	// 	cancel()
	// 	log.Fatalf("[Auth-FastHTTP] Failed to listen on %s: %v", addr, err)
	// }

	stopChan := make(chan os.Signal, 1)
	signal.Notify(stopChan, os.Interrupt, syscall.SIGTERM, syscall.SIGINT)

	var isShuttingDown atomic.Bool

	go func() {
		log.Printf("[Auth-FastHTTP] Server v%s listening on %s (env: %s, endpoint: /api/v1/auth/validate-token)",
			AppVersion, addr, cfg.AppEnv)
		if err := server.Serve(ln); err != nil && !isShuttingDown.Load() && !errors.Is(err, net.ErrClosed) {
			log.Fatalf("[Auth-FastHTTP] Server fatal error: %v", err)
		}
	}()

	<-stopChan
	isShuttingDown.Store(true)
	cancel() // Cancel background reconnection goroutine
	log.Println("[Auth-FastHTTP] Graceful shutdown initiated...")

	// FastHTTP graceful shutdown with a safety deadline
	shutdownDone := make(chan error, 1)
	go func() {
		shutdownDone <- server.Shutdown()
	}()

	select {
	case err := <-shutdownDone:
		if err != nil {
			log.Printf("[Auth-FastHTTP] Server shutdown error: %v", err)
		} else {
			log.Println("[Auth-FastHTTP] FastHTTP server stopped gracefully.")
		}
	case <-time.After(10 * time.Second):
		log.Println("[Auth-FastHTTP] Graceful shutdown timed out (10s), forcing termination...")
	}

	// Close database connection pool cleanly
	if err := authServer.Close(); err != nil {
		log.Printf("[Auth-FastHTTP] Warning: error closing database connection pool: %v", err)
	} else {
		log.Println("[Auth-FastHTTP] Database connection pool closed cleanly.")
	}

	redis.CloseGracefully()

	log.Println("[Auth-FastHTTP] Server exited cleanly.")
}
