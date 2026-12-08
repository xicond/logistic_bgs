package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata"
)

func main() {
	cfg := LoadConfig()

	spaServer := NewSPAServer(cfg)

	addr := fmt.Sprintf(":%s", cfg.Port)
	srv := &http.Server{
		Addr:              addr,
		Handler:           spaServer,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	// Channel for listening to OS shutdown signals
	stopChan := make(chan os.Signal, 1)
	signal.Notify(stopChan, os.Interrupt, syscall.SIGTERM)

	go func() {
		log.Printf("[SPA-Go] Server v%s listening on %s (serving: %s, compressed: %s)",
			AppVersion, addr, cfg.StaticDir, cfg.CompressionMode)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("[SPA-Go] Server fatal error: %v", err)
		}
	}()

	<-stopChan
	log.Println("[SPA-Go] Shutting down server gracefully...")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)

	if err := srv.Shutdown(ctx); err != nil {
		cancel()
		log.Printf("[SPA-Go] Server forced to shutdown: %v", err)
		os.Exit(1)
	}
	cancel()

	log.Println("[SPA-Go] Server exited cleanly.")
}
