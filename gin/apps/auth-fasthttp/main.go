package main

import (
	"fmt"
	"log"
	"os"
	"os/signal"
	"runtime/debug"
	"strconv"
	"syscall"
	"time"

	"github.com/valyala/fasthttp"
	"logistic_bgs/pkg/database"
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

	authServer := NewAuthFastHTTPServer(cfg, dbInstance)

	// If DB connection failed at startup, retry in background until connected
	if dbInstance == nil && cfg.PkgConfig != nil && cfg.PkgConfig.DBHost != "" {
		go func() {
			for {
				time.Sleep(3 * time.Second)
				db, err := database.Connect(cfg.PkgConfig)
				if err == nil {
					authServer.SetDBInstance(db)
					log.Println("[Auth-FastHTTP] Background reconnect to database succeeded!")
					return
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
	signal.Notify(stopChan, os.Interrupt, syscall.SIGTERM)

	go func() {
		log.Printf("[Auth-FastHTTP] Server v%s listening on %s (env: %s, endpoint: /api/v1/auth/validate-token)",
			AppVersion, addr, cfg.AppEnv)
		if err := server.ListenAndServe(addr); err != nil {
			log.Fatalf("[Auth-FastHTTP] Server fatal error: %v", err)
		}
	}()

	<-stopChan
	log.Println("[Auth-FastHTTP] Graceful shutdown initiated...")

	if err := server.Shutdown(); err != nil {
		log.Fatalf("[Auth-FastHTTP] Forced shutdown: %v", err)
	}

	log.Println("[Auth-FastHTTP] Server exited cleanly.")
}
