package main

import (
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// AppVersion represents the semantic version of this SPA Go static server.
const AppVersion = "1.0.0"

// CompressionMode defines the compression strategy.
type CompressionMode string

const (
	// CompressionAuto detects if file is already compressed via magic bytes (0x1f, 0x8b).
	// If already compressed, serves with Content-Encoding: gzip directly (zero-copy).
	// If uncompressed and client supports gzip, dynamically compresses using sync.Pool gzip.Writer.
	CompressionAuto CompressionMode = "auto"

	// CompressionTrue compresses all compressible uncompressed assets with gzip.
	CompressionTrue CompressionMode = "true"

	// CompressionFalse disables dynamic compression by Go.
	CompressionFalse CompressionMode = "false"
)

// Config holds the server runtime configuration.
type Config struct {
	Port            string
	StaticDir       string
	IndexFile       string
	CompressionMode CompressionMode
	GzipLevel       int
	CacheMaxAge     int
}

// LoadConfig initializes the configuration from environment variables with intelligent fallbacks.
func LoadConfig() *Config {
	port := os.Getenv("PORT")
	if port == "" {
		port = "80"
	}

	staticDir := os.Getenv("STATIC_DIR")
	if staticDir == "" {
		staticDir = os.Getenv("WEB_ROOT")
	}

	// Intelligent directory fallback detection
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

	// Abs path resolution for logging clarity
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
		// Default is auto
		mode = CompressionAuto
	}

	gzipLevel := 6 // standard balance between ratio and CPU
	if lvlStr := os.Getenv("GZIP_LEVEL"); lvlStr != "" {
		if lvl, err := strconv.Atoi(lvlStr); err == nil && lvl >= 1 && lvl <= 9 {
			gzipLevel = lvl
		}
	}

	cacheMaxAge := 31536000 // 1 year for immutable hashed assets
	if ageStr := os.Getenv("CACHE_MAX_AGE"); ageStr != "" {
		if age, err := strconv.Atoi(ageStr); err == nil && age > 0 {
			cacheMaxAge = age
		}
	}

	log.Printf("[SPA-Go] Config loaded: Port=%s, StaticDir=%s, CompressedMode=%s, GzipLevel=%d",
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
