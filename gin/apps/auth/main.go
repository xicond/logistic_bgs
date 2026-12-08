package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"runtime/debug"
	"strconv"
	"syscall"
	"time"

	authDatabase "logistic_bgs/apps/auth/database"
	"logistic_bgs/apps/auth/services"
	"logistic_bgs/pkg/config"
	"logistic_bgs/pkg/database"
	"logistic_bgs/pkg/jwt"
	v1 "logistic_bgs/pkg/proto/v1"
	"logistic_bgs/pkg/redis"

	"github.com/gin-gonic/gin"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

// AppVersion defines the release version of the auth microservice.
const AppVersion = "1.0.0"

// main initializes configuration, runtime GC limits, database connection,
// JWT services, Redis client, runs both gRPC server and HTTP REST (grpc-gateway + Gin)
// server with graceful shutdown.
func main() {
	cfg := config.LoadConfig()
	log.Printf("[INFO] [Auth] Initializing Logistic BGS Auth Microservice v%s (env: %s)", AppVersion, cfg.AppEnv)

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
		log.Fatalf("[FATAL] [Database] Failed to initialize database: %v", err)
	}

	// Run Auth domain migrations and seeds
	if err := authDatabase.AutoMigrate(context.Background(), dbInstance); err != nil {
		log.Fatalf("[FATAL] [Database] Failed to migrate auth models: %v", err)
	}

	// Initialize JWT Service
	jwtService, err := jwt.NewJWTService(cfg)
	if err != nil {
		log.Fatalf("[FATAL] [JWT] Failed to initialize JWT service: %v", err)
	}

	// Initialize Redis Singleton
	rdb := redis.GetRedisClient(cfg)

	// 1. Initialize and start gRPC Server (AuthService.Validate)
	authGRPCServer := services.NewAuthGRPCServer(dbInstance, jwtService, rdb)
	grpcPort := cfg.GRPCPort
	if grpcPort == "" {
		grpcPort = "50051"
	}
	grpcAddr := fmt.Sprintf(":%s", grpcPort)

	lis, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", grpcAddr)
	if err != nil {
		log.Printf("[FATAL] [Auth gRPC Server] Failed to listen on gRPC port %s: %v", grpcPort, err)
		redis.CloseGracefully()
		os.Exit(1)
	}

	grpcServer := grpc.NewServer()
	v1.RegisterAuthServiceServer(grpcServer, authGRPCServer)

	// Conditionally enable gRPC Server Reflection (disabled in production for security)
	if cfg.EnableGRPCReflection {
		reflection.Register(grpcServer)
		log.Printf("[INFO] [Auth gRPC Server] Reflection registered (enabled for env: %s)", cfg.AppEnv)
	} else {
		log.Printf("[INFO] [Auth gRPC Server] Reflection disabled (production security enforced, env: %s)", cfg.AppEnv)
	}

	go func() {
		log.Printf("[INFO] [Auth gRPC Server] listening on %s (env: %s)", grpcAddr, cfg.AppEnv)
		if err := grpcServer.Serve(lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			log.Fatalf("[FATAL] [Auth gRPC Server] gRPC server error: %v", err)
		}
	}()

	// 2. Initialize and start HTTP REST Server (grpc-gateway + Gin)
	restPort := cfg.RESTPort
	if restPort == "" {
		restPort = cfg.ServerPort
	}
	if restPort == "" {
		restPort = "8080"
	}

	router := SetupRouter(cfg, dbInstance, jwtService, rdb, authGRPCServer)
	httpAddr := fmt.Sprintf(":%s", restPort)
	srv := &http.Server{
		Addr:              httpAddr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		log.Printf("[INFO] [Auth REST/HTTP Server] listening on %s (env: %s)", httpAddr, cfg.AppEnv)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("[FATAL] [Auth REST/HTTP Server] HTTP listen error: %v", err)
		}
	}()

	// Graceful shutdown handling
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("[INFO] [Auth] Shutting down auth microservice...")

	// Gracefully stop gRPC server
	grpcServer.GracefulStop()
	log.Println("[INFO] [Auth gRPC Server] gRPC server stopped")

	// Gracefully stop HTTP server
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 6*time.Second)

	if err := srv.Shutdown(shutdownCtx); err != nil {
		cancel()
		redis.CloseGracefully()
		log.Printf("[FATAL] [Auth REST/HTTP Server] HTTP server forced to shutdown: %v", err)
		os.Exit(1)
	}
	cancel()
	redis.CloseGracefully()

	log.Println("[INFO] [Auth] Auth microservice exited cleanly")
}
