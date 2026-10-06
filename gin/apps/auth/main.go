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

	"logistic_bgs/pkg/config"
	"logistic_bgs/pkg/database"
	"logistic_bgs/pkg/jwt"
	"logistic_bgs/pkg/redis"

	"github.com/gin-gonic/gin"
)

// AppVersion defines the release version of the auth microservice.
const AppVersion = "1.0.0"

// main initializes configuration, runtime GC limits, database connection,
// JWT services, Redis client, and runs the auth microservice with graceful shutdown.
func main() {
	cfg := config.LoadConfig()
	log.Printf("[Auth] Initializing Logistic BGS Auth Microservice v%s (env: %s)", AppVersion, cfg.AppEnv)

	// Tune Runtime GC & Memory Limit
	if gogcVal, err := strconv.Atoi(cfg.GOGC); err == nil && gogcVal > 0 {
		debug.SetGCPercent(gogcVal)
	}

	if cfg.AppEnv == "production" {
		gin.SetMode(gin.ReleaseMode)
	}

	// Initialize Database
	dbInstance, err := database.Connect(cfg)
	if err != nil {
		log.Fatalf("Failed to initialize database: %v", err)
	}

	// Initialize JWT Service
	jwtService, err := jwt.NewJWTService(cfg)
	if err != nil {
		log.Fatalf("Failed to initialize JWT service: %v", err)
	}

	// Initialize Redis Singleton
	rdb := redis.GetRedisClient(cfg)
	defer redis.CloseGracefully()

	// Setup dedicated Auth Router
	router := SetupRouter(cfg, dbInstance, jwtService, rdb)

	serverAddr := fmt.Sprintf(":%s", cfg.ServerPort)
	srv := &http.Server{
		Addr:              serverAddr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		log.Printf("[Auth Microservice] listening on %s (env: %s)", serverAddr, cfg.AppEnv)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("Listen error: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("Shutting down auth microservice...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Fatalf("Server forced to shutdown: %v", err)
	}

	log.Println("Auth microservice exited cleanly")
}
