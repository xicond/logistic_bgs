package main

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setupTestDist(t *testing.T) string {
	t.Helper()
	tempDir := t.TempDir()

	// 1. Root index.html (uncompressed)
	indexPath := filepath.Join(tempDir, "index.html")
	if err := os.WriteFile(indexPath, []byte("<!DOCTYPE html><html><body>Root App</body></html>"), 0644); err != nil {
		t.Fatalf("Failed to create index.html: %v", err)
	}

	// 2. Assets directory with hashed JS
	assetsDir := filepath.Join(tempDir, "assets")
	if err := os.MkdirAll(assetsDir, 0755); err != nil {
		t.Fatalf("Failed to create assets dir: %v", err)
	}
	jsPath := filepath.Join(assetsDir, "app.a1b2c3d4.js")
	if err := os.WriteFile(jsPath, []byte("console.log('spa app bundle');"), 0644); err != nil {
		t.Fatalf("Failed to create js bundle: %v", err)
	}

	// 3. Service Worker
	swPath := filepath.Join(tempDir, "sw.js")
	if err := os.WriteFile(swPath, []byte("self.addEventListener('install', () => {});"), 0644); err != nil {
		t.Fatalf("Failed to create sw.js: %v", err)
	}

	// 4. Web Manifest
	manifestPath := filepath.Join(tempDir, "manifest.webmanifest")
	if err := os.WriteFile(manifestPath, []byte(`{"name":"SPA App"}`), 0644); err != nil {
		t.Fatalf("Failed to create manifest: %v", err)
	}

	// 5. Favicon
	favPath := filepath.Join(tempDir, "favicon.ico")
	if err := os.WriteFile(favPath, []byte("fake-ico-content"), 0644); err != nil {
		t.Fatalf("Failed to create favicon: %v", err)
	}

	// 6. Pre-compressed file without .gz extension (user case: index_precompressed.html with gz magic bytes)
	preGzPath := filepath.Join(tempDir, "precompressed.html")
	var gzBuf bytes.Buffer
	gw := gzip.NewWriter(&gzBuf)
	_, _ = gw.Write([]byte("<!DOCTYPE html><html><body>Already Gzipped Direct Body</body></html>"))
	_ = gw.Close()
	if err := os.WriteFile(preGzPath, gzBuf.Bytes(), 0644); err != nil {
		t.Fatalf("Failed to write precompressed file: %v", err)
	}

	// 7. Companion .gz file: style.css and style.css.gz
	cssPath := filepath.Join(tempDir, "style.css")
	if err := os.WriteFile(cssPath, []byte("body { background: #000; }"), 0644); err != nil {
		t.Fatalf("Failed to write style.css: %v", err)
	}
	var cssGzBuf bytes.Buffer
	cssGw := gzip.NewWriter(&cssGzBuf)
	_, _ = cssGw.Write([]byte("body { background: #000; }"))
	_ = cssGw.Close()
	if err := os.WriteFile(cssPath+".gz", cssGzBuf.Bytes(), 0644); err != nil {
		t.Fatalf("Failed to write style.css.gz: %v", err)
	}

	return tempDir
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
	srv := NewSPAServer(cfg)

	for _, endpoint := range []string{"/healthz", "/ping"} {
		req := httptest.NewRequest(http.MethodGet, endpoint, nil)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("Expected 200 for %s, got %d", endpoint, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), "OK") {
			t.Errorf("Expected OK in body for %s, got %s", endpoint, rec.Body.String())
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
	srv := NewSPAServer(cfg)

	// 1. Root / should return index.html
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("Expected 200 for /, got %d", rec.Code)
	}
	if rec.Header().Get("Cache-Control") != "no-cache, must-revalidate" {
		t.Errorf("Expected Cache-Control: no-cache, must-revalidate, got %s", rec.Header().Get("Cache-Control"))
	}
	if !strings.Contains(rec.Body.String(), "Root App") {
		t.Errorf("Expected root body content, got %s", rec.Body.String())
	}

	// 2. SPA client-side route without extension (/quotations/detail/123) should fallback to index.html
	req = httptest.NewRequest(http.MethodGet, "/quotations/detail/123", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("Expected 200 fallback for /quotations/detail/123, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Root App") {
		t.Errorf("Expected fallback to serve index.html, got %s", rec.Body.String())
	}

	// 3. Missing static asset with extension (/assets/missing.js) should return 404 NOT FOUND (no fallback)
	req = httptest.NewRequest(http.MethodGet, "/assets/missing.js", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Errorf("Expected 404 for missing asset /assets/missing.js, got %d", rec.Code)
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
	srv := NewSPAServer(cfg)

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
		req := httptest.NewRequest(http.MethodGet, tt.url, nil)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)

		if rec.Code != tt.expectedCode {
			t.Errorf("[%s] Expected code %d, got %d", tt.url, tt.expectedCode, rec.Code)
		}
		if rec.Header().Get("Cache-Control") != tt.expectedCC {
			t.Errorf("[%s] Expected Cache-Control '%s', got '%s'", tt.url, tt.expectedCC, rec.Header().Get("Cache-Control"))
		}
		if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("[%s] Missing nosniff header", tt.url)
		}
		if rec.Header().Get("X-Frame-Options") != "SAMEORIGIN" {
			t.Errorf("[%s] Missing SAMEORIGIN header", tt.url)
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
	srv := NewSPAServer(cfg)

	// Step 1: Initial request to get ETag and Last-Modified
	req := httptest.NewRequest(http.MethodGet, "/assets/app.a1b2c3d4.js", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	etag := rec.Header().Get("ETag")
	lastMod := rec.Header().Get("Last-Modified")
	if etag == "" {
		t.Fatal("Expected ETag header, got empty")
	}

	// Step 2: Request with matching If-None-Match -> 304 Not Modified
	reqMatch := httptest.NewRequest(http.MethodGet, "/assets/app.a1b2c3d4.js", nil)
	reqMatch.Header.Set("If-None-Match", etag)
	recMatch := httptest.NewRecorder()
	srv.ServeHTTP(recMatch, reqMatch)

	if recMatch.Code != http.StatusNotModified {
		t.Errorf("Expected 304 Not Modified for matching ETag, got %d", recMatch.Code)
	}

	// Step 3: Request with matching If-Modified-Since -> 304 Not Modified
	reqMod := httptest.NewRequest(http.MethodGet, "/assets/app.a1b2c3d4.js", nil)
	reqMod.Header.Set("If-Modified-Since", lastMod)
	recMod := httptest.NewRecorder()
	srv.ServeHTTP(recMod, reqMod)

	if recMod.Code != http.StatusNotModified {
		t.Errorf("Expected 304 Not Modified for matching If-Modified-Since, got %d", recMod.Code)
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
		srv := NewSPAServer(cfg)

		req := httptest.NewRequest(http.MethodGet, "/assets/app.a1b2c3d4.js", nil)
		req.Header.Set("Accept-Encoding", "gzip, deflate")
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)

		if rec.Header().Get("Content-Encoding") != "" {
			t.Errorf("Expected NO Content-Encoding when COMPRESSED=false, got %s", rec.Header().Get("Content-Encoding"))
		}
		if !strings.Contains(rec.Body.String(), "console.log('spa app bundle');") {
			t.Errorf("Expected plain text body, got %s", rec.Body.String())
		}
	})

	// Subtest 2: COMPRESSED = true (dynamic compression)
	t.Run("COMPRESSED=true dynamic", func(t *testing.T) {
		cfg := &Config{
			StaticDir:       dist,
			IndexFile:       "index.html",
			CompressionMode: CompressionTrue,
			GzipLevel:       6,
			CacheMaxAge:     31536000,
		}
		srv := NewSPAServer(cfg)

		req := httptest.NewRequest(http.MethodGet, "/assets/app.a1b2c3d4.js", nil)
		req.Header.Set("Accept-Encoding", "gzip, deflate")
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)

		if rec.Header().Get("Content-Encoding") != "gzip" {
			t.Fatalf("Expected Content-Encoding: gzip, got %s", rec.Header().Get("Content-Encoding"))
		}

		// Verify decompressing content works and yields original payload
		gr, err := gzip.NewReader(rec.Body)
		if err != nil {
			t.Fatalf("Failed to open gzip reader on response body: %v", err)
		}
		decompressed, err := io.ReadAll(gr)
		_ = gr.Close()
		if err != nil {
			t.Fatalf("Failed to decompress body: %v", err)
		}
		if !strings.Contains(string(decompressed), "console.log('spa app bundle');") {
			t.Errorf("Unexpected decompressed body: %s", string(decompressed))
		}
	})

	// Subtest 3: COMPRESSED = auto with pre-compressed file (detect magic bytes 0x1f 0x8b)
	t.Run("COMPRESSED=auto precompressed magic bytes", func(t *testing.T) {
		cfg := &Config{
			StaticDir:       dist,
			IndexFile:       "index.html",
			CompressionMode: CompressionAuto,
			GzipLevel:       6,
			CacheMaxAge:     31536000,
		}
		srv := NewSPAServer(cfg)

		// 3a. Client with Accept-Encoding: gzip gets zero-copy gzip directly
		req := httptest.NewRequest(http.MethodGet, "/precompressed.html", nil)
		req.Header.Set("Accept-Encoding", "gzip")
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)

		if rec.Header().Get("Content-Encoding") != "gzip" {
			t.Fatalf("Expected Content-Encoding: gzip for detected precompressed file, got %s", rec.Header().Get("Content-Encoding"))
		}
		if !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") {
			t.Errorf("Expected text/html content-type for precompressed.html, got %s", rec.Header().Get("Content-Type"))
		}

		gr, err := gzip.NewReader(rec.Body)
		if err != nil {
			t.Fatalf("Failed to decompress precompressed file body: %v", err)
		}
		decompressed, _ := io.ReadAll(gr)
		_ = gr.Close()
		if !strings.Contains(string(decompressed), "Already Gzipped Direct Body") {
			t.Errorf("Unexpected decompressed content: %s", string(decompressed))
		}

		// 3b. Client WITHOUT Accept-Encoding: gzip gets on-the-fly decompressed payload
		reqNoGz := httptest.NewRequest(http.MethodGet, "/precompressed.html", nil)
		recNoGz := httptest.NewRecorder()
		srv.ServeHTTP(recNoGz, reqNoGz)

		if recNoGz.Header().Get("Content-Encoding") != "" {
			t.Errorf("Expected NO Content-Encoding for client without gzip accept, got %s", recNoGz.Header().Get("Content-Encoding"))
		}
		if !strings.Contains(recNoGz.Body.String(), "Already Gzipped Direct Body") {
			t.Errorf("Expected automatically decompressed content in body, got %s", recNoGz.Body.String())
		}
	})

	// Subtest 4: COMPRESSED = auto with companion .gz file
	t.Run("COMPRESSED=auto companion .gz", func(t *testing.T) {
		cfg := &Config{
			StaticDir:       dist,
			IndexFile:       "index.html",
			CompressionMode: CompressionAuto,
			GzipLevel:       6,
			CacheMaxAge:     31536000,
		}
		srv := NewSPAServer(cfg)

		req := httptest.NewRequest(http.MethodGet, "/style.css", nil)
		req.Header.Set("Accept-Encoding", "gzip")
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)

		if rec.Header().Get("Content-Encoding") != "gzip" {
			t.Fatalf("Expected Content-Encoding: gzip for companion file, got %s", rec.Header().Get("Content-Encoding"))
		}
		if !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/css") {
			t.Errorf("Expected text/css Content-Type, got %s", rec.Header().Get("Content-Type"))
		}

		gr, err := gzip.NewReader(rec.Body)
		if err != nil {
			t.Fatalf("Failed to decompress companion gzip: %v", err)
		}
		decompressed, _ := io.ReadAll(gr)
		_ = gr.Close()
		if !strings.Contains(string(decompressed), "background: #000") {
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
		srv := NewSPAServer(cfg)

		req := httptest.NewRequest(http.MethodHead, "/index.html", nil)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("Expected 200 for HEAD request, got %d", rec.Code)
		}
		if rec.Body.Len() > 0 {
			t.Errorf("Expected empty body for HEAD, got %d bytes", rec.Body.Len())
		}
	})

	// Subtest 6: Method not allowed (POST/PUT/DELETE)
	t.Run("Method Not Allowed", func(t *testing.T) {
		cfg := &Config{
			StaticDir:       dist,
			IndexFile:       "index.html",
			CompressionMode: CompressionAuto,
			GzipLevel:       6,
			CacheMaxAge:     31536000,
		}
		srv := NewSPAServer(cfg)

		req := httptest.NewRequest(http.MethodPost, "/index.html", nil)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)

		if rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("Expected 405 for POST, got %d", rec.Code)
		}
	})

	// Subtest 7: Subdirectory with index.html
	t.Run("Subdirectory index.html", func(t *testing.T) {
		subDir := filepath.Join(dist, "docs")
		_ = os.MkdirAll(subDir, 0755)
		_ = os.WriteFile(filepath.Join(subDir, "index.html"), []byte("Docs Index"), 0644)

		cfg := &Config{
			StaticDir:       dist,
			IndexFile:       "index.html",
			CompressionMode: CompressionAuto,
			GzipLevel:       6,
			CacheMaxAge:     31536000,
		}
		srv := NewSPAServer(cfg)

		req := httptest.NewRequest(http.MethodGet, "/docs", nil)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("Expected 200 for /docs, got %d", rec.Code)
		}
		if !strings.Contains(rec.Body.String(), "Docs Index") {
			t.Errorf("Expected 'Docs Index', got %s", rec.Body.String())
		}
	})

	// Subtest 8: LoadConfig fallback test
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
	secretContent := "CLASSIFIED_HOST_SECRET_12345"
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
	srv := NewSPAServer(cfg)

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
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.URL.Path = vector
			req.RequestURI = vector
			rec := httptest.NewRecorder()
			srv.ServeHTTP(rec, req)
			body := rec.Body.String()
			if strings.Contains(body, secretContent) {
				t.Fatalf("CRITICAL SECURITY FAILURE: Directory traversal leaked outside file for URI: %s", vector)
			}
			if rec.Code != http.StatusBadRequest &&
				rec.Code != http.StatusNotFound &&
				rec.Code != http.StatusOK {
				t.Errorf("Unexpected status code %d for vector %s", rec.Code, vector)
			}
		})
	}

	t.Run("NullByteRejection", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/assets/app.a1b2c3d4.js%00.evil", nil)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("Expected 400 for null byte in path, got %d", rec.Code)
		}

		reqRaw := httptest.NewRequest(http.MethodGet, "/", nil)
		reqRaw.URL.Path = "/assets/app.a1b2c3d4.js\x00.evil"
		recRaw := httptest.NewRecorder()
		srv.ServeHTTP(recRaw, reqRaw)
		if recRaw.Code != http.StatusBadRequest {
			t.Errorf("Expected 400 for raw null byte in path, got %d", recRaw.Code)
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
		badSrv := NewSPAServer(badCfg)
		if badSrv.getIndexFile() != "passwd" {
			t.Errorf("Expected IndexFile to be base name only, got: %s", badSrv.getIndexFile())
		}
	})
}

