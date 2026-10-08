package main

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"mime"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/valyala/bytebufferpool"
	"github.com/valyala/fasthttp"
)

var (
	swRegex   = regexp.MustCompile(`(?i)(^|/)(sw\.js|registers[wW]\.js|manifest\.webmanifest|manifest\.json|workbox-[^/]+\.js)$`)
	hashRegex = regexp.MustCompile(`(?i)(^/assets/|\.[a-f0-9]{8,}\.)`)

	gzipAcceptBytes = []byte("gzip")
)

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

// FastHTTPSPAServer implements ultra-low latency, zero-copy static asset and SPA serving via fasthttp.
type FastHTTPSPAServer struct {
	cfg            *Config
	cleanStaticDir string
	cleanIndexFile string
	gzipWriterPool sync.Pool
	gzipReaderPool sync.Pool
}

// NewFastHTTPSPAServer constructs a new server instance with preheated pools.
func NewFastHTTPSPAServer(cfg *Config) *FastHTTPSPAServer {
	cleanDir, err := filepath.Abs(cfg.StaticDir)
	if err != nil {
		cleanDir = filepath.Clean(cfg.StaticDir)
	}

	indexFile := filepath.Base(cfg.IndexFile)
	if indexFile == "" || indexFile == "." || indexFile == "/" {
		indexFile = "index.html"
	}

	s := &FastHTTPSPAServer{
		cfg:            cfg,
		cleanStaticDir: cleanDir,
		cleanIndexFile: indexFile,
	}

	s.gzipWriterPool = sync.Pool{
		New: func() any {
			gw, err := gzip.NewWriterLevel(io.Discard, cfg.GzipLevel)
			if err != nil {
				gw = gzip.NewWriter(io.Discard)
			}
			return gw
		},
	}

	s.gzipReaderPool = sync.Pool{
		New: func() any {
			return new(gzip.Reader)
		},
	}

	return s
}

// getStaticDir returns the canonical absolute/cleaned static directory.
func (s *FastHTTPSPAServer) getStaticDir() string {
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
func (s *FastHTTPSPAServer) getIndexFile() string {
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
func (s *FastHTTPSPAServer) isPathWithinDir(candidatePath string) bool {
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

// HandleRequest processes incoming fasthttp requests.
func (s *FastHTTPSPAServer) HandleRequest(ctx *fasthttp.RequestCtx) {
	rawPath := string(ctx.Path())

	// Reject null bytes immediately
	if bytes.IndexByte(ctx.RequestURI(), 0) >= 0 || strings.ContainsRune(rawPath, 0) || strings.Contains(rawPath, "%00") {
		ctx.SetStatusCode(fasthttp.StatusBadRequest)
		ctx.SetBodyString("Bad Request")
		return
	}

	cleanPath := path.Clean("/" + rawPath)

	// 1. Healthcheck / Ping endpoints
	if cleanPath == "/healthz" || cleanPath == "/ping" {
		ctx.Response.Header.Set("Content-Type", "text/plain; charset=utf-8")
		ctx.Response.Header.Set("Cache-Control", "no-store, max-age=0")
		ctx.SetStatusCode(fasthttp.StatusOK)
		ctx.SetBodyString("OK\n")
		return
	}

	// Only allow GET and HEAD requests
	if !ctx.IsGet() && !ctx.IsHead() {
		ctx.Response.Header.Set("Allow", "GET, HEAD")
		ctx.SetStatusCode(fasthttp.StatusMethodNotAllowed)
		ctx.SetBodyString("Method Not Allowed")
		return
	}

	// 2. Resolve safe target file path
	unescapedPath, err := url.PathUnescape(cleanPath)
	if err != nil {
		unescapedPath = cleanPath
	}
	if strings.ContainsRune(unescapedPath, 0) {
		ctx.SetStatusCode(fasthttp.StatusBadRequest)
		ctx.SetBodyString("Bad Request")
		return
	}

	// Normalize Windows backslashes in URL paths
	unescapedPath = strings.ReplaceAll(unescapedPath, "\\", "/")
	relPath := strings.TrimPrefix(path.Clean("/"+unescapedPath), "/")

	baseDir := s.getStaticDir()
	targetPath := filepath.Clean(filepath.Join(baseDir, filepath.FromSlash(relPath)))

	// Strict boundary check: ensure targetPath is within static directory
	if !s.isPathWithinDir(targetPath) {
		ctx.SetStatusCode(fasthttp.StatusBadRequest)
		ctx.SetBodyString("Bad Request")
		return
	}

	fi, err := os.Stat(targetPath)
	isDir := err == nil && fi.IsDir()

	// If target is directory, look for index.html inside
	if isDir {
		idxPath := filepath.Clean(filepath.Join(targetPath, s.getIndexFile()))
		if s.isPathWithinDir(idxPath) {
			if idxFi, idxErr := os.Stat(idxPath); idxErr == nil && !idxFi.IsDir() {
				s.serveFile(ctx, idxPath, idxFi, cleanPath, true)
				return
			}
		}
	}

	// If file exists and is regular file, serve it directly
	if err == nil && !isDir {
		isIndex := filepath.Base(targetPath) == s.getIndexFile()
		s.serveFile(ctx, targetPath, fi, cleanPath, isIndex)
		return
	}

	// File does NOT exist: SPA Fallback logic
	// If path contains static asset extension (e.g. .js, .css, .png), do NOT fallback -> 404
	ext := path.Ext(cleanPath)
	if ext != "" && ext != ".html" && ext != ".htm" {
		ctx.SetStatusCode(fasthttp.StatusNotFound)
		ctx.SetBodyString("Not Found")
		return
	}

	// Client-side route -> Fallback to root index.html
	rootIndexPath := filepath.Clean(filepath.Join(baseDir, s.getIndexFile()))
	if s.isPathWithinDir(rootIndexPath) {
		if rootFi, rootErr := os.Stat(rootIndexPath); rootErr == nil && !rootFi.IsDir() {
			s.serveFile(ctx, rootIndexPath, rootFi, "/", true)
			return
		}
	}

	ctx.SetStatusCode(fasthttp.StatusNotFound)
	ctx.SetBodyString("Not Found")
}

// serveFile implements zero-copy streaming, caching headers, ETag validation, and magic byte detection.
func (s *FastHTTPSPAServer) serveFile(ctx *fasthttp.RequestCtx, filePath string, fi os.FileInfo, reqPath string, isIndex bool) {
	cleanFilePath := filepath.Clean(filePath)
	if !s.isPathWithinDir(cleanFilePath) {
		ctx.SetStatusCode(fasthttp.StatusBadRequest)
		ctx.SetBodyString("Bad Request")
		return
	}

	h := &ctx.Response.Header

	// Security Headers
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "SAMEORIGIN")
	h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
	h.Set("X-Server-Version", AppVersion)

	// Content-Type
	mimeType := s.detectContentType(cleanFilePath)
	h.Set("Content-Type", mimeType)

	// Cache-Control
	cacheControl := s.determineCacheControl(reqPath, isIndex)
	h.Set("Cache-Control", cacheControl)

	// ETag & Last-Modified
	etag := fmt.Sprintf(`W/"%x-%x"`, fi.ModTime().UnixNano(), fi.Size())
	h.Set("ETag", etag)
	h.SetLastModified(fi.ModTime())

	// Conditional Request Check (If-None-Match & If-Modified-Since) -> 304 Not Modified
	if match := ctx.Request.Header.Peek("If-None-Match"); len(match) > 0 {
		if string(match) == etag || string(match) == "*" {
			ctx.SetStatusCode(fasthttp.StatusNotModified)
			return
		}
	} else if ifModSince := ctx.Request.Header.Peek("If-Modified-Since"); len(ifModSince) > 0 {
		if t, err := time.Parse(time.RFC1123, string(ifModSince)); err == nil {
			if !fi.ModTime().Truncate(time.Second).After(t) {
				ctx.SetStatusCode(fasthttp.StatusNotModified)
				return
			}
		}
	}

	// Open file to check magic bytes
	f, err := os.Open(cleanFilePath)
	if err != nil {
		ctx.SetStatusCode(fasthttp.StatusNotFound)
		ctx.SetBodyString("Not Found")
		return
	}
	defer f.Close()

	fileIsGzip := s.isGzipCompressed(f)

	// Companion .gz check
	companionGzPath := cleanFilePath + ".gz"
	hasCompanionGz := false
	if !fileIsGzip && s.isPathWithinDir(companionGzPath) {
		if gzFi, gzErr := os.Stat(companionGzPath); gzErr == nil && !gzFi.IsDir() {
			hasCompanionGz = true
		}
	}

	clientAcceptsGzip := bytes.Contains(ctx.Request.Header.Peek("Accept-Encoding"), gzipAcceptBytes)

	// -------------------------------------------------------------
	// SCENARIO 1: File is already gzip compressed on disk (magic 0x1f 0x8b)
	// -------------------------------------------------------------
	if fileIsGzip {
		if clientAcceptsGzip {
			// Client supports gzip: serve directly with ZERO-COPY kernel sendfile
			h.Set("Content-Encoding", "gzip")
			h.Set("Vary", "Accept-Encoding")
			ctx.SendFile(cleanFilePath)
			return
		}

		// Client does not support gzip: decompress on the fly
		h.Set("Vary", "Accept-Encoding")
		s.serveDecompressed(ctx, f)
		return
	}

	// -------------------------------------------------------------
	// SCENARIO 2: Companion .gz file exists and client supports gzip
	// -------------------------------------------------------------
	if hasCompanionGz && clientAcceptsGzip && (s.cfg.CompressionMode == CompressionAuto || s.cfg.CompressionMode == CompressionTrue) {
		h.Set("Content-Encoding", "gzip")
		h.Set("Vary", "Accept-Encoding")
		ctx.SendFile(companionGzPath)
		return
	}

	// -------------------------------------------------------------
	// SCENARIO 3: Dynamic Compression
	// -------------------------------------------------------------
	shouldCompress := clientAcceptsGzip &&
		s.isCompressible(mimeType) &&
		(s.cfg.CompressionMode == CompressionTrue || s.cfg.CompressionMode == CompressionAuto)

	if shouldCompress {
		h.Set("Content-Encoding", "gzip")
		h.Set("Vary", "Accept-Encoding")
		s.serveDynamicGzip(ctx, f)
		return
	}

	// -------------------------------------------------------------
	// SCENARIO 4: Plain Zero-Copy File Serving
	// -------------------------------------------------------------
	if s.cfg.CompressionMode != CompressionFalse {
		h.Set("Vary", "Accept-Encoding")
	}
	// ctx.SendFile uses OS sendfile(2) zero-copy!
	ctx.SendFile(cleanFilePath)
}

// isGzipCompressed checks the first 2 bytes for 0x1f 0x8b magic numbers.
func (s *FastHTTPSPAServer) isGzipCompressed(f *os.File) bool {
	var buf [2]byte
	n, err := f.ReadAt(buf[:], 0)
	return err == nil && n == 2 && buf[0] == 0x1f && buf[1] == 0x8b
}

// serveDynamicGzip compresses content using pooled gzip.Writer and buffer.
func (s *FastHTTPSPAServer) serveDynamicGzip(ctx *fasthttp.RequestCtx, f *os.File) {
	if ctx.IsHead() {
		ctx.SetStatusCode(fasthttp.StatusOK)
		return
	}

	buf := bytebufferpool.Get()
	defer bytebufferpool.Put(buf)

	gw := s.gzipWriterPool.Get().(*gzip.Writer)
	gw.Reset(buf)
	defer func() {
		_ = gw.Close()
		gw.Reset(io.Discard)
		s.gzipWriterPool.Put(gw)
	}()

	_, err := io.Copy(gw, f)
	if err != nil {
		ctx.SetStatusCode(fasthttp.StatusInternalServerError)
		return
	}
	_ = gw.Flush()
	_ = gw.Close()

	ctx.SetBody(buf.Bytes())
}

// serveDecompressed decompresses a pre-compressed file on the fly for clients without gzip support.
func (s *FastHTTPSPAServer) serveDecompressed(ctx *fasthttp.RequestCtx, f *os.File) {
	if ctx.IsHead() {
		ctx.SetStatusCode(fasthttp.StatusOK)
		return
	}

	gr := s.gzipReaderPool.Get().(*gzip.Reader)
	err := gr.Reset(f)
	if err != nil {
		newGr, nErr := gzip.NewReader(f)
		if nErr != nil {
			ctx.SetStatusCode(fasthttp.StatusInternalServerError)
			return
		}
		gr = newGr
	}
	defer func() {
		_ = gr.Close()
		s.gzipReaderPool.Put(gr)
	}()

	buf := bytebufferpool.Get()
	defer bytebufferpool.Put(buf)

	_, _ = io.Copy(buf, gr)
	ctx.SetBody(buf.Bytes())
}

// detectContentType returns appropriate MIME type.
func (s *FastHTTPSPAServer) detectContentType(filePath string) string {
	ext := strings.ToLower(filepath.Ext(filePath))
	if ct, ok := standardMimeTypes[ext]; ok {
		return ct
	}
	if ct := mime.TypeByExtension(ext); ct != "" {
		return ct
	}
	return "application/octet-stream"
}

// determineCacheControl returns proper Cache-Control header.
func (s *FastHTTPSPAServer) determineCacheControl(reqPath string, isIndex bool) string {
	if swRegex.MatchString(reqPath) {
		return "no-store, no-cache, must-revalidate, proxy-revalidate, max-age=0"
	}
	if isIndex || reqPath == "/" || reqPath == "/index.html" {
		return "no-cache, must-revalidate"
	}
	if hashRegex.MatchString(reqPath) {
		return fmt.Sprintf("public, max-age=%d, immutable", s.cfg.CacheMaxAge)
	}
	return "public, max-age=86400"
}

// isCompressible determines if file MIME type should be dynamically compressed.
func (s *FastHTTPSPAServer) isCompressible(mimeType string) bool {
	ct := strings.ToLower(mimeType)
	return strings.HasPrefix(ct, "text/") ||
		strings.Contains(ct, "javascript") ||
		strings.Contains(ct, "json") ||
		strings.Contains(ct, "xml") ||
		strings.Contains(ct, "svg") ||
		strings.Contains(ct, "wasm") ||
		strings.Contains(ct, "application/manifest+json")
}
