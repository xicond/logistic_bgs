package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"runtime/debug"
	"strconv"
	"syscall"
	"time"

	serverDatabase "logistic_bgs/apps/server/database"
	"logistic_bgs/apps/server/services"
	"logistic_bgs/pkg/config"
	"logistic_bgs/pkg/database"
	"logistic_bgs/pkg/redis"
	"logistic_bgs/pkg/tasks"

	"github.com/gin-gonic/gin"
)

// AppVersion defines the release version of the server microservice.
const AppVersion = "1.0.0"

// main runs the server microservice and exits with the returned status code.
func main() {
	if code := run(); code != 0 {
		os.Exit(code)
	}
}

// run initializes configuration, runtime GC limits, database connection,
// singleton gRPC auth client, Redis client, and runs the HTTP server with graceful shutdown.
func run() int {
	cfg := config.LoadConfig()
	log.Printf("[INFO] [Server] Initializing Logistic BGS Server Microservice v%s (env: %s)", AppVersion, cfg.AppEnv)

	// Tune Runtime GC & Memory Limit
	if gogcVal, err := strconv.Atoi(cfg.GOGC); err == nil && gogcVal > 0 {
		debug.SetGCPercent(gogcVal)
	}

	if cfg.AppEnv == "production" {
		gin.SetMode(gin.ReleaseMode)
	}

	// Initialize Database Pool
	dbInstance, err := database.Connect(cfg)
	if err != nil {
		log.Fatalf("[FATAL] [Database] Failed to initialize database: %v", err)
	}

	// Run Server Database Migrations & Seeding
	if err := serverDatabase.AutoMigrate(context.Background(), dbInstance, cfg.DBDriver); err != nil {
		log.Printf("[WARN] [Server] Failed to migrate and seed server database: %v", err)
	}

	// Initialize Singleton Auth gRPC Client (connected to apps/auth v1.AuthService/Validate)
	authClient := services.GetAuthGRPCClient(cfg)
	defer services.CloseAuthGRPCClient()

	// Initialize Redis Singleton
	rdb := redis.GetRedisClient(cfg)
	defer redis.CloseGracefully()

	// Setup Gin Router with minimal allocations
	router := SetupRouter(cfg, dbInstance, authClient, rdb)

	serverAddr := fmt.Sprintf(":%s", cfg.ServerPort)
	srv := &http.Server{
		Addr:              serverAddr,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       120 * time.Second,
		WriteTimeout:      300 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	// Run server in goroutine
	go func() {
		log.Printf("[INFO] [Server] Server listening on %s (env: %s)", serverAddr, cfg.AppEnv)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("[FATAL] [Server] Listen error: %v", err)
		}
	}()

	// Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("[INFO] [Server] Shutting down server gracefully...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 6*time.Second)

	if err := srv.Shutdown(shutdownCtx); err != nil {
		cancel()
		log.Printf("[FATAL] [Server] Server forced to shutdown: %v", err)
		return 1
	}
	cancel()

	// Gracefully shutdown CargoTrackDebouncer
	if debouncer := tasks.GetCargoTrackDebouncer(); debouncer != nil {
		if err := debouncer.Close(); err != nil {
			log.Printf("[WARN] [Server] Error closing cargo track debouncer: %v", err)
		}
	}

	log.Println("[INFO] [Server] Server exited cleanly")
	return 0
}
