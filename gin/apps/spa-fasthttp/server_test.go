package main

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/valyala/fasthttp"
)

func setupTestDist(t *testing.T) string {
	t.Helper()
	tempDir := t.TempDir()

	// 1. Root index.html
	indexPath := filepath.Join(tempDir, "index.html")
	if err := os.WriteFile(indexPath, []byte("<!DOCTYPE html><html><body>FastHTTP App</body></html>"), 0644); err != nil {
		t.Fatalf("Failed to create index.html: %v", err)
	}

	// 2. Assets directory with hashed JS
	assetsDir := filepath.Join(tempDir, "assets")
	if err := os.MkdirAll(assetsDir, 0755); err != nil {
		t.Fatalf("Failed to create assets dir: %v", err)
	}
	jsPath := filepath.Join(assetsDir, "app.a1b2c3d4.js")
	if err := os.WriteFile(jsPath, []byte("console.log('fasthttp bundle');"), 0644); err != nil {
		t.Fatalf("Failed to create js bundle: %v", err)
	}

	// 3. Service Worker
	swPath := filepath.Join(tempDir, "sw.js")
	if err := os.WriteFile(swPath, []byte("self.addEventListener('install', () => {});"), 0644); err != nil {
		t.Fatalf("Failed to create sw.js: %v", err)
	}

	// 4. Web Manifest
	manifestPath := filepath.Join(tempDir, "manifest.webmanifest")
	if err := os.WriteFile(manifestPath, []byte(`{"name":"FastHTTP App"}`), 0644); err != nil {
		t.Fatalf("Failed to create manifest: %v", err)
	}

	// 5. Favicon
	favPath := filepath.Join(tempDir, "favicon.ico")
	if err := os.WriteFile(favPath, []byte("fake-ico-content"), 0644); err != nil {
		t.Fatalf("Failed to create favicon: %v", err)
	}

	// 6. Pre-compressed file without .gz extension (magic bytes 0x1f 0x8b)
	preGzPath := filepath.Join(tempDir, "precompressed.html")
	var gzBuf bytes.Buffer
	gw := gzip.NewWriter(&gzBuf)
	_, _ = gw.Write([]byte("<!DOCTYPE html><html><body>FastHTTP Already Gzipped Body</body></html>"))
	_ = gw.Close()
	if err := os.WriteFile(preGzPath, gzBuf.Bytes(), 0644); err != nil {
		t.Fatalf("Failed to write precompressed file: %v", err)
	}

	// 7. Companion .gz file: style.css and style.css.gz
	cssPath := filepath.Join(tempDir, "style.css")
	if err := os.WriteFile(cssPath, []byte("body { color: red; }"), 0644); err != nil {
		t.Fatalf("Failed to write style.css: %v", err)
	}
	var cssGzBuf bytes.Buffer
	cssGw := gzip.NewWriter(&cssGzBuf)
	_, _ = cssGw.Write([]byte("body { color: red; }"))
	_ = cssGw.Close()
	if err := os.WriteFile(cssPath+".gz", cssGzBuf.Bytes(), 0644); err != nil {
		t.Fatalf("Failed to write style.css.gz: %v", err)
	}

	return tempDir
}

func doRequest(srv *FastHTTPSPAServer, method, uri string, headers map[string]string) *fasthttp.RequestCtx {
	ctx := &fasthttp.RequestCtx{}
	ctx.Request.Header.SetMethod(method)
	ctx.Request.SetRequestURI(uri)
	for k, v := range headers {
		ctx.Request.Header.Set(k, v)
	}
	srv.HandleRequest(ctx)
	return ctx
}

func getBodyBytes(ctx *fasthttp.RequestCtx) []byte {
	if s := ctx.Response.BodyStream(); s != nil {
		b, _ := io.ReadAll(s)
		return b
	}
	return ctx.Response.Body()
}

func TestHealthCheck(t *testing.T) {
	dist := setupTestDist(t)
	cfg := &Config{
		StaticDir:       dist,
		IndexFile:       "index.html",
		CompressionMode: CompressionAuto,
		GzipLevel:       6,
		CacheMaxAge:     31536000,
	}
	srv := NewFastHTTPSPAServer(cfg)

	for _, endpoint := range []string{"/healthz", "/ping"} {
		ctx := doRequest(srv, "GET", endpoint, nil)
		if ctx.Response.StatusCode() != http.StatusOK {
			t.Errorf("Expected 200 for %s, got %d", endpoint, ctx.Response.StatusCode())
		}
		if !strings.Contains(string(getBodyBytes(ctx)), "OK") {
			t.Errorf("Expected OK in body for %s", endpoint)
		}
	}
}

func TestSPARoutingAndFallback(t *testing.T) {
	dist := setupTestDist(t)
	cfg := &Config{
		StaticDir:       dist,
		IndexFile:       "index.html",
		CompressionMode: CompressionAuto,
		GzipLevel:       6,
		CacheMaxAge:     31536000,
	}
	srv := NewFastHTTPSPAServer(cfg)

	// 1. Root / -> index.html
	ctx := doRequest(srv, "GET", "/", nil)
	if ctx.Response.StatusCode() != http.StatusOK {
		t.Errorf("Expected 200 for /, got %d", ctx.Response.StatusCode())
	}
	if string(ctx.Response.Header.Peek("Cache-Control")) != "no-cache, must-revalidate" {
		t.Errorf("Expected Cache-Control: no-cache, must-revalidate, got %s", string(ctx.Response.Header.Peek("Cache-Control")))
	}
	if !strings.Contains(string(getBodyBytes(ctx)), "FastHTTP App") {
		t.Errorf("Expected root body content")
	}

	// 2. SPA client route fallback (/quotations/new)
	ctx = doRequest(srv, "GET", "/quotations/new", nil)
	if ctx.Response.StatusCode() != http.StatusOK {
		t.Errorf("Expected 200 for /quotations/new, got %d", ctx.Response.StatusCode())
	}
	if !strings.Contains(string(getBodyBytes(ctx)), "FastHTTP App") {
		t.Errorf("Expected fallback body to contain FastHTTP App")
	}

	// 3. Missing static asset with extension (/assets/missing.js) -> 404
	ctx = doRequest(srv, "GET", "/assets/missing.js", nil)
	if ctx.Response.StatusCode() != http.StatusNotFound {
		t.Errorf("Expected 404 for missing asset, got %d", ctx.Response.StatusCode())
	}
}

func TestCacheHeaders(t *testing.T) {
	dist := setupTestDist(t)
	cfg := &Config{
		StaticDir:       dist,
		IndexFile:       "index.html",
		CompressionMode: CompressionAuto,
		GzipLevel:       6,
		CacheMaxAge:     31536000,
	}
	srv := NewFastHTTPSPAServer(cfg)

	tests := []struct {
		url          string
		expectedCode int
		expectedCC   string
	}{
		{
			url:          "/assets/app.a1b2c3d4.js",
			expectedCode: http.StatusOK,
			expectedCC:   "public, max-age=31536000, immutable",
		},
		{
			url:          "/sw.js",
			expectedCode: http.StatusOK,
			expectedCC:   "no-store, no-cache, must-revalidate, proxy-revalidate, max-age=0",
		},
		{
			url:          "/manifest.webmanifest",
			expectedCode: http.StatusOK,
			expectedCC:   "no-store, no-cache, must-revalidate, proxy-revalidate, max-age=0",
		},
		{
			url:          "/favicon.ico",
			expectedCode: http.StatusOK,
			expectedCC:   "public, max-age=86400",
		},
		{
			url:          "/index.html",
			expectedCode: http.StatusOK,
			expectedCC:   "no-cache, must-revalidate",
		},
	}

	for _, tt := range tests {
		ctx := doRequest(srv, "GET", tt.url, nil)
		if ctx.Response.StatusCode() != tt.expectedCode {
			t.Errorf("[%s] Expected code %d, got %d", tt.url, tt.expectedCode, ctx.Response.StatusCode())
		}
		if string(ctx.Response.Header.Peek("Cache-Control")) != tt.expectedCC {
			t.Errorf("[%s] Expected Cache-Control '%s', got '%s'", tt.url, tt.expectedCC, string(ctx.Response.Header.Peek("Cache-Control")))
		}
		if string(ctx.Response.Header.Peek("X-Content-Type-Options")) != "nosniff" {
			t.Errorf("[%s] Missing nosniff", tt.url)
		}
		if string(ctx.Response.Header.Peek("X-Frame-Options")) != "SAMEORIGIN" {
			t.Errorf("[%s] Missing SAMEORIGIN", tt.url)
		}
	}
}

func TestETagAndConditionalRequests(t *testing.T) {
	dist := setupTestDist(t)
	cfg := &Config{
		StaticDir:       dist,
		IndexFile:       "index.html",
		CompressionMode: CompressionFalse,
		GzipLevel:       6,
		CacheMaxAge:     31536000,
	}
	srv := NewFastHTTPSPAServer(cfg)

	// Step 1: Initial request
	ctx := doRequest(srv, "GET", "/assets/app.a1b2c3d4.js", nil)
	etag := string(ctx.Response.Header.Peek("ETag"))
	lastMod := string(ctx.Response.Header.Peek("Last-Modified"))
	if etag == "" {
		t.Fatal("Expected ETag, got empty")
	}

	// Step 2: Request with If-None-Match -> 304
	ctxMatch := doRequest(srv, "GET", "/assets/app.a1b2c3d4.js", map[string]string{
		"If-None-Match": etag,
	})
	if ctxMatch.Response.StatusCode() != http.StatusNotModified {
		t.Errorf("Expected 304 for matching ETag, got %d", ctxMatch.Response.StatusCode())
	}

	// Step 3: Request with If-Modified-Since -> 304
	ctxMod := doRequest(srv, "GET", "/assets/app.a1b2c3d4.js", map[string]string{
		"If-Modified-Since": lastMod,
	})
	if ctxMod.Response.StatusCode() != http.StatusNotModified {
		t.Errorf("Expected 304 for If-Modified-Since, got %d", ctxMod.Response.StatusCode())
	}
}

func TestCompressionModes(t *testing.T) {
	dist := setupTestDist(t)

	// Subtest 1: COMPRESSED = false
	t.Run("COMPRESSED=false", func(t *testing.T) {
		cfg := &Config{
			StaticDir:       dist,
			IndexFile:       "index.html",
			CompressionMode: CompressionFalse,
			GzipLevel:       6,
			CacheMaxAge:     31536000,
		}
		srv := NewFastHTTPSPAServer(cfg)

		ctx := doRequest(srv, "GET", "/assets/app.a1b2c3d4.js", map[string]string{
			"Accept-Encoding": "gzip, deflate",
		})
		if len(ctx.Response.Header.Peek("Content-Encoding")) > 0 {
			t.Errorf("Expected no Content-Encoding, got %s", string(ctx.Response.Header.Peek("Content-Encoding")))
		}
		if !strings.Contains(string(getBodyBytes(ctx)), "console.log('fasthttp bundle');") {
			t.Errorf("Expected plain text body, got %s", string(getBodyBytes(ctx)))
		}
	})

	// Subtest 2: COMPRESSED = true dynamic
	t.Run("COMPRESSED=true dynamic", func(t *testing.T) {
		cfg := &Config{
			StaticDir:       dist,
			IndexFile:       "index.html",
			CompressionMode: CompressionTrue,
			GzipLevel:       6,
			CacheMaxAge:     31536000,
		}
		srv := NewFastHTTPSPAServer(cfg)

		ctx := doRequest(srv, "GET", "/assets/app.a1b2c3d4.js", map[string]string{
			"Accept-Encoding": "gzip, deflate",
		})
		if string(ctx.Response.Header.Peek("Content-Encoding")) != "gzip" {
			t.Fatalf("Expected Content-Encoding: gzip, got %s", string(ctx.Response.Header.Peek("Content-Encoding")))
		}

		gr, err := gzip.NewReader(bytes.NewReader(getBodyBytes(ctx)))
		if err != nil {
			t.Fatalf("Failed to open gzip reader: %v", err)
		}
		decompressed, _ := io.ReadAll(gr)
		_ = gr.Close()
		if !strings.Contains(string(decompressed), "console.log('fasthttp bundle');") {
			t.Errorf("Unexpected decompressed: %s", string(decompressed))
		}
	})

	// Subtest 3: COMPRESSED = auto with precompressed magic bytes (0x1f 0x8b)
	t.Run("COMPRESSED=auto precompressed magic bytes", func(t *testing.T) {
		cfg := &Config{
			StaticDir:       dist,
			IndexFile:       "index.html",
			CompressionMode: CompressionAuto,
			GzipLevel:       6,
			CacheMaxAge:     31536000,
		}
		srv := NewFastHTTPSPAServer(cfg)

		// 3a. Client with Accept-Encoding: gzip -> zero copy with Content-Encoding: gzip
		ctx := doRequest(srv, "GET", "/precompressed.html", map[string]string{
			"Accept-Encoding": "gzip",
		})
		if string(ctx.Response.Header.Peek("Content-Encoding")) != "gzip" {
			t.Fatalf("Expected Content-Encoding: gzip, got %s", string(ctx.Response.Header.Peek("Content-Encoding")))
		}

		gr, err := gzip.NewReader(bytes.NewReader(getBodyBytes(ctx)))
		if err != nil {
			t.Fatalf("Failed to open gzip reader: %v", err)
		}
		decompressed, _ := io.ReadAll(gr)
		_ = gr.Close()
		if !strings.Contains(string(decompressed), "FastHTTP Already Gzipped Body") {
			t.Errorf("Unexpected precompressed content: %s", string(decompressed))
		}

		// 3b. Client WITHOUT Accept-Encoding: gzip -> decompressed on the fly
		ctxNoGz := doRequest(srv, "GET", "/precompressed.html", nil)
		if len(ctxNoGz.Response.Header.Peek("Content-Encoding")) > 0 {
			t.Errorf("Expected no Content-Encoding for client without gzip accept")
		}
		if !strings.Contains(string(getBodyBytes(ctxNoGz)), "FastHTTP Already Gzipped Body") {
			t.Errorf("Expected automatically decompressed content")
		}
	})

	// Subtest 4: COMPRESSED = auto companion .gz
	t.Run("COMPRESSED=auto companion .gz", func(t *testing.T) {
		cfg := &Config{
			StaticDir:       dist,
			IndexFile:       "index.html",
			CompressionMode: CompressionAuto,
			GzipLevel:       6,
			CacheMaxAge:     31536000,
		}
		srv := NewFastHTTPSPAServer(cfg)

		ctx := doRequest(srv, "GET", "/style.css", map[string]string{
			"Accept-Encoding": "gzip",
		})
		if string(ctx.Response.Header.Peek("Content-Encoding")) != "gzip" {
			t.Fatalf("Expected Content-Encoding: gzip for companion file")
		}
		if !strings.HasPrefix(string(ctx.Response.Header.Peek("Content-Type")), "text/css") {
			t.Errorf("Expected text/css Content-Type")
		}

		gr, err := gzip.NewReader(bytes.NewReader(getBodyBytes(ctx)))
		if err != nil {
			t.Fatalf("Failed to open gzip reader: %v", err)
		}
		decompressed, _ := io.ReadAll(gr)
		_ = gr.Close()
		if !strings.Contains(string(decompressed), "body { color: red; }") {
			t.Errorf("Unexpected companion content: %s", string(decompressed))
		}
	})

	// Subtest 5: HEAD request handling
	t.Run("HEAD request handling", func(t *testing.T) {
		cfg := &Config{
			StaticDir:       dist,
			IndexFile:       "index.html",
			CompressionMode: CompressionAuto,
			GzipLevel:       6,
			CacheMaxAge:     31536000,
		}
		srv := NewFastHTTPSPAServer(cfg)

		ctx := doRequest(srv, "HEAD", "/index.html", nil)
		if ctx.Response.StatusCode() != http.StatusOK {
			t.Errorf("Expected 200 for HEAD, got %d", ctx.Response.StatusCode())
		}
	})

	// Subtest 6: Method not allowed (POST)
	t.Run("Method Not Allowed", func(t *testing.T) {
		cfg := &Config{
			StaticDir:       dist,
			IndexFile:       "index.html",
			CompressionMode: CompressionAuto,
			GzipLevel:       6,
			CacheMaxAge:     31536000,
		}
		srv := NewFastHTTPSPAServer(cfg)

		ctx := doRequest(srv, "POST", "/index.html", nil)
		if ctx.Response.StatusCode() != http.StatusMethodNotAllowed {
			t.Errorf("Expected 405 for POST, got %d", ctx.Response.StatusCode())
		}
	})

	// Subtest 7: Subdirectory with index.html
	t.Run("Subdirectory index.html", func(t *testing.T) {
		subDir := filepath.Join(dist, "docs")
		_ = os.MkdirAll(subDir, 0755)
		_ = os.WriteFile(filepath.Join(subDir, "index.html"), []byte("FastHTTP Docs"), 0644)

		cfg := &Config{
			StaticDir:       dist,
			IndexFile:       "index.html",
			CompressionMode: CompressionAuto,
			GzipLevel:       6,
			CacheMaxAge:     31536000,
		}
		srv := NewFastHTTPSPAServer(cfg)

		ctx := doRequest(srv, "GET", "/docs", nil)
		if ctx.Response.StatusCode() != http.StatusOK {
			t.Errorf("Expected 200 for /docs, got %d", ctx.Response.StatusCode())
		}
		if !strings.Contains(string(getBodyBytes(ctx)), "FastHTTP Docs") {
			t.Errorf("Expected 'FastHTTP Docs', got %s", string(getBodyBytes(ctx)))
		}
	})

	// Subtest 8: LoadConfig defaults
	t.Run("LoadConfig defaults", func(t *testing.T) {
		cfg := LoadConfig()
		if cfg == nil || cfg.Port == "" || cfg.CompressionMode == "" {
			t.Error("Expected valid config from LoadConfig")
		}
	})
}

func TestSecurityPathTraversal(t *testing.T) {
	dist := setupTestDist(t)

	// Create an external secret file outside of dist directory
	parentDir := filepath.Dir(dist)
	secretFile := filepath.Join(parentDir, "outside_secret.txt")
	secretContent := "CLASSIFIED_HOST_SECRET_98765"
	if err := os.WriteFile(secretFile, []byte(secretContent), 0644); err != nil {
		t.Fatalf("Failed to create outside secret file: %v", err)
	}
	defer os.Remove(secretFile)

	cfg := &Config{
		StaticDir:       dist,
		IndexFile:       "index.html",
		CompressionMode: CompressionAuto,
		GzipLevel:       6,
		CacheMaxAge:     3600,
	}
	srv := NewFastHTTPSPAServer(cfg)

	traversalVectors := []string{
		"/../outside_secret.txt",
		"/../../outside_secret.txt",
		"/../../../outside_secret.txt",
		"/..%2foutside_secret.txt",
		"/%2e%2e/%2e%2e/outside_secret.txt",
		"/..\\outside_secret.txt",
		"/..\\..\\outside_secret.txt",
		"\\..\\..\\outside_secret.txt",
		"/assets/../../outside_secret.txt",
		"/assets/%2e%2e/%2e%2e/outside_secret.txt",
		"/....//....//outside_secret.txt",
	}

	for _, vector := range traversalVectors {
		t.Run("Vector_"+vector, func(t *testing.T) {
			ctx := doRequest(srv, "GET", vector, nil)
			body := string(getBodyBytes(ctx))
			if strings.Contains(body, secretContent) {
				t.Fatalf("CRITICAL SECURITY FAILURE: Directory traversal leaked outside file for URI: %s", vector)
			}
			// Status should be 400 Bad Request or 404 Not Found (or SPA index if not asset extension), but NEVER 200 with secret content
			if ctx.Response.StatusCode() != http.StatusBadRequest &&
				ctx.Response.StatusCode() != http.StatusNotFound &&
				ctx.Response.StatusCode() != http.StatusOK {
				t.Errorf("Unexpected status code %d for vector %s", ctx.Response.StatusCode(), vector)
			}
		})
	}

	t.Run("NullByteRejection", func(t *testing.T) {
		ctx := doRequest(srv, "GET", "/assets/app.a1b2c3d4.js\x00.evil", nil)
		if ctx.Response.StatusCode() != http.StatusBadRequest {
			t.Errorf("Expected 400 for null byte in raw path, got %d", ctx.Response.StatusCode())
		}
	})

	t.Run("DirectBoundaryValidation", func(t *testing.T) {
		if !srv.isPathWithinDir(dist) {
			t.Error("Base directory itself should be valid")
		}
		if !srv.isPathWithinDir(filepath.Join(dist, "index.html")) {
			t.Error("File inside base directory should be valid")
		}
		if srv.isPathWithinDir(filepath.Join(parentDir, "outside_secret.txt")) {
			t.Error("Path outside base directory MUST be rejected")
		}
		if srv.isPathWithinDir("/etc/passwd") {
			t.Error("/etc/passwd MUST be rejected")
		}
	})

	t.Run("IndexFileConfigSanitization", func(t *testing.T) {
		badCfg := &Config{
			StaticDir: dist,
			IndexFile: "../../etc/passwd",
		}
		badSrv := NewFastHTTPSPAServer(badCfg)
		if badSrv.getIndexFile() != "passwd" {
			t.Errorf("Expected IndexFile to be base name only, got: %s", badSrv.getIndexFile())
		}
	})
}

