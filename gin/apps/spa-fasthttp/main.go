package main

import (
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/valyala/fasthttp"
)

func main() {
	cfg := LoadConfig()

	spaServer := NewFastHTTPSPAServer(cfg)

	addr := fmt.Sprintf(":%s", cfg.Port)

	server := &fasthttp.Server{
		Handler:                       spaServer.HandleRequest,
		Name:                          "SPA-FastHTTP/" + AppVersion,
		ReadTimeout:                   5 * time.Second,
		WriteTimeout:                  10 * time.Second,
		IdleTimeout:                   60 * time.Second,
		MaxConnsPerIP:                 0,
		MaxRequestsPerConn:            0,
		TCPKeepalive:                  true,
		TCPKeepalivePeriod:            1 * time.Minute,
		DisableHeaderNamesNormalizing: true,
	}

	stopChan := make(chan os.Signal, 1)
	signal.Notify(stopChan, os.Interrupt, syscall.SIGTERM)

	go func() {
		log.Printf("[SPA-FastHTTP] Server v%s listening on %s (serving: %s, compressed: %s)",
			AppVersion, addr, cfg.StaticDir, cfg.CompressionMode)
		if err := server.ListenAndServe(addr); err != nil {
			log.Fatalf("[SPA-FastHTTP] Server fatal error: %v", err)
		}
	}()

	<-stopChan
	log.Println("[SPA-FastHTTP] Shutting down gracefully...")

	if err := server.Shutdown(); err != nil {
		log.Fatalf("[SPA-FastHTTP] Forced shutdown: %v", err)
	}

	log.Println("[SPA-FastHTTP] Server exited cleanly.")
}
