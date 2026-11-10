package middleware

import (
	"strconv"
	"strings"
	"time"

	"logistic_bgs/pkg/config"
	"logistic_bgs/pkg/database"

	"github.com/gin-gonic/gin"
)

type stickyResponseWriter struct {
	gin.ResponseWriter
	beforeWrite func()
	writtenOnce bool
}

func (w *stickyResponseWriter) trigger() {
	if !w.writtenOnce {
		w.writtenOnce = true
		if w.beforeWrite != nil {
			w.beforeWrite()
		}
	}
}

func (w *stickyResponseWriter) WriteHeader(code int) {
	w.trigger()
	w.ResponseWriter.WriteHeader(code)
}

func (w *stickyResponseWriter) Write(b []byte) (int, error) {
	w.trigger()
	return w.ResponseWriter.Write(b)
}

func (w *stickyResponseWriter) WriteString(s string) (int, error) {
	w.trigger()
	return w.ResponseWriter.WriteString(s)
}

// ReadAfterWriteMiddleware creates a Gin middleware that safeguards against
// Replication Lag Anomalies across HTTP requests.
func ReadAfterWriteMiddleware(cfg *config.Config) gin.HandlerFunc {
	windowSec := 5
	if cfg != nil && cfg.DBReplicationLagWindowSec > 0 {
		windowSec = cfg.DBReplicationLagWindowSec
	}
	lagWindow := time.Duration(windowSec) * time.Second

	return func(c *gin.Context) {
		reqCtx := c.Request.Context()

		// 1. Always attach in-request write tracker
		reqCtx = database.WithReadAfterWriteTracker(reqCtx)

		// 2. Resolve user ID if present
		var userID uint
		userIdRaw := c.GetString(ContextKeyUserID)
		if userIdRaw == "" {
			userIdRaw = strings.TrimSpace(c.GetHeader("X-User-Id"))
		}
		if userIdRaw != "" {
			if id64, err := strconv.ParseUint(userIdRaw, 10, 32); err == nil {
				userID = uint(id64)
				reqCtx = database.WithContextUserID(reqCtx, userID)
			}
		}

		// 3. Determine if request should route reads to Primary / Writer:
		//    - Explicit client header: X-Read-After-Write
		//    - Client cookie: sticky_writer
		//    - User is currently pinned in sticky-writer window
		isPinned := false
		if c.GetHeader("X-Read-After-Write") != "" {
			isPinned = true
		} else if cookieVal, err := c.Cookie("sticky_writer"); err == nil && cookieVal != "" {
			isPinned = true
		} else if userID > 0 && database.IsWriterPinnedForUser(reqCtx, userID) {
			isPinned = true
		}

		if isPinned {
			reqCtx = database.WithWriter(reqCtx)
		}

		c.Request = c.Request.WithContext(reqCtx)

		method := c.Request.Method
		isMutation := method == "POST" || method == "PUT" || method == "PATCH" || method == "DELETE"

		// Intercept response writing to inject sticky writer headers/cookies before headers are flushed
		origWriter := c.Writer
		rw := &stickyResponseWriter{
			ResponseWriter: origWriter,
			beforeWrite: func() {
				status := c.Writer.Status()
				if isMutation && status >= 200 && status < 300 {
					c.Header("X-Read-After-Write", "active")
					c.SetCookie("sticky_writer", "1", windowSec, "/", "", false, true)

					if userID > 0 {
						database.PinWriterForUser(c.Request.Context(), userID, lagWindow)
					}
				}
			},
		}
		c.Writer = rw

		// Execute handler
		c.Next()

		// Ensure trigger runs even if no body was written (e.g. 204 No Content)
		rw.trigger()
	}
}
