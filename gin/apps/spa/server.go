package main

import (
	"compress/gzip"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

var (
	// swRegex matches PWA service workers and manifests that must never be cached.
	swRegex = regexp.MustCompile(`(?i)(^|/)(sw\.js|registers[wW]\.js|manifest\.webmanifest|manifest\.json|workbox-[^/]+\.js)$`)

	// hashRegex matches immutable static assets with hashes in filename or assets directory.
	hashRegex = regexp.MustCompile(`(?i)(^/assets/|\.[a-f0-9]{8,}\.)`)
)

// Preloaded fast MIME lookup table for modern web standards.
var standardMimeTypes = map[string]string{
	".html":        "text/html; charset=utf-8",
	".htm":         "text/html; charset=utf-8",
	".js":          "application/javascript; charset=utf-8",
	".mjs":         "application/javascript; charset=utf-8",
	".css":         "text/css; charset=utf-8",
	".json":        "application/json; charset=utf-8",
	".webmanifest": "application/manifest+json; charset=utf-8",
	".svg":         "image/svg+xml",
	".png":         "image/png",
	".jpg":         "image/jpeg",
	".jpeg":        "image/jpeg",
	".webp":        "image/webp",
	".avif":        "image/avif",
	".gif":         "image/gif",
	".ico":         "image/x-icon",
	".woff":        "font/woff",
	".woff2":       "font/woff2",
	".ttf":         "font/ttf",
	".otf":         "font/otf",
	".eot":         "application/vnd.ms-fontobject",
	".wasm":        "application/wasm",
	".map":         "application/json; charset=utf-8",
	".xml":         "application/xml; charset=utf-8",
	".txt":         "text/plain; charset=utf-8",
	".pdf":         "application/pdf",
}

// SPAServer implements the ultra-low latency, zero-copy static asset and SPA router.
type SPAServer struct {
	cfg            *Config
	cleanStaticDir string
	cleanIndexFile string
	gzipWriterPool sync.Pool
	gzipReaderPool sync.Pool
}

// NewSPAServer initializes a new SPAServer with pre-warmed object pools for zero GC overhead.
func NewSPAServer(cfg *Config) *SPAServer {
	cleanDir, err := filepath.Abs(cfg.StaticDir)
	if err != nil {
		cleanDir = filepath.Clean(cfg.StaticDir)
	}

	indexFile := filepath.Base(cfg.IndexFile)
	if indexFile == "" || indexFile == "." || indexFile == "/" {
		indexFile = "index.html"
	}

	s := &SPAServer{
		cfg:            cfg,
		cleanStaticDir: cleanDir,
		cleanIndexFile: indexFile,
	}

	// sync.Pool for on-the-fly gzip writers to minimize GC pressure
	s.gzipWriterPool = sync.Pool{
		New: func() any {
			gw, err := gzip.NewWriterLevel(io.Discard, cfg.GzipLevel)
			if err != nil {
				gw = gzip.NewWriter(io.Discard)
			}
			return gw
		},
	}

	// sync.Pool for gzip readers (used if file is precompressed but client does not support gzip)
	s.gzipReaderPool = sync.Pool{
		New: func() any {
			return new(gzip.Reader)
		},
	}

	return s
}

// getStaticDir returns the canonical absolute/cleaned static directory.
func (s *SPAServer) getStaticDir() string {
	if s.cleanStaticDir != "" {
		return s.cleanStaticDir
	}
	if s.cfg != nil && s.cfg.StaticDir != "" {
		if abs, err := filepath.Abs(s.cfg.StaticDir); err == nil {
			return abs
		}
		return filepath.Clean(s.cfg.StaticDir)
	}
	return "."
}

// getIndexFile returns the safe base filename of the index file.
func (s *SPAServer) getIndexFile() string {
	if s.cleanIndexFile != "" {
		return s.cleanIndexFile
	}
	if s.cfg != nil && s.cfg.IndexFile != "" {
		idx := filepath.Base(s.cfg.IndexFile)
		if idx != "" && idx != "." && idx != "/" {
			return idx
		}
	}
	return "index.html"
}

// isPathWithinDir validates that candidatePath resides strictly within baseDir.
// It guards against directory traversal (CWE-22) on both POSIX and Windows filesystems.
func (s *SPAServer) isPathWithinDir(candidatePath string) bool {
	baseDir := s.getStaticDir()
	cleanCandidate := filepath.Clean(candidatePath)
	rel, err := filepath.Rel(baseDir, cleanCandidate)
	if err != nil {
		return false
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	return true
}

// ServeHTTP handles every incoming HTTP request.
func (s *SPAServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Reject null bytes immediately
	if strings.ContainsRune(r.URL.Path, 0) || strings.Contains(r.URL.Path, "%00") || strings.Contains(r.RequestURI, "%00") {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}

	// 1. Healthcheck / Ping endpoints
	cleanPath := path.Clean("/" + r.URL.Path)
	if cleanPath == "/healthz" || cleanPath == "/ping" {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store, max-age=0")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("OK\n"))
		return
	}

	// Only allow GET and HEAD requests for static asset server
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}

	// 2. Resolve target file path securely (prevent path traversal)
	unescapedPath, err := url.PathUnescape(cleanPath)
	if err != nil {
		unescapedPath = cleanPath
	}
	if strings.ContainsRune(unescapedPath, 0) {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}

	// Normalize Windows backslashes in URL paths
	unescapedPath = strings.ReplaceAll(unescapedPath, "\\", "/")
	relPath := strings.TrimPrefix(path.Clean("/"+unescapedPath), "/")

	// Reject explicit traversal attempts in relative path
	if relPath == ".." || strings.HasPrefix(relPath, "../") {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}

	baseDir := s.getStaticDir()
	cleanRel := filepath.Clean(filepath.FromSlash(relPath))
	if cleanRel == ".." || strings.HasPrefix(cleanRel, ".."+string(filepath.Separator)) || filepath.IsAbs(cleanRel) {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}

	targetPath := filepath.Clean(filepath.Join(baseDir, cleanRel))

	// Strict boundary check: ensure targetPath is within static directory
	if !s.isPathWithinDir(targetPath) {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}

	fi, err := os.Stat(targetPath)
	isDir := err == nil && fi.IsDir()

	// If target is directory, look for index.html inside
	if isDir {
		idxPath := filepath.Clean(filepath.Join(targetPath, s.getIndexFile()))
		// Re-verify idxPath strictly against baseDir
		if s.isPathWithinDir(idxPath) {
			if idxFi, idxErr := os.Stat(idxPath); idxErr == nil && !idxFi.IsDir() {
				s.serveFile(w, r, idxPath, idxFi, cleanPath, true)
				return
			}
		}
	}

	// If file exists and is regular file, serve it directly
	if err == nil && !isDir {
		isIndex := filepath.Base(targetPath) == s.getIndexFile()
		s.serveFile(w, r, targetPath, fi, cleanPath, isIndex)
		return
	}

	// File does NOT exist: SPA Routing fallback logic
	// If path contains file extension (e.g. /assets/app.js, /favicon.ico), do NOT fallback to index.html -> return 404
	ext := path.Ext(cleanPath)
	if ext != "" && ext != ".html" && ext != ".htm" {
		http.NotFound(w, r)
		return
	}

	// Otherwise, route is a SPA client-side route -> Fallback to root index.html
	rootIndexPath := filepath.Clean(filepath.Join(baseDir, s.getIndexFile()))
	if s.isPathWithinDir(rootIndexPath) {
		if rootFi, rootErr := os.Stat(rootIndexPath); rootErr == nil && !rootFi.IsDir() {
			s.serveFile(w, r, rootIndexPath, rootFi, "/", true)
			return
		}
	}

	// Neither file nor root index.html found
	http.NotFound(w, r)
}

// serveFile performs zero-copy serving, compression detection, caching headers, and ETag handling.
func (s *SPAServer) serveFile(w http.ResponseWriter, r *http.Request, filePath string, fi os.FileInfo, reqPath string, isIndex bool) {
	baseDir := s.getStaticDir()
	cleanFilePath := filepath.Clean(filePath)

	// Ensure cleanFilePath is strictly relative to and enclosed in baseDir
	rel, relErr := filepath.Rel(baseDir, cleanFilePath)
	if relErr != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}

	// Reconstruct canonical cleanFilePath directly from baseDir + verified relative path
	// This breaks taint propagation from uncontrolled user input in static analyzers / CodeQL
	cleanFilePath = filepath.Join(baseDir, rel)
	if !s.isPathWithinDir(cleanFilePath) {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}

	// Apply standard security headers
	header := w.Header()
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("X-Frame-Options", "SAMEORIGIN")
	header.Set("Referrer-Policy", "strict-origin-when-cross-origin")
	header.Set("X-Server-Version", AppVersion)

	// Determine Content-Type based on extension
	mimeType := s.detectContentType(cleanFilePath)
	header.Set("Content-Type", mimeType)

	// Determine Cache-Control header
	cacheControl := s.determineCacheControl(reqPath, isIndex)
	header.Set("Cache-Control", cacheControl)

	// ETag generation: W/"<hex(nano)>-<hex(size)>"
	etag := fmt.Sprintf(`W/"%x-%x"`, fi.ModTime().UnixNano(), fi.Size())
	header.Set("ETag", etag)
	header.Set("Last-Modified", fi.ModTime().UTC().Format(http.TimeFormat))

	// Conditional Request Check (ETag & If-Modified-Since) -> 304 Not Modified
	if match := r.Header.Get("If-None-Match"); match != "" {
		if match == etag || match == "*" {
			w.WriteHeader(http.StatusNotModified)
			return
		}
	} else if ifModSince := r.Header.Get("If-Modified-Since"); ifModSince != "" {
		if t, err := time.Parse(http.TimeFormat, ifModSince); err == nil {
			if !fi.ModTime().Truncate(time.Second).After(t) {
				w.WriteHeader(http.StatusNotModified)
				return
			}
		}
	}

	// Open underlying file descriptor
	f, err := os.Open(cleanFilePath)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()

	// Check magic bytes to detect if physical file is already gzip-compressed
	fileIsGzip := s.isGzipCompressed(f)

	// Check if companion .gz exists (e.g. index.html.gz)
	companionGzPath := cleanFilePath + ".gz"
	var companionGzFile *os.File
	var companionGzFi os.FileInfo
	if !fileIsGzip && s.isPathWithinDir(companionGzPath) {
		if gzFi, gzErr := os.Stat(companionGzPath); gzErr == nil && !gzFi.IsDir() {
			if gzF, openErr := os.Open(companionGzPath); openErr == nil {
				companionGzFile = gzF
				companionGzFi = gzFi
				defer companionGzFile.Close()
			}
		}
	}

	clientAcceptsGzip := strings.Contains(r.Header.Get("Accept-Encoding"), "gzip")

	// -------------------------------------------------------------
	// SCENARIO 1: File is already gzip-compressed on disk (magic 0x1f 0x8b)
	// -------------------------------------------------------------
	if fileIsGzip {
		if clientAcceptsGzip {
			// Client supports gzip: serve directly with ZERO COPY (sendfile syscall)
			header.Set("Content-Encoding", "gzip")
			header.Set("Vary", "Accept-Encoding")
			http.ServeContent(w, r, fi.Name(), fi.ModTime(), f)
			return
		}

		// Client DOES NOT support gzip: decompress on the fly
		header.Set("Vary", "Accept-Encoding")
		s.serveDecompressed(w, f)
		return
	}

	// -------------------------------------------------------------
	// SCENARIO 2: Companion .gz file exists and client supports gzip
	// -------------------------------------------------------------
	if companionGzFile != nil && clientAcceptsGzip && (s.cfg.CompressionMode == CompressionAuto || s.cfg.CompressionMode == CompressionTrue) {
		header.Set("Content-Encoding", "gzip")
		header.Set("Vary", "Accept-Encoding")
		http.ServeContent(w, r, fi.Name(), companionGzFi.ModTime(), companionGzFile)
		return
	}

	// -------------------------------------------------------------
	// SCENARIO 3: Dynamic Compression Handling
	// -------------------------------------------------------------
	shouldCompress := clientAcceptsGzip &&
		s.isCompressible(mimeType) &&
		(s.cfg.CompressionMode == CompressionTrue || s.cfg.CompressionMode == CompressionAuto)

	if shouldCompress {
		header.Set("Content-Encoding", "gzip")
		header.Set("Vary", "Accept-Encoding")
		s.serveDynamicGzip(w, r, f)
		return
	}

	// -------------------------------------------------------------
	// SCENARIO 4: Plain Zero-Copy File Serving
	// -------------------------------------------------------------
	if s.cfg.CompressionMode != CompressionFalse {
		header.Set("Vary", "Accept-Encoding")
	}
	// http.ServeContent with *os.File invokes io.Copy -> kernel sendfile(2) zero copy!
	http.ServeContent(w, r, fi.Name(), fi.ModTime(), f)
}

// isGzipCompressed checks the first 2 bytes of the file for gzip magic header (0x1f, 0x8b).
func (s *SPAServer) isGzipCompressed(f *os.File) bool {
	var buf [2]byte
	n, err := f.ReadAt(buf[:], 0)
	return err == nil && n == 2 && buf[0] == 0x1f && buf[1] == 0x8b
}

// serveDynamicGzip streams dynamically compressed content using pooled gzip.Writer.
func (s *SPAServer) serveDynamicGzip(w http.ResponseWriter, r *http.Request, f *os.File) {
	gw := s.gzipWriterPool.Get().(*gzip.Writer)
	gw.Reset(w)
	defer func() {
		_ = gw.Close()
		gw.Reset(io.Discard)
		s.gzipWriterPool.Put(gw)
	}()

	if r.Method == http.MethodHead {
		return
	}

	// Stream from file through gzip writer directly to TCP socket
	_, _ = io.Copy(gw, f)
}

// serveDecompressed decompresses a pre-compressed file on the fly for clients without gzip support.
func (s *SPAServer) serveDecompressed(w http.ResponseWriter, f *os.File) {
	gr := s.gzipReaderPool.Get().(*gzip.Reader)
	err := gr.Reset(f)
	if err != nil {
		// If reset fails, open new reader
		newGr, nErr := gzip.NewReader(f)
		if nErr != nil {
			http.Error(w, "Failed to decompress resource", http.StatusInternalServerError)
			return
		}
		gr = newGr
	}
	defer func() {
		_ = gr.Close()
		s.gzipReaderPool.Put(gr)
	}()

	_, _ = io.Copy(w, gr)
}

// detectContentType resolves the MIME content type from filename or file extension.
func (s *SPAServer) detectContentType(filePath string) string {
	ext := strings.ToLower(filepath.Ext(filePath))
	if ct, ok := standardMimeTypes[ext]; ok {
		return ct
	}

	// Fallback to Go's mime package
	if ct := mime.TypeByExtension(ext); ct != "" {
		return ct
	}

	return "application/octet-stream"
}

// determineCacheControl generates optimal Cache-Control headers based on asset type.
func (s *SPAServer) determineCacheControl(reqPath string, isIndex bool) string {
	// 1. Service Worker & Manifests: never cache to ensure immediate updates
	if swRegex.MatchString(reqPath) {
		return "no-store, no-cache, must-revalidate, proxy-revalidate, max-age=0"
	}

	// 2. SPA index.html: always revalidate so users get updated script hashes
	if isIndex || reqPath == "/" || reqPath == "/index.html" {
		return "no-cache, must-revalidate"
	}

	// 3. Static Assets with hash (in /assets/ or hash in filename): cache aggressively (1 year immutable)
	if hashRegex.MatchString(reqPath) {
		return fmt.Sprintf("public, max-age=%d, immutable", s.cfg.CacheMaxAge)
	}

	// 4. Other general static assets (favicon.ico, robots.txt, unhashed images)
	return "public, max-age=86400"
}

// isCompressible determines if MIME type benefits from compression.
func (s *SPAServer) isCompressible(mimeType string) bool {
	ct := strings.ToLower(mimeType)
	return strings.HasPrefix(ct, "text/") ||
		strings.Contains(ct, "javascript") ||
		strings.Contains(ct, "json") ||
		strings.Contains(ct, "xml") ||
		strings.Contains(ct, "svg") ||
		strings.Contains(ct, "wasm") ||
		strings.Contains(ct, "application/manifest+json")
}
