package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"logistic_bgs/apps/worker/pool"
	"logistic_bgs/pkg/config"
	"logistic_bgs/pkg/database"
	"logistic_bgs/pkg/redis"
	"logistic_bgs/pkg/tasks"

	"github.com/hibiken/asynq"
	"github.com/hibiken/asynqmon"
)

const (
	WorkerAppName   = "Logistic BGS Cargo Tracking Worker"
	WorkerVersion   = "1.0.0"
	DefaultMonPort  = "8088"
)

func main() {
	cfg := config.LoadConfig()
	log.Printf("[INFO] [Worker] Initializing %s v%s (env: %s)", WorkerAppName, WorkerVersion, cfg.AppEnv)

	// 1. Connect to PostgreSQL database
	dbInstance, err := database.Connect(cfg)
	if err != nil {
		log.Fatalf("[FATAL] [Worker] Database connection failed: %v", err)
	}

	// 2. Connect to Redis singleton
	rdb := redis.GetRedisClient(cfg)
	if rdb == nil {
		log.Printf("[WARN] [Worker] Redis connection could not be established at startup")
	}
	defer redis.CloseGracefully()

	redisAddr := fmt.Sprintf("%s:%s", cfg.RedisHost, cfg.RedisPort)
	if redisAddr == ":" || redisAddr == "localhost:" {
		redisAddr = "localhost:6379"
	}

	redisConnOpt := asynq.RedisClientOpt{
		Addr:     redisAddr,
		Password: cfg.RedisPassword,
		DB:       cfg.RedisDB,
	}

	// 3. Initialize Channel-based Worker Pool (5 concurrent coroutines)
	workerPool := pool.NewWorkerPool(dbInstance)
	defer workerPool.Stop()

	// 4. Initialize Asynq Server
	srv := asynq.NewServer(
		redisConnOpt,
		asynq.Config{
			Concurrency: 10,
			Queues: map[string]int{
				tasks.QueueCargoTrack: 6,
				"default":             3,
			},
			LogLevel: asynq.InfoLevel,
			ErrorHandler: asynq.ErrorHandlerFunc(func(ctx context.Context, task *asynq.Task, err error) {
				log.Printf("[ERROR] [Asynq] Task execution error for [%s]: %v", task.Type(), err)
			}),
		},
	)

	// 5. Register Task Handler
	mux := asynq.NewServeMux()
	mux.HandleFunc(tasks.TypeCargoTrack, func(ctx context.Context, t *asynq.Task) error {
		var payload tasks.CargoTrackPayload
		if err := json.Unmarshal(t.Payload(), &payload); err != nil {
			log.Printf("[ERROR] [Worker] Failed to unmarshal cargo track payload: %v", err)
			return err
		}

		log.Printf("[INFO] [Worker] Processing task %s: AWB=%s (activity_id=%d, multi=%v, count=%d)",
			t.Type(), payload.AWB, payload.ActivityID, payload.IsMultiInstruction, len(payload.ActivityIDs))
		return workerPool.SubmitPayload(ctx, payload)
	})

	// 6. Start Asynqmon Web UI on port :8088
	monPort := os.Getenv("ASYNCQMON_PORT")
	if monPort == "" {
		monPort = DefaultMonPort
	}

	monHandler := asynqmon.New(asynqmon.Options{
		RootPath:     "/monitoring",
		RedisConnOpt: redisConnOpt,
	})

	httpMux := http.NewServeMux()
	httpMux.Handle(monHandler.RootPath()+"/", monHandler)
	httpMux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/monitoring", http.StatusFound)
	})
	httpMux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("OK"))
	})

	monSrv := &http.Server{
		Addr:              fmt.Sprintf(":%s", monPort),
		Handler:           httpMux,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		log.Printf("[INFO] [Asynqmon] Dashboard UI accessible at http://localhost:%s/monitoring", monPort)
		if err := monSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("[WARN] [Asynqmon] Web server error: %v", err)
		}
	}()

	// 7. Start Asynq Server in background goroutine
	go func() {
		log.Printf("[INFO] [Worker] Asynq worker server started listening on queues (cargo_track, default)")
		if err := srv.Run(mux); err != nil {
			log.Fatalf("[FATAL] [Worker] Asynq server run error: %v", err)
		}
	}()

	// 8. Graceful shutdown handler
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	sig := <-quit

	log.Printf("[INFO] [Worker] Received shutdown signal (%v). Gracefully stopping worker...", sig)

	// Stop Asynq Server
	srv.Shutdown()

	// Stop Asynqmon Web UI
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = monSrv.Shutdown(shutdownCtx)

	log.Printf("[INFO] [Worker] Worker shutdown complete")
}
