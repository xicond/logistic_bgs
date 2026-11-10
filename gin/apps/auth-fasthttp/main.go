package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"runtime/debug"
	"strconv"
	"sync/atomic"
	"syscall"
	"time"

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
	defer cancel()

	var dbInstance *database.DBInstance
	if cfg.PkgConfig != nil && cfg.PkgConfig.DBHost != "" {
		db, err := database.Connect(cfg.PkgConfig)
		if err != nil {
			log.Printf("[Auth-FastHTTP] Warning: DB connection unavailable at startup: %v. Will retry in background...", err)
		} else {
			dbInstance = db
			log.Println("[Auth-FastHTTP] Connected to database with RBAC permission cache enabled")
		}
	}

	// Initialize Redis Singleton for JWT and RBAC caching
	if cfg.PkgConfig != nil {
		_ = redis.GetRedisClient(cfg.PkgConfig)
		log.Println("[Auth-FastHTTP] Initialized Redis singleton for JWT and RBAC caching")
	}

	authServer := NewAuthFastHTTPServer(cfg, dbInstance)

	// If DB connection failed at startup, retry in background until connected or context cancelled
	if dbInstance == nil && cfg.PkgConfig != nil && cfg.PkgConfig.DBHost != "" {
		go func() {
			ticker := time.NewTicker(3 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					db, err := database.Connect(cfg.PkgConfig)
					if err == nil {
						authServer.SetDBInstance(db)
						log.Println("[Auth-FastHTTP] Background reconnect to database succeeded!")
						return
					}
				}
			}
		}()
	}
	addr := fmt.Sprintf(":%s", cfg.Port)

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

	stopChan := make(chan os.Signal, 1)
	signal.Notify(stopChan, os.Interrupt, syscall.SIGTERM, syscall.SIGINT)

	var isShuttingDown atomic.Bool

	go func() {
		log.Printf("[Auth-FastHTTP] Server v%s listening on %s (env: %s, endpoint: /api/v1/auth/validate-token)",
			AppVersion, addr, cfg.AppEnv)
		if err := server.ListenAndServe(addr); err != nil && !isShuttingDown.Load() && !errors.Is(err, net.ErrClosed) {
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
