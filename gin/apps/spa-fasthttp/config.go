package main

import (
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// AppVersion defines the semantic version of the SPA FastHTTP server.
const AppVersion = "1.0.0"

// CompressionMode defines compression strategy.
type CompressionMode string

const (
	CompressionAuto  CompressionMode = "auto"
	CompressionTrue  CompressionMode = "true"
	CompressionFalse CompressionMode = "false"
)

// Config holds runtime configuration.
type Config struct {
	Port            string
	StaticDir       string
	IndexFile       string
	CompressionMode CompressionMode
	GzipLevel       int
	CacheMaxAge     int
}

// LoadConfig loads environment variables with intelligent fallbacks.
func LoadConfig() *Config {
	port := os.Getenv("PORT")
	if port == "" {
		port = "80"
	}

	staticDir := os.Getenv("STATIC_DIR")
	if staticDir == "" {
		staticDir = os.Getenv("WEB_ROOT")
	}

	if staticDir == "" {
		candidates := []string{
			"./dist",
			"/app/dist",
			"/usr/share/nginx/html",
			"../../vue/dist",
			"../vue/dist",
			"./vue/dist",
		}
		for _, cand := range candidates {
			if fi, err := os.Stat(cand); err == nil && fi.IsDir() {
				staticDir = cand
				break
			}
		}
		if staticDir == "" {
			staticDir = "./dist"
		}
	}

	absDir, err := filepath.Abs(staticDir)
	if err == nil {
		staticDir = absDir
	}

	indexFile := os.Getenv("INDEX_FILE")
	if indexFile == "" {
		indexFile = "index.html"
	}

	rawCompressed := strings.ToLower(strings.TrimSpace(os.Getenv("COMPRESSED")))
	var mode CompressionMode
	switch rawCompressed {
	case "false", "0", "off", "no":
		mode = CompressionFalse
	case "true", "1", "on", "yes":
		mode = CompressionTrue
	default:
		mode = CompressionAuto
	}

	gzipLevel := 6
	if lvlStr := os.Getenv("GZIP_LEVEL"); lvlStr != "" {
		if lvl, err := strconv.Atoi(lvlStr); err == nil && lvl >= 1 && lvl <= 9 {
			gzipLevel = lvl
		}
	}

	cacheMaxAge := 31536000
	if ageStr := os.Getenv("CACHE_MAX_AGE"); ageStr != "" {
		if age, err := strconv.Atoi(ageStr); err == nil && age > 0 {
			cacheMaxAge = age
		}
	}

	log.Printf("[SPA-FastHTTP] Config: Port=%s, StaticDir=%s, CompressedMode=%s, GzipLevel=%d",
		port, staticDir, mode, gzipLevel)

	return &Config{
		Port:            port,
		StaticDir:       staticDir,
		IndexFile:       indexFile,
		CompressionMode: mode,
		GzipLevel:       gzipLevel,
		CacheMaxAge:     cacheMaxAge,
	}
}
